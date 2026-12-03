package handlers

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"livepoll/database"
	"livepoll/models"
	"livepoll/services"
	"livepoll/utils"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type createOptionReq struct {
	Label   string `json:"label"`
	ImageID string `json:"image_id,omitempty"`
}

type createSettingsReq struct {
	AllowMultiple     bool   `json:"allow_multiple"`
	RequireNames      bool   `json:"require_names"`
	AllowOther        bool   `json:"allow_other"`
	EditPermission    string `json:"edit_permission"`
	ResultsVisibility string `json:"results_visibility"`
	AllowComments     bool   `json:"allow_comments"`
	ClosesAt          string `json:"closes_at,omitempty"`
}

type createPollReq struct {
	Type         string            `json:"type" binding:"required"`
	Question     string            `json:"question" binding:"required"`
	Description  string            `json:"description"`
	CoverImageID string            `json:"cover_image_id,omitempty"`
	Options      []createOptionReq `json:"options"`
	Scale        int               `json:"scale"`
	LowLabel     string            `json:"low_label"`
	HighLabel    string            `json:"high_label"`
	Settings     createSettingsReq `json:"settings"`
}

type votePayloadReq struct {
	VoterID   string `json:"voter_id" binding:"required"`
	Name      string `json:"name"`
	Selection []int  `json:"selection" binding:"required"`
	OtherText string `json:"other_text"`
}

// VotePersistHook is a test-only hook to simulate MongoDB write failures after Redis accepts a vote.
var VotePersistHook func(ctx context.Context) error

func CreatePoll(c *gin.Context) {
	var req createPollReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid poll payload"})
		return
	}

	pType := models.PollType(strings.TrimSpace(req.Type))
	switch pType {
	case models.PollTypeMultiple, models.PollTypeImage, models.PollTypeRanking, models.PollTypeRating:
	default:
		c.JSON(400, gin.H{"error": "type must be multiple, image, ranking, or rating"})
		return
	}

	question := utils.StripControlAndTrim(req.Question)
	if qLen := utf8.RuneCountInString(question); qLen < 5 || qLen > 200 {
		c.JSON(400, gin.H{"error": "question must be 5-200 characters"})
		return
	}

	desc := utils.StripControlAndTrim(req.Description)
	if utf8.RuneCountInString(desc) > 500 {
		c.JSON(400, gin.H{"error": "description max 500 characters"})
		return
	}

	var cleanOpts []models.PollOption
	var scale int
	var lowLabel, highLabel string

	if pType == models.PollTypeRating {
		if req.Scale != 5 && req.Scale != 10 {
			c.JSON(400, gin.H{"error": "rating scale must be 5 or 10"})
			return
		}
		scale = req.Scale
		lowLabel = utils.StripControlAndTrim(req.LowLabel)
		highLabel = utils.StripControlAndTrim(req.HighLabel)
		if utf8.RuneCountInString(lowLabel) > 30 || utf8.RuneCountInString(highLabel) > 30 {
			c.JSON(400, gin.H{"error": "rating labels max 30 characters"})
			return
		}
	} else {
		if len(req.Options) < 2 || len(req.Options) > 10 {
			c.JSON(400, gin.H{"error": "poll must have 2-10 options"})
			return
		}
		seen := make(map[string]struct{}, len(req.Options))
		cleanOpts = make([]models.PollOption, 0, len(req.Options))
		for _, raw := range req.Options {
			lbl := utils.StripControlAndTrim(raw.Label)
			if lbl == "" {
				c.JSON(400, gin.H{"error": "options cannot be empty"})
				return
			}
			if _, exists := seen[lbl]; exists {
				c.JSON(400, gin.H{"error": "options must be unique"})
				return
			}
			seen[lbl] = struct{}{}
			imgID := strings.TrimSpace(raw.ImageID)
			if pType == models.PollTypeImage {
				if _, err := bson.ObjectIDFromHex(imgID); err != nil {
					c.JSON(400, gin.H{"error": "each image option requires a valid image_id"})
					return
				}
			} else {
				imgID = ""
			}
			cleanOpts = append(cleanOpts, models.PollOption{Label: lbl, ImageID: imgID})
		}
	}

	editPerm := models.EditPermission(strings.TrimSpace(req.Settings.EditPermission))
	if editPerm == "" {
		editPerm = models.EditNobody
	}
	switch editPerm {
	case models.EditNobody, models.EditAdmin, models.EditAdminOwn, models.EditOwn, models.EditEverybody:
	default:
		c.JSON(400, gin.H{"error": "invalid edit_permission"})
		return
	}

	vis := models.ResultsVisibility(strings.TrimSpace(req.Settings.ResultsVisibility))
	if vis == "" {
		vis = models.VisibilityAlways
	}
	switch vis {
	case models.VisibilityAlways, models.VisibilityAfterVote, models.VisibilityOwnerOnly:
	default:
		c.JSON(400, gin.H{"error": "invalid results_visibility"})
		return
	}

	var closesAt *time.Time
	if raw := strings.TrimSpace(req.Settings.ClosesAt); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(400, gin.H{"error": "closes_at must be RFC3339 timestamp"})
			return
		}
		utc := t.UTC()
		if !utc.After(time.Now().UTC()) {
			c.JSON(400, gin.H{"error": "closes_at must be in the future"})
			return
		}
		closesAt = &utc
	}

	ownerID, err := bson.ObjectIDFromHex(c.GetString("userID"))
	if err != nil {
		c.JSON(401, gin.H{"error": "invalid user"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	coverID := strings.TrimSpace(req.CoverImageID)
	if coverID != "" {
		coverObjID, err := bson.ObjectIDFromHex(coverID)
		if err != nil {
			c.JSON(400, gin.H{"error": "invalid cover_image_id"})
			return
		}
		var img models.Image
		if err := database.Images().FindOne(ctx, bson.M{"_id": coverObjID}).Decode(&img); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				c.JSON(400, gin.H{"error": "cover image not found"})
				return
			}
			c.JSON(500, gin.H{"error": "server error"})
			return
		}
		if img.OwnerID != ownerID {
			c.JSON(403, gin.H{"error": "you can only use images you uploaded"})
			return
		}
	}

	poll := models.Poll{
		ID:           bson.NewObjectID(),
		OwnerID:      ownerID,
		Type:         pType,
		Question:     question,
		Description:  desc,
		CoverImageID: coverID,
		Options:      cleanOpts,
		Scale:        scale,
		LowLabel:     lowLabel,
		HighLabel:    highLabel,
		Settings: models.PollSettings{
			AllowMultiple:     pType == models.PollTypeMultiple && req.Settings.AllowMultiple,
			RequireNames:      req.Settings.RequireNames,
			AllowOther:        pType == models.PollTypeMultiple && req.Settings.AllowOther,
			EditPermission:    editPerm,
			ResultsVisibility: vis,
			AllowComments:     req.Settings.AllowComments,
			ClosesAt:          closesAt,
			Closed:            false,
		},
		CreatedAt: time.Now().UTC(),
	}

	if _, err := database.Polls().InsertOne(ctx, poll); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	if closesAt != nil {
		_ = services.ScheduleClose(ctx, poll.ID.Hex(), *closesAt)
	}

	c.JSON(201, gin.H{
		"poll":        poll,
		"counts":      make([]int64, poll.BucketCount()),
		"total_votes": 0,
	})
}

func ListMyPolls(c *gin.Context) {
	ownerID, err := bson.ObjectIDFromHex(c.GetString("userID"))
	if err != nil {
		c.JSON(401, gin.H{"error": "invalid user"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cur, err := database.Polls().Find(ctx, bson.M{"owner_id": ownerID}, opts)
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	defer cur.Close(ctx)

	var polls []models.Poll
	if err := cur.All(ctx, &polls); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	type pollSummary struct {
		models.Poll
		TotalVotes int64    `json:"total_votes"`
		Closed     bool     `json:"closed"`
		Average    *float64 `json:"average,omitempty"`
	}

	if len(polls) == 0 {
		c.JSON(200, gin.H{"polls": []pollSummary{}})
		return
	}

	// Batch all Redis lookups in a single pipeline instead of N sequential round-trips.
	pipe := database.Redis.Pipeline()
	type redisCmds struct {
		exists *redis.IntCmd
		hlen   *redis.IntCmd
		hget   *redis.MapStringStringCmd
	}
	cmds := make([]redisCmds, len(polls))
	for i := range polls {
		pid := polls[i].ID.Hex()
		cKey := services.ChoicesKey(pid)
		vKey := services.VotesKey(pid)
		rc := redisCmds{
			exists: pipe.Exists(ctx, vKey, cKey),
			hlen:   pipe.HLen(ctx, cKey),
		}
		if polls[i].Type == models.PollTypeRating {
			rc.hget = pipe.HGetAll(ctx, vKey)
		}
		cmds[i] = rc
	}
	_, _ = pipe.Exec(ctx)

	// Collect any polls whose Redis keys are missing so we can fetch their votes in ONE MongoDB query.
	var missingIDs []bson.ObjectID
	missingSet := make(map[bson.ObjectID]bool)
	for i := range polls {
		if cmds[i].exists.Val() == 0 {
			missingIDs = append(missingIDs, polls[i].ID)
			missingSet[polls[i].ID] = true
		}
	}

	mongoCounts := make(map[bson.ObjectID]int64)
	mongoRatingSum := make(map[bson.ObjectID]int64)
	if len(missingIDs) > 0 {
		vCur, err := database.Votes().Find(ctx, bson.M{"poll_id": bson.M{"$in": missingIDs}})
		if err == nil {
			defer vCur.Close(ctx)
			var v models.Vote
			for vCur.Next(ctx) {
				if err := vCur.Decode(&v); err == nil {
					mongoCounts[v.PollID]++
					if len(v.Selection) == 1 {
						mongoRatingSum[v.PollID] += int64(v.Selection[0])
					}
				}
			}
		}
	}

	out := make([]pollSummary, 0, len(polls))
	for i := range polls {
		p := &polls[i]
		var total int64
		var avgPtr *float64

		if missingSet[p.ID] {
			total = mongoCounts[p.ID]
			if p.Type == models.PollTypeRating {
				avg := 0.0
				if total > 0 {
					avg = float64(mongoRatingSum[p.ID]) / float64(total)
				}
				avgPtr = &avg
			}
		} else {
			total = cmds[i].hlen.Val()
			if p.Type == models.PollTypeRating && cmds[i].hget != nil {
				raw := cmds[i].hget.Val()
				var sum int64
				for k, v := range raw {
					score, err1 := strconv.Atoi(k)
					cnt, err2 := strconv.ParseInt(v, 10, 64)
					if err1 == nil && err2 == nil && score >= 1 && score <= p.Scale {
						sum += int64(score) * cnt
					}
				}
				avg := 0.0
				if total > 0 {
					avg = float64(sum) / float64(total)
				}
				avgPtr = &avg
			}
		}

		out = append(out, pollSummary{
			Poll:       *p,
			TotalVotes: total,
			Closed:     p.IsClosed(),
			Average:    avgPtr,
		})
	}

	c.JSON(200, gin.H{"polls": out})
}

func GetPoll(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	counts, totalVotes, err := services.GetResultsVerified(ctx, poll)
	if err != nil {
		log.Println("respondAndPublishResults GetResults error:", err)
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	voterID := strings.TrimSpace(c.GetHeader("X-Voter-ID"))
	hasVoted, _ := services.HasVoted(ctx, poll, voterID)
	isOwner := isRequesterOwner(c, poll)

	var mySelection []int
	if hasVoted && voterID != "" {
		var v models.Vote
		if err := database.Votes().FindOne(ctx, bson.M{"poll_id": poll.ID, "voter_id": voterID}).Decode(&v); err == nil {
			mySelection = v.Selection
		}
	}

	canSee := canViewResults(poll, isOwner, hasVoted)
	resp := gin.H{
		"poll":           poll,
		"closed":         poll.IsClosed(),
		"total_votes":    totalVotes,
		"has_voted":      hasVoted,
		"results_hidden": !canSee,
	}
	if len(mySelection) > 0 {
		resp["my_selection"] = mySelection
	}
	if canSee {
		resp["counts"] = counts
		if poll.Type == models.PollTypeRating {
			resp["average"] = services.RatingAverage(counts, totalVotes)
		}
	}
	c.JSON(200, resp)
}

func VotePoll(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}
	if poll.IsClosed() {
		c.JSON(403, gin.H{"error": "poll is closed"})
		return
	}

	var req votePayloadReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "voter_id and selection are required"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	authUser := optionalAuthUser(ctx, c)
	voterID, name, otherText, ok := resolveVoteFields(c, poll, req, authUser)
	if !ok {
		return
	}

	recorded, err := services.CastVote(ctx, poll, voterID, req.Selection)
	if err != nil {
		log.Println("VotePoll CastVote error:", err)
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	if !recorded {
		c.JSON(409, gin.H{"error": "already voted"})
		return
	}

	var userIDStr string
	if authUser != nil {
		userIDStr = authUser.ID.Hex()
	}

	now := time.Now().UTC()
	vote := models.Vote{
		ID:        bson.NewObjectID(),
		PollID:    poll.ID,
		UserID:    userIDStr,
		VoterID:   voterID,
		Name:      name,
		Selection: req.Selection,
		OtherText: otherText,
		CreatedAt: now,
		UpdatedAt: now,
	}
	var persistErr error
	if VotePersistHook != nil {
		persistErr = VotePersistHook(ctx)
	}
	if persistErr == nil {
		_, persistErr = database.Votes().InsertOne(ctx, vote)
	}
	if persistErr != nil {
		if mongo.IsDuplicateKeyError(persistErr) {
			c.JSON(409, gin.H{"error": "already voted"})
			return
		}
		// Roll back the Redis vote so Redis and MongoDB stay consistent.
		rbCtx, rbCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = services.DeleteVote(rbCtx, poll, voterID)
		rbCancel()
		log.Println("VotePoll InsertOne error (rolled back Redis):", persistErr)
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	respondAndPublishResults(c, ctx, poll, true)
}

func ChangeVote(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}
	if poll.IsClosed() {
		c.JSON(403, gin.H{"error": "poll is closed"})
		return
	}
	switch poll.Settings.EditPermission {
	case models.EditOwn, models.EditAdminOwn, models.EditEverybody:
	default:
		c.JSON(403, gin.H{"error": "changing votes is not allowed on this poll"})
		return
	}

	var req votePayloadReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "voter_id and selection are required"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	authUser := optionalAuthUser(ctx, c)
	voterID, name, otherText, ok := resolveVoteFields(c, poll, req, authUser)
	if !ok {
		return
	}

	var prevVote models.Vote
	if err := database.Votes().FindOne(ctx, bson.M{"poll_id": poll.ID, "voter_id": voterID}).Decode(&prevVote); err != nil {
		if err == mongo.ErrNoDocuments {
			c.JSON(404, gin.H{"error": "no existing vote found for this voter"})
			return
		}
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	updated, err := services.ChangeVote(ctx, poll, voterID, req.Selection)
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	if !updated {
		c.JSON(404, gin.H{"error": "no existing vote found for this voter"})
		return
	}

	setFields := bson.M{
		"selection":  req.Selection,
		"name":       name,
		"other_text": otherText,
		"updated_at": time.Now().UTC(),
	}
	if authUser != nil {
		setFields["user_id"] = authUser.ID.Hex()
	}

	_, err = database.Votes().UpdateOne(
		ctx,
		bson.M{"poll_id": poll.ID, "voter_id": voterID},
		bson.M{"$set": setFields},
	)
	if err != nil {
		rbCtx, rbCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = services.ChangeVote(rbCtx, poll, voterID, prevVote.Selection)
		rbCancel()
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	respondAndPublishResults(c, ctx, poll, true)
}

func DeleteVote(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}
	if poll.OwnerID.Hex() != c.GetString("userID") {
		c.JSON(403, gin.H{"error": "only the poll owner can remove votes"})
		return
	}
	switch poll.Settings.EditPermission {
	case models.EditAdmin, models.EditAdminOwn, models.EditEverybody:
	default:
		c.JSON(403, gin.H{"error": "removing votes is not allowed on this poll"})
		return
	}

	targetVoterID := strings.TrimSpace(c.Param("voter_id"))
	if targetVoterID == "" {
		c.JSON(400, gin.H{"error": "voter_id is required"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	deleted, err := services.DeleteVote(ctx, poll, targetVoterID)
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	if !deleted {
		c.JSON(404, gin.H{"error": "vote not found"})
		return
	}

	if _, err := database.Votes().DeleteOne(ctx, bson.M{"poll_id": poll.ID, "voter_id": targetVoterID}); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	respondAndPublishResults(c, ctx, poll, false)
}

func ClosePoll(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}
	if poll.OwnerID.Hex() != c.GetString("userID") {
		c.JSON(403, gin.H{"error": "only the poll owner can close this poll"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	if _, err := database.Polls().UpdateOne(
		ctx,
		bson.M{"_id": poll.ID},
		bson.M{"$set": bson.M{"settings.closed": true}},
	); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	_ = services.UnscheduleClose(ctx, poll.ID.Hex())
	_ = services.PublishEnvelope(ctx, poll.ID.Hex(), "closed", map[string]any{
		"poll_id": poll.ID.Hex(),
		"closed":  true,
	})

	c.JSON(200, gin.H{"closed": true})
}

func loadPollParam(c *gin.Context) (*models.Poll, error) {
	pollID, err := bson.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid poll id"})
		return nil, err
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	var poll models.Poll
	err = database.Polls().FindOne(ctx, bson.M{"_id": pollID}).Decode(&poll)
	if err == mongo.ErrNoDocuments {
		c.JSON(404, gin.H{"error": "poll not found"})
		return nil, err
	}
	if err != nil {
		log.Println("loadPollParam error:", err)
		c.JSON(500, gin.H{"error": "server error"})
		return nil, err
	}
	return &poll, nil
}

func isRequesterOwner(c *gin.Context, poll *models.Poll) bool {
	h := c.GetHeader("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return false
	}
	uid, err := utils.ParseToken(strings.TrimPrefix(h, "Bearer "))
	if err != nil {
		return false
	}
	return uid == poll.OwnerID.Hex()
}

func canViewResults(poll *models.Poll, isOwner, hasVoted bool) bool {
	if poll.IsClosed() || isOwner {
		return true
	}
	switch poll.Settings.ResultsVisibility {
	case models.VisibilityAlways:
		return true
	case models.VisibilityAfterVote:
		return hasVoted
	case models.VisibilityOwnerOnly:
		return false
	default:
		return true
	}
}

func optionalAuthUser(ctx context.Context, c *gin.Context) *models.User {
	h := c.GetHeader("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil
	}
	uidHex, err := utils.ParseToken(strings.TrimPrefix(h, "Bearer "))
	if err != nil {
		return nil
	}
	uid, err := bson.ObjectIDFromHex(uidHex)
	if err != nil {
		return nil
	}
	var user models.User
	if err := database.Users().FindOne(ctx, bson.M{"_id": uid}).Decode(&user); err != nil {
		return nil
	}
	return &user
}

func resolveVoteFields(c *gin.Context, poll *models.Poll, req votePayloadReq, authUser *models.User) (string, string, string, bool) {
	voterID := strings.TrimSpace(req.VoterID)
	if vLen := utf8.RuneCountInString(voterID); vLen < 8 || vLen > 64 {
		c.JSON(400, gin.H{"error": "voter_id must be 8-64 characters"})
		return "", "", "", false
	}

	var name string
	if authUser != nil {
		name = authUser.Name
	} else {
		name = utils.StripControlAndTrim(req.Name)
		nLen := utf8.RuneCountInString(name)
		if poll.Settings.RequireNames {
			if nLen < 2 || nLen > 40 {
				c.JSON(400, gin.H{"error": "name is required (2-40 characters)"})
				return "", "", "", false
			}
		} else if nLen > 40 {
			c.JSON(400, gin.H{"error": "name max 40 characters"})
			return "", "", "", false
		}
	}

	if err := validateSelection(poll, req.Selection); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return "", "", "", false
	}

	otherText := utils.StripControlAndTrim(req.OtherText)
	if utf8.RuneCountInString(otherText) > 200 {
		c.JSON(400, gin.H{"error": "other_text max 200 characters"})
		return "", "", "", false
	}
	if otherText != "" && (!poll.Settings.AllowOther || !containsInt(req.Selection, len(poll.Options))) {
		otherText = ""
	}

	return voterID, name, otherText, true
}

func validateSelection(poll *models.Poll, sel []int) error {
	switch poll.Type {
	case models.PollTypeMultiple, models.PollTypeImage:
		if len(sel) == 0 {
			return errors.New("at least one option must be selected")
		}
		if !poll.Settings.AllowMultiple && len(sel) > 1 {
			return errors.New("only one option may be selected")
		}
		maxIdx := poll.BucketCount() - 1
		seen := make(map[int]struct{}, len(sel))
		for _, idx := range sel {
			if idx < 0 || idx > maxIdx {
				return errors.New("option index out of range")
			}
			if _, dup := seen[idx]; dup {
				return errors.New("duplicate option in selection")
			}
			seen[idx] = struct{}{}
		}
	case models.PollTypeRanking:
		n := len(poll.Options)
		if len(sel) != n {
			return errors.New("ranking must include all options")
		}
		seen := make(map[int]struct{}, n)
		for _, idx := range sel {
			if idx < 0 || idx >= n {
				return errors.New("ranking option index out of range")
			}
			if _, dup := seen[idx]; dup {
				return errors.New("ranking must be a permutation with no duplicates")
			}
			seen[idx] = struct{}{}
		}
	case models.PollTypeRating:
		if len(sel) != 1 {
			return errors.New("rating requires exactly one score")
		}
		if sel[0] < 1 || sel[0] > poll.Scale {
			return errors.New("rating score out of range")
		}
	default:
		return errors.New("unsupported poll type")
	}
	return nil
}

func containsInt(s []int, target int) bool {
	for _, v := range s {
		if v == target {
			return true
		}
	}
	return false
}

func respondAndPublishResults(c *gin.Context, ctx context.Context, poll *models.Poll, hasVoted bool) {
	counts, totalVotes, err := services.GetResults(ctx, poll)
	if err != nil {
		log.Println("respondAndPublishResults GetResults error:", err)
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	payload := map[string]any{
		"poll_id":     poll.ID.Hex(),
		"counts":      counts,
		"total_votes": totalVotes,
	}
	if poll.Type == models.PollTypeRating {
		payload["average"] = services.RatingAverage(counts, totalVotes)
	}
	_ = services.PublishEnvelope(ctx, poll.ID.Hex(), "results", payload)

	isOwner := isRequesterOwner(c, poll)
	canSee := canViewResults(poll, isOwner, hasVoted)
	resp := gin.H{
		"total_votes":    totalVotes,
		"results_hidden": !canSee,
	}
	if canSee {
		resp["counts"] = counts
		if poll.Type == models.PollTypeRating {
			resp["average"] = services.RatingAverage(counts, totalVotes)
		}
	}
	c.JSON(200, resp)
}
