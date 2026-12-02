package handlers

import (
	"context"
	"strconv"
	"time"
	"unicode/utf8"

	"livepoll/database"
	"livepoll/models"
	"livepoll/services"
	"livepoll/utils"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type createCommentReq struct {
	Name string `json:"name"`
	Text string `json:"text" binding:"required"`
}

func CreateComment(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}
	if !poll.Settings.AllowComments {
		c.JSON(403, gin.H{"error": "comments are disabled on this poll"})
		return
	}

	var req createCommentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "comment text is required"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	authUser := optionalAuthUser(ctx, c)
	var name, userIDStr string
	if authUser != nil {
		name = authUser.Name
		userIDStr = authUser.ID.Hex()
	} else {
		name = utils.StripControlAndTrim(req.Name)
		if name == "" {
			name = "Anonymous"
		}
		if nLen := utf8.RuneCountInString(name); nLen < 1 || nLen > 40 {
			c.JSON(400, gin.H{"error": "name must be 1-40 characters"})
			return
		}
	}

	text := utils.StripControlAndTrim(req.Text)
	if tLen := utf8.RuneCountInString(text); tLen < 1 || tLen > 300 {
		c.JSON(400, gin.H{"error": "comment must be 1-300 characters"})
		return
	}

	comment := models.Comment{
		ID:        bson.NewObjectID(),
		PollID:    poll.ID,
		UserID:    userIDStr,
		Name:      name,
		Text:      text,
		CreatedAt: time.Now().UTC(),
	}
	if _, err := database.Comments().InsertOne(ctx, comment); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	_ = services.PublishEnvelope(ctx, poll.ID.Hex(), "comment", comment)
	c.JSON(201, gin.H{"comment": comment})
}

func ListComments(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}
	if !poll.Settings.AllowComments {
		c.JSON(200, gin.H{"comments": []models.Comment{}, "total": 0, "page": 1, "limit": 20})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit < 1 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	skip := int64((page - 1) * limit)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	filter := bson.M{"poll_id": poll.ID, "deleted_at": nil}
	total, err := database.Comments().CountDocuments(ctx, filter)
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	findOpts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(limit))
	cur, err := database.Comments().Find(ctx, filter, findOpts)
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	defer cur.Close(ctx)

	comments := []models.Comment{}
	if err := cur.All(ctx, &comments); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	c.JSON(200, gin.H{
		"comments": comments,
		"total":    total,
		"page":     page,
		"limit":    limit,
	})
}

func DeleteComment(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}
	if poll.OwnerID.Hex() != c.GetString("userID") {
		c.JSON(403, gin.H{"error": "only the poll owner can delete comments"})
		return
	}

	cid, err := bson.ObjectIDFromHex(c.Param("cid"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid comment id"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	now := time.Now().UTC()
	res, err := database.Comments().UpdateOne(
		ctx,
		bson.M{"_id": cid, "poll_id": poll.ID, "deleted_at": nil},
		bson.M{"$set": bson.M{"deleted_at": now}},
	)
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	if res.MatchedCount == 0 {
		c.JSON(404, gin.H{"error": "comment not found"})
		return
	}

	_ = services.PublishEnvelope(ctx, poll.ID.Hex(), "comment_deleted", map[string]any{
		"id": cid.Hex(),
	})
	c.JSON(200, gin.H{"deleted": true})
}

func RestoreComment(c *gin.Context) {
	poll, err := loadPollParam(c)
	if err != nil {
		return
	}
	if poll.OwnerID.Hex() != c.GetString("userID") {
		c.JSON(403, gin.H{"error": "only the poll owner can restore comments"})
		return
	}

	cid, err := bson.ObjectIDFromHex(c.Param("cid"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid comment id"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	var restored models.Comment
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	err = database.Comments().FindOneAndUpdate(
		ctx,
		bson.M{"_id": cid, "poll_id": poll.ID, "deleted_at": bson.M{"$ne": nil}},
		bson.M{"$unset": bson.M{"deleted_at": ""}},
		opts,
	).Decode(&restored)
	if err == mongo.ErrNoDocuments {
		c.JSON(404, gin.H{"error": "comment not found or already purged"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	_ = services.PublishEnvelope(ctx, poll.ID.Hex(), "comment", restored)
	c.JSON(200, gin.H{"comment": restored})
}
