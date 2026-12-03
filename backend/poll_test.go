package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"livepoll/database"
	"livepoll/handlers"
	"livepoll/models"
	"livepoll/realtime"
	"livepoll/services"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type testEnv struct {
	srv     *httptest.Server
	token   string
	userID  string
	pollIDs []string
	imgIDs  []string
	cancel  context.CancelFunc
}

var connectOnce sync.Once

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	_ = godotenv.Load(".env")
	t.Setenv("TRUSTED_PROXIES", "127.0.0.1")
	t.Setenv("MONGO_DB", "livepoll_test")
	t.Setenv("REDIS_PREFIX", "test:")
	gin.SetMode(gin.TestMode)

	connectOnce.Do(func() {
		_ = os.Setenv("MONGO_DB", "livepoll_test")
		_ = os.Setenv("REDIS_PREFIX", "test:")
		database.Connect()
	})
	hub := realtime.NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)

	srv := httptest.NewServer(setupRouter(hub))

	email := fmt.Sprintf("test_%d@example.com", time.Now().UnixNano())
	code, body := doJSON(t, "POST", srv.URL+"/api/auth/signup", "", "", map[string]any{
		"name":     "Test Owner",
		"email":    email,
		"password": "password123",
	})
	if code != 201 {
		t.Fatalf("signup failed: %d %s", code, body)
	}
	var res struct {
		Token string `json:"token"`
		User  struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(body, &res)

	te := &testEnv{srv: srv, token: res.Token, userID: res.User.ID, cancel: cancel}
	t.Cleanup(func() {
		te.cancel()
		te.srv.Close()
		c, cCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cCancel()
		for _, pid := range te.pollIDs {
			if objID, err := bson.ObjectIDFromHex(pid); err == nil {
				_, _ = database.Votes().DeleteMany(c, bson.M{"poll_id": objID})
				_, _ = database.Comments().DeleteMany(c, bson.M{"poll_id": objID})
				_, _ = database.Polls().DeleteOne(c, bson.M{"_id": objID})
			}
			_ = database.Redis.Del(c, services.VotesKey(pid), services.ChoicesKey(pid)).Err()
			_ = services.UnscheduleClose(c, pid)
		}
		for _, iid := range te.imgIDs {
			if objID, err := bson.ObjectIDFromHex(iid); err == nil {
				_, _ = database.Images().DeleteOne(c, bson.M{"_id": objID})
			}
		}
		if uid, err := bson.ObjectIDFromHex(te.userID); err == nil {
			_, _ = database.Users().DeleteOne(c, bson.M{"_id": uid})
		}
	})
	return te
}

func (te *testEnv) createPoll(t *testing.T, payload map[string]any) string {
	t.Helper()
	code, body := doJSON(t, "POST", te.srv.URL+"/api/polls", te.token, "", payload)
	if code != 201 {
		t.Fatalf("createPoll failed: %d %s", code, body)
	}
	var res struct {
		Poll struct {
			ID string `json:"id"`
		} `json:"poll"`
	}
	_ = json.Unmarshal(body, &res)
	te.pollIDs = append(te.pollIDs, res.Poll.ID)
	return res.Poll.ID
}

func doJSON(t *testing.T, method, url, token, ip string, payload any) (int, []byte) {
	t.Helper()
	var bodyReader io.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		bodyReader = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, bodyReader)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if ip != "" {
		req.Header.Set("X-Forwarded-For", ip)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func TestParallelVotesAndRedisRecovery(t *testing.T) {
	te := newTestEnv(t)
	pollID := te.createPoll(t, map[string]any{
		"type":     "multiple",
		"question": "Concurrency & Redis recovery test poll?",
		"options": []map[string]any{
			{"label": "Option A"},
			{"label": "Option B"},
			{"label": "Option C"},
		},
	})

	// (a) 100 parallel votes with unique voter_ids give exactly 100 total.
	var wg sync.WaitGroup
	var okCount atomic.Int32
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ip := fmt.Sprintf("198.51.100.%d", (idx%250)+1)
			code, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pollID+"/vote", "", ip, map[string]any{
				"voter_id":  fmt.Sprintf("unique-voter-%04d", idx),
				"selection": []int{idx % 3},
			})
			if code == 200 {
				okCount.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if okCount.Load() != 100 {
		t.Fatalf("expected 100 successful unique votes, got %d", okCount.Load())
	}

	// (b) 50 parallel votes with the same voter_id give exactly one 200 and 49 409s.
	var dupOK, dup409 atomic.Int32
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pollID+"/vote", "", "198.51.100.254", map[string]any{
				"voter_id":  "same-voter-0001",
				"selection": []int{0},
			})
			switch code {
			case 200:
				dupOK.Add(1)
			case 409:
				dup409.Add(1)
			}
		}()
	}
	wg.Wait()
	if dupOK.Load() != 1 || dup409.Load() != 49 {
		t.Fatalf("expected 1x 200 and 49x 409, got %dx 200 and %dx 409", dupOK.Load(), dup409.Load())
	}

	// (c) Delete Redis keys and verify concurrent reads recover exact counts from MongoDB.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := database.Redis.Del(ctx, services.VotesKey(pollID), services.ChoicesKey(pollID)).Err(); err != nil {
		t.Fatalf("failed to delete Redis keys: %v", err)
	}

	var readWG sync.WaitGroup
	for i := 0; i < 10; i++ {
		readWG.Add(1)
		go func() {
			defer readWG.Done()
			code, body := doJSON(t, "GET", te.srv.URL+"/api/polls/"+pollID, "", "", nil)
			if code != 200 {
				t.Errorf("GET poll failed: %d", code)
				return
			}
			var res struct {
				TotalVotes int64   `json:"total_votes"`
				Counts     []int64 `json:"counts"`
			}
			_ = json.Unmarshal(body, &res)
			var sum int64
			for _, c := range res.Counts {
				sum += c
			}
			if res.TotalVotes != 101 || sum != 101 {
				t.Errorf("expected 101 total/sum after recovery, got total=%d sum=%d", res.TotalVotes, sum)
			}
		}()
	}
	readWG.Wait()

	if code, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pollID+"/vote", "", "198.51.100.253", map[string]any{
		"voter_id":  "same-voter-0001",
		"selection": []int{1},
	}); code != 409 {
		t.Fatalf("expected 409 after recovery for duplicate voter, got %d", code)
	}
}

func TestRankingBordaRatingAndConcurrentVoteChanges(t *testing.T) {
	te := newTestEnv(t)

	// 1. Ranking Borda math: 3 options, 6 parallel votes ([0,1,2] x3, [2,1,0] x3)
	// [0,1,2] gives opt0:+3, opt1:+2, opt2:+1
	// [2,1,0] gives opt2:+3, opt1:+2, opt0:+1
	// 3x each -> opt0=12, opt1=12, opt2=12, total_votes=6.
	rankID := te.createPoll(t, map[string]any{
		"type":     "ranking",
		"question": "Rank your favourite languages",
		"options": []map[string]any{
			{"label": "Go"},
			{"label": "Rust"},
			{"label": "Python"},
		},
		"settings": map[string]any{"edit_permission": "own"},
	})

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sel := []int{0, 1, 2}
			if idx%2 == 1 {
				sel = []int{2, 1, 0}
			}
			code, b := doJSON(t, "POST", te.srv.URL+"/api/polls/"+rankID+"/vote", "", fmt.Sprintf("198.51.101.%d", idx+1), map[string]any{
				"voter_id":  fmt.Sprintf("rank-voter-%02d", idx),
				"selection": sel,
			})
			if code != 200 {
				t.Errorf("ranking vote failed: %d %s", code, b)
			}
		}(i)
	}
	wg.Wait()

	// Concurrent vote changes: change the 3 [2,1,0] voters to [0,1,2] -> opt0=18, opt1=12, opt2=6
	for i := 1; i < 6; i += 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			code, b := doJSON(t, "PUT", te.srv.URL+"/api/polls/"+rankID+"/vote", "", fmt.Sprintf("198.51.101.%d", idx+10), map[string]any{
				"voter_id":  fmt.Sprintf("rank-voter-%02d", idx),
				"selection": []int{0, 1, 2},
			})
			if code != 200 {
				t.Errorf("ranking change failed: %d %s", code, b)
			}
		}(i)
	}
	wg.Wait()

	// Delete Redis keys and verify recovery of ranking Borda counts + choices.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = database.Redis.Del(ctx, services.VotesKey(rankID), services.ChoicesKey(rankID)).Err()

	code, body := doJSON(t, "GET", te.srv.URL+"/api/polls/"+rankID, "", "", nil)
	if code != 200 {
		t.Fatalf("GET ranking poll failed: %d", code)
	}
	var rankRes struct {
		TotalVotes int64   `json:"total_votes"`
		Counts     []int64 `json:"counts"`
	}
	_ = json.Unmarshal(body, &rankRes)
	if rankRes.TotalVotes != 6 || rankRes.Counts[0] != 18 || rankRes.Counts[1] != 12 || rankRes.Counts[2] != 6 {
		t.Fatalf("unexpected ranking counts after recovery: total=%d counts=%v", rankRes.TotalVotes, rankRes.Counts)
	}

	// 2. Rating poll: 10 parallel votes (5x score 5, 5x score 3) -> average = 4.0
	rateID := te.createPoll(t, map[string]any{
		"type":       "rating",
		"question":   "Rate this workshop experience",
		"scale":      5,
		"low_label":  "Poor",
		"high_label": "Amazing",
	})
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			score := 5
			if idx%2 == 1 {
				score = 3
			}
			code, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+rateID+"/vote", "", fmt.Sprintf("198.51.102.%d", idx+1), map[string]any{
				"voter_id":  fmt.Sprintf("rate-voter-%02d", idx),
				"selection": []int{score},
			})
			if code != 200 {
				t.Errorf("rating vote failed: %d", code)
			}
		}(i)
	}
	wg.Wait()

	code, body = doJSON(t, "GET", te.srv.URL+"/api/polls/"+rateID, "", "", nil)
	if code != 200 {
		t.Fatalf("GET rating poll failed: %d", code)
	}
	var rateRes struct {
		TotalVotes int64   `json:"total_votes"`
		Counts     []int64 `json:"counts"`
		Average    float64 `json:"average"`
	}
	_ = json.Unmarshal(body, &rateRes)
	if rateRes.TotalVotes != 10 || rateRes.Counts[2] != 5 || rateRes.Counts[4] != 5 || rateRes.Average != 4.0 {
		t.Fatalf("unexpected rating result: %+v", rateRes)
	}
}

func TestEditPermissionMatrixAndVisibilityAndClose(t *testing.T) {
	te := newTestEnv(t)

	// Edit permission matrix
	cases := []struct {
		perm      string
		expectPut int
		expectDel int
	}{
		{"nobody", 403, 403},
		{"own", 200, 403},
		{"admin", 403, 200},
		{"admin_own", 200, 200},
		{"everybody", 200, 200},
	}

	for _, tc := range cases {
		pid := te.createPoll(t, map[string]any{
			"type":     "multiple",
			"question": "Permission test " + tc.perm,
			"options":  []map[string]any{{"label": "Yes"}, {"label": "No"}},
			"settings": map[string]any{"edit_permission": tc.perm},
		})
		vid := "perm-voter-0001"
		code, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/vote", "", "198.51.103.1", map[string]any{
			"voter_id":  vid,
			"selection": []int{0},
		})
		if code != 200 {
			t.Fatalf("initial vote failed for %s: %d", tc.perm, code)
		}

		putCode, _ := doJSON(t, "PUT", te.srv.URL+"/api/polls/"+pid+"/vote", "", "198.51.103.2", map[string]any{
			"voter_id":  vid,
			"selection": []int{1},
		})
		if putCode != tc.expectPut {
			t.Fatalf("perm %s PUT: expected %d, got %d", tc.perm, tc.expectPut, putCode)
		}

		delCode, _ := doJSON(t, "DELETE", te.srv.URL+"/api/polls/"+pid+"/votes/"+vid, te.token, "", nil)
		if delCode != tc.expectDel {
			t.Fatalf("perm %s DELETE: expected %d, got %d", tc.perm, tc.expectDel, delCode)
		}
	}

	// Results visibility: after_vote & owner_only + close
	afterVoteID := te.createPoll(t, map[string]any{
		"type":     "multiple",
		"question": "After vote visibility test",
		"options":  []map[string]any{{"label": "A"}, {"label": "B"}},
		"settings": map[string]any{"results_visibility": "after_vote"},
	})
	getWithVoter := func(voterID string) []byte {
		req, _ := http.NewRequest("GET", te.srv.URL+"/api/polls/"+afterVoteID, nil)
		req.Header.Set("X-Voter-ID", voterID)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET poll failed: %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return b
	}

	body := getWithVoter("unvoted-0001")
	var visRes struct {
		ResultsHidden bool    `json:"results_hidden"`
		Counts        []int64 `json:"counts"`
	}
	_ = json.Unmarshal(body, &visRes)
	if !visRes.ResultsHidden || len(visRes.Counts) != 0 {
		t.Fatalf("expected hidden results before voting, got %s", body)
	}

	_, _ = doJSON(t, "POST", te.srv.URL+"/api/polls/"+afterVoteID+"/vote", "", "198.51.103.10", map[string]any{
		"voter_id":  "voted-user-0001",
		"selection": []int{0},
	})
	body = getWithVoter("voted-user-0001")
	visRes = struct {
		ResultsHidden bool    `json:"results_hidden"`
		Counts        []int64 `json:"counts"`
	}{}
	_ = json.Unmarshal(body, &visRes)
	if visRes.ResultsHidden || len(visRes.Counts) != 2 || visRes.Counts[0] != 1 {
		t.Fatalf("expected visible results after voting, got %s", body)
	}

	// owner_only + ClosePoll
	ownerOnlyID := te.createPoll(t, map[string]any{
		"type":     "multiple",
		"question": "Owner only visibility test",
		"options":  []map[string]any{{"label": "X"}, {"label": "Y"}},
		"settings": map[string]any{"results_visibility": "owner_only"},
	})
	_, body = doJSON(t, "GET", te.srv.URL+"/api/polls/"+ownerOnlyID, "", "", nil)
	_ = json.Unmarshal(body, &visRes)
	if !visRes.ResultsHidden {
		t.Fatalf("expected owner_only poll to hide results from public")
	}

	// Close now
	closeCode, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+ownerOnlyID+"/close", te.token, "", nil)
	if closeCode != 200 {
		t.Fatalf("close poll failed: %d", closeCode)
	}
	// Closed poll rejects votes
	voteAfterClose, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+ownerOnlyID+"/vote", "", "198.51.103.20", map[string]any{
		"voter_id":  "late-voter-0001",
		"selection": []int{0},
	})
	if voteAfterClose != 403 {
		t.Fatalf("expected 403 on closed poll vote, got %d", voteAfterClose)
	}
}

func TestImagesCommentsAndStats(t *testing.T) {
	te := newTestEnv(t)

	// Upload a minimal valid 1x1 PNG
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
		0x42, 0x60, 0x82,
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "pixel.png")
	_, _ = fw.Write(pngBytes)
	mw.Close()

	req, _ := http.NewRequest("POST", te.srv.URL+"/api/images", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+te.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("image upload failed: err=%v status=%v", err, resp.StatusCode)
	}
	var imgRes struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&imgRes)
	resp.Body.Close()
	te.imgIDs = append(te.imgIDs, imgRes.ID)

	// Create image poll & vote
	imgPollID := te.createPoll(t, map[string]any{
		"type":     "image",
		"question": "Pick a design",
		"options": []map[string]any{
			{"label": "Design 1", "image_id": imgRes.ID},
			{"label": "Design 2", "image_id": imgRes.ID},
		},
		"settings": map[string]any{"allow_comments": true},
	})
	code, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+imgPollID+"/vote", "", "198.51.104.1", map[string]any{
		"voter_id":  "img-voter-0001",
		"selection": []int{0},
	})
	if code != 200 {
		t.Fatalf("image poll vote failed: %d", code)
	}

	// Comments: create, list, delete
	cCode, cBody := doJSON(t, "POST", te.srv.URL+"/api/polls/"+imgPollID+"/comments", "", "198.51.104.2", map[string]any{
		"name": "Alice",
		"text": "Looks great!",
	})
	if cCode != 201 {
		t.Fatalf("create comment failed: %d %s", cCode, cBody)
	}
	var commentRes struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
	}
	_ = json.Unmarshal(cBody, &commentRes)

	delCode, _ := doJSON(t, "DELETE", te.srv.URL+"/api/polls/"+imgPollID+"/comments/"+commentRes.Comment.ID, te.token, "", nil)
	if delCode != 200 {
		t.Fatalf("delete comment failed: %d", delCode)
	}

	// Stats
	sCode, sBody := doJSON(t, "GET", te.srv.URL+"/api/stats", te.token, "", nil)
	if sCode != 200 {
		t.Fatalf("stats failed: %d", sCode)
	}
	var stats struct {
		TotalPolls int   `json:"total_polls"`
		TotalVotes int64 `json:"total_votes"`
	}
	_ = json.Unmarshal(sBody, &stats)
	if stats.TotalPolls != 1 || stats.TotalVotes != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}

func TestVoteRollbackOnMongoFailure(t *testing.T) {
	te := newTestEnv(t)
	pid := te.createPoll(t, map[string]any{
		"type":     "multiple",
		"question": "Rollback consistency test?",
		"options":  []map[string]any{{"label": "Yes"}, {"label": "No"}},
	})

	handlers.VotePersistHook = func(ctx context.Context) error {
		return errors.New("simulated mongo write failure")
	}
	code, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/vote", "", "198.51.105.1", map[string]any{
		"voter_id":  "rollback-voter-01",
		"selection": []int{0},
	})
	handlers.VotePersistHook = nil
	if code != 500 {
		t.Fatalf("expected 500 on simulated mongo failure, got %d", code)
	}

	// Verify Redis was rolled back (total_votes == 0, counts == [0, 0])
	gCode, body := doJSON(t, "GET", te.srv.URL+"/api/polls/"+pid, "", "", nil)
	if gCode != 200 {
		t.Fatalf("GET poll failed: %d", gCode)
	}
	var res struct {
		TotalVotes int64   `json:"total_votes"`
		Counts     []int64 `json:"counts"`
	}
	_ = json.Unmarshal(body, &res)
	if res.TotalVotes != 0 || res.Counts[0] != 0 || res.Counts[1] != 0 {
		t.Fatalf("expected rolled-back counts [0,0], got total=%d counts=%v", res.TotalVotes, res.Counts)
	}

	// Same voter can now vote cleanly.
	code, _ = doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/vote", "", "198.51.105.2", map[string]any{
		"voter_id":  "rollback-voter-01",
		"selection": []int{0},
	})
	if code != 200 {
		t.Fatalf("expected 200 after rollback, got %d", code)
	}
}

func TestWSTicketOwnerOnlyAndSingleUse(t *testing.T) {
	te := newTestEnv(t)
	pid := te.createPoll(t, map[string]any{
		"type":     "multiple",
		"question": "WS ticket owner_only test?",
		"options":  []map[string]any{{"label": "A"}, {"label": "B"}},
		"settings": map[string]any{"results_visibility": "owner_only"},
	})

	tCode, tBody := doJSON(t, "POST", te.srv.URL+"/api/ws-ticket", te.token, "", nil)
	if tCode != 200 {
		t.Fatalf("ws-ticket failed: %d %s", tCode, tBody)
	}
	var tRes struct {
		Ticket string `json:"ticket"`
	}
	_ = json.Unmarshal(tBody, &tRes)
	if tRes.Ticket == "" {
		t.Fatal("expected non-empty ws ticket")
	}

	wsURL := "ws" + strings.TrimPrefix(te.srv.URL, "http") + "/ws/polls/" + pid + "?ticket=" + tRes.Ticket
	hdr := http.Header{"Origin": []string{"http://localhost:5173"}}

	conn1, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("ws dial 1 failed: %v", err)
	}
	_, msg1, _ := conn1.ReadMessage()
	conn1.Close()

	var env1 struct {
		Type string `json:"type"`
		Data struct {
			ResultsHidden bool    `json:"results_hidden"`
			Counts        []int64 `json:"counts"`
		} `json:"data"`
	}
	_ = json.Unmarshal(msg1, &env1)
	if env1.Type != "results" || env1.Data.ResultsHidden || len(env1.Data.Counts) != 2 {
		t.Fatalf("expected owner to see results via ticket, got %s", msg1)
	}

	// Reusing the same single-use ticket must NOT grant owner access.
	conn2, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("ws dial 2 failed: %v", err)
	}
	_, msg2, _ := conn2.ReadMessage()
	conn2.Close()

	var env2 struct {
		Data struct {
			ResultsHidden bool `json:"results_hidden"`
		} `json:"data"`
	}
	_ = json.Unmarshal(msg2, &env2)
	if !env2.Data.ResultsHidden {
		t.Fatalf("expected reused ticket to be rejected (results_hidden=true), got %s", msg2)
	}
}

func TestAllowOtherEndToEnd(t *testing.T) {
	te := newTestEnv(t)
	pid := te.createPoll(t, map[string]any{
		"type":     "multiple",
		"question": "Favourite systems language?",
		"options":  []map[string]any{{"label": "Go"}, {"label": "Rust"}},
		"settings": map[string]any{"allow_other": true},
	})

	// Index 2 is the fixed "Other" option.
	code, body := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/vote", "", "198.51.106.1", map[string]any{
		"voter_id":   "other-voter-0001",
		"selection":  []int{2},
		"other_text": "Zig",
	})
	if code != 200 {
		t.Fatalf("allow_other vote failed: %d %s", code, body)
	}

	var res struct {
		TotalVotes int64   `json:"total_votes"`
		Counts     []int64 `json:"counts"`
	}
	_ = json.Unmarshal(body, &res)
	if res.TotalVotes != 1 || len(res.Counts) != 3 || res.Counts[2] != 1 {
		t.Fatalf("expected counts [0,0,1] for allow_other, got %s", body)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pObjID, _ := bson.ObjectIDFromHex(pid)
	var stored models.Vote
	if err := database.Votes().FindOne(ctx, bson.M{"poll_id": pObjID, "voter_id": "other-voter-0001"}).Decode(&stored); err != nil {
		t.Fatalf("failed to load stored vote: %v", err)
	}
	if stored.OtherText != "Zig" {
		t.Fatalf("expected other_text 'Zig' in MongoDB, got %q", stored.OtherText)
	}
}

func TestImageLimits(t *testing.T) {
	te := newTestEnv(t)
	t.Setenv("MAX_IMAGES_PER_USER", "2")

	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
		0x42, 0x60, 0x82,
	}

	uploadOne := func() int {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", "pixel.png")
		_, _ = fw.Write(pngBytes)
		mw.Close()

		req, _ := http.NewRequest("POST", te.srv.URL+"/api/images", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+te.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		defer resp.Body.Close()
		if resp.StatusCode == 201 {
			var r struct {
				ID string `json:"id"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&r)
			te.imgIDs = append(te.imgIDs, r.ID)
		}
		return resp.StatusCode
	}

	if c1 := uploadOne(); c1 != 201 {
		t.Fatalf("upload 1 expected 201, got %d", c1)
	}
	if c2 := uploadOne(); c2 != 201 {
		t.Fatalf("upload 2 expected 201, got %d", c2)
	}
	if c3 := uploadOne(); c3 != 403 {
		t.Fatalf("upload 3 expected 403 (per-user cap), got %d", c3)
	}

	// >10 options on an image poll must be rejected with 400.
	opts11 := make([]map[string]any, 11)
	for i := range opts11 {
		opts11[i] = map[string]any{"label": fmt.Sprintf("Opt %d", i+1), "image_id": te.imgIDs[0]}
	}
	code, _ := doJSON(t, "POST", te.srv.URL+"/api/polls", te.token, "", map[string]any{
		"type":     "image",
		"question": "Too many images?",
		"options":  opts11,
	})
	if code != 400 {
		t.Fatalf("expected 400 for >10 image options, got %d", code)
	}
}

func TestLoggedInNameOverrideAndGuestName(t *testing.T) {
	te := newTestEnv(t)
	pid := te.createPoll(t, map[string]any{
		"type":     "multiple",
		"question": "Identity test poll?",
		"options":  []map[string]any{{"label": "A"}, {"label": "B"}},
		"settings": map[string]any{"require_names": true, "allow_comments": true},
	})

	// 1. Logged-in user sends a spoofed name -> server must store account name ("Test Owner") and user_id.
	vCode, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/vote", te.token, "198.51.107.1", map[string]any{
		"voter_id":  "auth-voter-0001",
		"name":      "Spoofed Voter",
		"selection": []int{0},
	})
	if vCode != 200 {
		t.Fatalf("logged-in vote failed: %d", vCode)
	}

	cCode, cBody := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/comments", te.token, "198.51.107.2", map[string]any{
		"name": "Spoofed Commenter",
		"text": "Hello as owner",
	})
	if cCode != 201 {
		t.Fatalf("logged-in comment failed: %d %s", cCode, cBody)
	}

	// 2. Guest (no token) and invalid token -> must keep submitted guest name and not fail.
	gVoteCode, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/vote", "", "198.51.107.3", map[string]any{
		"voter_id":  "guest-voter-0001",
		"name":      "Guest Bob",
		"selection": []int{1},
	})
	if gVoteCode != 200 {
		t.Fatalf("guest vote failed: %d", gVoteCode)
	}

	gComCode, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/comments", "invalid.jwt.token", "198.51.107.4", map[string]any{
		"name": "Guest Alice",
		"text": "Hello as guest",
	})
	if gComCode != 201 {
		t.Fatalf("guest comment with bad token failed: %d", gComCode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pObjID, _ := bson.ObjectIDFromHex(pid)

	var authVote, guestVote models.Vote
	_ = database.Votes().FindOne(ctx, bson.M{"poll_id": pObjID, "voter_id": "auth-voter-0001"}).Decode(&authVote)
	_ = database.Votes().FindOne(ctx, bson.M{"poll_id": pObjID, "voter_id": "guest-voter-0001"}).Decode(&guestVote)
	if authVote.Name != "Test Owner" || authVote.UserID != te.userID {
		t.Fatalf("expected auth vote name 'Test Owner' & userID %q, got name=%q userID=%q", te.userID, authVote.Name, authVote.UserID)
	}
	if guestVote.Name != "Guest Bob" || guestVote.UserID != "" {
		t.Fatalf("expected guest vote name 'Guest Bob' & empty userID, got name=%q userID=%q", guestVote.Name, guestVote.UserID)
	}

	var authCom, guestCom models.Comment
	_ = database.Comments().FindOne(ctx, bson.M{"poll_id": pObjID, "text": "Hello as owner"}).Decode(&authCom)
	_ = database.Comments().FindOne(ctx, bson.M{"poll_id": pObjID, "text": "Hello as guest"}).Decode(&guestCom)
	if authCom.Name != "Test Owner" || authCom.UserID != te.userID {
		t.Fatalf("expected auth comment name 'Test Owner' & userID %q, got name=%q userID=%q", te.userID, authCom.Name, authCom.UserID)
	}
	if guestCom.Name != "Guest Alice" || guestCom.UserID != "" {
		t.Fatalf("expected guest comment name 'Guest Alice' & empty userID, got name=%q userID=%q", guestCom.Name, guestCom.UserID)
	}
}

func TestRateLimiterUsesTrustedProxyRealIPAndSecurityHeaders(t *testing.T) {
	te := newTestEnv(t)

	// Verify /health and security headers
	hResp, err := http.Get(te.srv.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	hResp.Body.Close()
	if hResp.StatusCode != 200 {
		t.Fatalf("expected 200 on /health, got %d", hResp.StatusCode)
	}
	if hResp.Header.Get("X-Content-Type-Options") != "nosniff" || hResp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers on /health: %v", hResp.Header)
	}

	// Auth rate limit is 10/min per real client IP.
	// Send 10 failed logins from IP1 -> all 401; 11th from IP1 -> 429; 1st from IP2 -> 401.
	for i := 0; i < 10; i++ {
		code, _ := doJSON(t, "POST", te.srv.URL+"/api/auth/login", "", "198.51.108.1", map[string]any{
			"email":    "nobody@example.com",
			"password": "wrongpassword",
		})
		if code != 401 {
			t.Fatalf("request %d from IP1 expected 401, got %d", i+1, code)
		}
	}
	code11, _ := doJSON(t, "POST", te.srv.URL+"/api/auth/login", "", "198.51.108.1", map[string]any{
		"email":    "nobody@example.com",
		"password": "wrongpassword",
	})
	if code11 != 429 {
		t.Fatalf("11th request from IP1 expected 429, got %d", code11)
	}

	codeIP2, _ := doJSON(t, "POST", te.srv.URL+"/api/auth/login", "", "198.51.108.2", map[string]any{
		"email":    "nobody@example.com",
		"password": "wrongpassword",
	})
	if codeIP2 != 401 {
		t.Fatalf("1st request from IP2 expected 401 (independent bucket), got %d", codeIP2)
	}
}

func TestCommentSoftDeleteAndRestore(t *testing.T) {
	te := newTestEnv(t)
	pid := te.createPoll(t, map[string]any{
		"type":     "multiple",
		"question": "Soft delete & restore test?",
		"options":  []map[string]any{{"label": "Yes"}, {"label": "No"}},
		"settings": map[string]any{"allow_comments": true},
	})

	// Create 2 comments
	_, b1 := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/comments", "", "198.51.109.1", map[string]any{
		"name": "User 1",
		"text": "First comment",
	})
	time.Sleep(15 * time.Millisecond)
	_, b2 := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/comments", "", "198.51.109.2", map[string]any{
		"name": "User 2",
		"text": "Second comment",
	})
	var r1, r2 struct {
		Comment struct {
			ID string `json:"id"`
		} `json:"comment"`
	}
	_ = json.Unmarshal(b1, &r1)
	_ = json.Unmarshal(b2, &r2)

	// Non-owner cannot delete or restore
	nonOwnerDel, _ := doJSON(t, "DELETE", te.srv.URL+"/api/polls/"+pid+"/comments/"+r1.Comment.ID, "", "", nil)
	if nonOwnerDel != 401 {
		t.Fatalf("expected 401 for unauthenticated delete, got %d", nonOwnerDel)
	}
	nonOwnerRes, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/comments/"+r1.Comment.ID+"/restore", "", "", nil)
	if nonOwnerRes != 401 {
		t.Fatalf("expected 401 for unauthenticated restore, got %d", nonOwnerRes)
	}

	// Owner soft-deletes first comment
	delCode, _ := doJSON(t, "DELETE", te.srv.URL+"/api/polls/"+pid+"/comments/"+r1.Comment.ID, te.token, "", nil)
	if delCode != 200 {
		t.Fatalf("expected 200 on delete, got %d", delCode)
	}

	// List excludes deleted comment and total == 1
	_, listBody := doJSON(t, "GET", te.srv.URL+"/api/polls/"+pid+"/comments", "", "", nil)
	var listRes struct {
		Total    int64 `json:"total"`
		Comments []struct {
			ID string `json:"id"`
		} `json:"comments"`
	}
	_ = json.Unmarshal(listBody, &listRes)
	if listRes.Total != 1 || len(listRes.Comments) != 1 || listRes.Comments[0].ID != r2.Comment.ID {
		t.Fatalf("expected 1 comment (%s) after delete, got %s", r2.Comment.ID, listBody)
	}

	// Owner restores first comment -> total == 2, order preserved (r2 newest, then r1)
	resCode, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/comments/"+r1.Comment.ID+"/restore", te.token, "", nil)
	if resCode != 200 {
		t.Fatalf("expected 200 on restore, got %d", resCode)
	}
	_, listBody2 := doJSON(t, "GET", te.srv.URL+"/api/polls/"+pid+"/comments", "", "", nil)
	listRes = struct {
		Total    int64 `json:"total"`
		Comments []struct {
			ID string `json:"id"`
		} `json:"comments"`
	}{}
	_ = json.Unmarshal(listBody2, &listRes)
	if listRes.Total != 2 || len(listRes.Comments) != 2 || listRes.Comments[0].ID != r2.Comment.ID || listRes.Comments[1].ID != r1.Comment.ID {
		t.Fatalf("expected 2 comments [r2, r1] after restore, got %s", listBody2)
	}

	// Restoring a purged/missing comment returns 404
	missingID := bson.NewObjectID().Hex()
	purgedCode, _ := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/comments/"+missingID+"/restore", te.token, "", nil)
	if purgedCode != 404 {
		t.Fatalf("expected 404 for purged/missing comment restore, got %d", purgedCode)
	}
}

func TestRedisConsistencyMissingPartialConsistent(t *testing.T) {
	te := newTestEnv(t)

	createRatingAndVote := func(scores ...int) string {
		pid := te.createPoll(t, map[string]any{
			"type":     "rating",
			"question": "Consistency test",
			"scale":    5,
		})
		for i, sc := range scores {
			vCode, vBody := doJSON(t, "POST", te.srv.URL+"/api/polls/"+pid+"/vote", "", fmt.Sprintf("198.51.110.%d", i+1), map[string]any{
				"voter_id":  fmt.Sprintf("cons-voter-%s-%d", pid, i),
				"selection": []int{sc},
			})
			if vCode != 200 {
				t.Fatalf("vote failed: %d %s", vCode, vBody)
			}
		}
		return pid
	}

	assertRatingResults := func(pid string, wantTotal int64, wantAvg float64, wantCounts []int64) {
		code, body := doJSON(t, "GET", te.srv.URL+"/api/polls/"+pid, "", "", nil)
		if code != 200 {
			t.Fatalf("GET results failed: %d %s", code, body)
		}
		var res struct {
			TotalVotes int64   `json:"total_votes"`
			Average    float64 `json:"average"`
			Counts     []int64 `json:"counts"`
		}
		_ = json.Unmarshal(body, &res)
		if res.TotalVotes != wantTotal || res.Average != wantAvg {
			t.Fatalf("pid=%s expected total=%d avg=%.1f, got total=%d avg=%.1f (%s)", pid, wantTotal, wantAvg, res.TotalVotes, res.Average, body)
		}
		for i, wc := range wantCounts {
			if i >= len(res.Counts) || res.Counts[i] != wc {
				t.Fatalf("pid=%s expected counts=%v, got %v", pid, wantCounts, res.Counts)
			}
		}
	}

	// 1. Missing: both Redis keys deleted
	pid1 := createRatingAndVote(3, 5)
	_ = database.Redis.Del(context.Background(), services.VotesKey(pid1), services.ChoicesKey(pid1)).Err()
	assertRatingResults(pid1, 2, 4.0, []int64{0, 0, 1, 0, 1})

	// 2. Partial: only votes key evicted while choices key remains
	pid2 := createRatingAndVote(2, 4)
	_ = database.Redis.Del(context.Background(), services.VotesKey(pid2)).Err()
	assertRatingResults(pid2, 2, 3.0, []int64{0, 1, 0, 1, 0})

	// 3. Partial: both keys exist, but votes hash has incomplete count vs MongoDB
	pid3 := createRatingAndVote(1, 5)
	_ = database.Redis.HDel(context.Background(), services.VotesKey(pid3), "5").Err()
	assertRatingResults(pid3, 2, 3.0, []int64{1, 0, 0, 0, 1})

	// 4. Consistent: subsequent read stays accurate
	assertRatingResults(pid3, 2, 3.0, []int64{1, 0, 0, 0, 1})
}

func TestCoverImageValidation(t *testing.T) {
	te := newTestEnv(t)

	// Upload a valid PNG as owner
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
		0x42, 0x60, 0x82,
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "cover.png")
	_, _ = fw.Write(pngBytes)
	mw.Close()
	req, _ := http.NewRequest("POST", te.srv.URL+"/api/images", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+te.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("cover image upload failed: err=%v status=%v", err, resp.StatusCode)
	}
	var imgRes struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&imgRes)
	resp.Body.Close()
	imgID := imgRes.ID
	te.imgIDs = append(te.imgIDs, imgID)

	// 1. Valid cover_image_id succeeds and is returned in GET poll & GET /api/polls
	code, body := doJSON(t, "POST", te.srv.URL+"/api/polls", te.token, "", map[string]any{
		"type":           "multiple",
		"question":       "Poll with cover image?",
		"cover_image_id": imgID,
		"options":        []map[string]any{{"label": "Yes"}, {"label": "No"}},
	})
	if code != 201 {
		t.Fatalf("expected 201 for valid cover_image_id, got %d %s", code, body)
	}
	var createRes struct {
		Poll struct {
			ID           string `json:"id"`
			CoverImageID string `json:"cover_image_id"`
		} `json:"poll"`
	}
	_ = json.Unmarshal(body, &createRes)
	if createRes.Poll.CoverImageID != imgID {
		t.Fatalf("expected cover_image_id %q in create response, got %q", imgID, createRes.Poll.CoverImageID)
	}

	gCode, gBody := doJSON(t, "GET", te.srv.URL+"/api/polls/"+createRes.Poll.ID, "", "", nil)
	if gCode != 200 || !strings.Contains(string(gBody), imgID) {
		t.Fatalf("expected GET poll to return cover_image_id %q, got %d %s", imgID, gCode, gBody)
	}

	lCode, lBody := doJSON(t, "GET", te.srv.URL+"/api/polls", te.token, "", nil)
	if lCode != 200 || !strings.Contains(string(lBody), imgID) {
		t.Fatalf("expected GET /api/polls to return cover_image_id %q, got %d %s", imgID, lCode, lBody)
	}

	// 2. Missing cover_image_id is rejected (400)
	missingID := bson.NewObjectID().Hex()
	mCode, _ := doJSON(t, "POST", te.srv.URL+"/api/polls", te.token, "", map[string]any{
		"type":           "multiple",
		"question":       "Missing cover image?",
		"cover_image_id": missingID,
		"options":        []map[string]any{{"label": "A"}, {"label": "B"}},
	})
	if mCode != 400 {
		t.Fatalf("expected 400 for missing cover_image_id, got %d", mCode)
	}

	// 3. Someone else's cover_image_id is rejected (403)
	sCode, sBody := doJSON(t, "POST", te.srv.URL+"/api/auth/signup", "", "", map[string]any{
		"name":     "Other User",
		"email":    fmt.Sprintf("other-cover-%d@example.com", time.Now().UnixNano()),
		"password": "password123",
	})
	if sCode != 201 {
		t.Fatalf("signup other user failed: %d %s", sCode, sBody)
	}
	var authRes struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(sBody, &authRes)
	oCode, _ := doJSON(t, "POST", te.srv.URL+"/api/polls", authRes.Token, "", map[string]any{
		"type":           "multiple",
		"question":       "Stolen cover image?",
		"cover_image_id": imgID,
		"options":        []map[string]any{{"label": "A"}, {"label": "B"}},
	})
	if oCode != 403 {
		t.Fatalf("expected 403 for someone else's cover_image_id, got %d", oCode)
	}
}

func TestInputValidationRejectsAllInvalidPayloads(t *testing.T) {
	te := newTestEnv(t)
	ctx := context.Background()

	// Create valid baseline polls for vote/comment validation checks
	ratingPID := te.createPoll(t, map[string]any{
		"type":     "rating",
		"question": "Valid rating poll?",
		"scale":    5,
	})
	rankPID := te.createPoll(t, map[string]any{
		"type":     "ranking",
		"question": "Valid ranking poll?",
		"options":  []map[string]any{{"label": "Go"}, {"label": "Rust"}, {"label": "Python"}},
		"settings": map[string]any{"allow_comments": true},
	})

	pollsBefore, _ := database.Polls().CountDocuments(ctx, bson.M{})
	votesBefore, _ := database.Votes().CountDocuments(ctx, bson.M{})
	commentsBefore, _ := database.Comments().CountDocuments(ctx, bson.M{})
	imagesBefore, _ := database.Images().CountDocuments(ctx, bson.M{})

	cases := []struct {
		name   string
		method string
		url    string
		body   any
	}{
		{"wrong poll type", "POST", te.srv.URL + "/api/polls", map[string]any{
			"type": "invalid", "question": "Valid question?", "options": []map[string]any{{"label": "A"}, {"label": "B"}},
		}},
		{"too few options", "POST", te.srv.URL + "/api/polls", map[string]any{
			"type": "multiple", "question": "Too few options?", "options": []map[string]any{{"label": "OnlyOne"}},
		}},
		{"too many options", "POST", te.srv.URL + "/api/polls", map[string]any{
			"type": "multiple", "question": "Too many options?", "options": []map[string]any{
				{"label": "1"}, {"label": "2"}, {"label": "3"}, {"label": "4"}, {"label": "5"},
				{"label": "6"}, {"label": "7"}, {"label": "8"}, {"label": "9"}, {"label": "10"}, {"label": "11"},
			},
		}},
		{"duplicate options", "POST", te.srv.URL + "/api/polls", map[string]any{
			"type": "multiple", "question": "Duplicate options?", "options": []map[string]any{{"label": "Go"}, {"label": "Go"}},
		}},
		{"short question", "POST", te.srv.URL + "/api/polls", map[string]any{
			"type": "multiple", "question": "Hi", "options": []map[string]any{{"label": "A"}, {"label": "B"}},
		}},
		{"long question", "POST", te.srv.URL + "/api/polls", map[string]any{
			"type": "multiple", "question": strings.Repeat("x", 205), "options": []map[string]any{{"label": "A"}, {"label": "B"}},
		}},
		{"closes_at in past", "POST", te.srv.URL + "/api/polls", map[string]any{
			"type": "multiple", "question": "Past close date?",
			"options":  []map[string]any{{"label": "A"}, {"label": "B"}},
			"settings": map[string]any{"closes_at": time.Now().Add(-1 * time.Hour).UTC().Format(time.RFC3339)},
		}},
		{"oversized json body", "POST", te.srv.URL + "/api/polls", map[string]any{
			"type": "multiple", "question": "Oversized?", "description": strings.Repeat("a", 70*1024),
			"options": []map[string]any{{"label": "A"}, {"label": "B"}},
		}},
		{"bad poll id", "GET", te.srv.URL + "/api/polls/not-an-object-id", nil},
		{"rating score 0", "POST", te.srv.URL + "/api/polls/" + ratingPID + "/vote", map[string]any{
			"voter_id": "v-bad-1", "selection": []int{0},
		}},
		{"rating score 6 on 1-5", "POST", te.srv.URL + "/api/polls/" + ratingPID + "/vote", map[string]any{
			"voter_id": "v-bad-2", "selection": []int{6},
		}},
		{"ranking not full permutation", "POST", te.srv.URL + "/api/polls/" + rankPID + "/vote", map[string]any{
			"voter_id": "v-bad-3", "selection": []int{0, 0, 1},
		}},
		{"ranking incomplete", "POST", te.srv.URL + "/api/polls/" + rankPID + "/vote", map[string]any{
			"voter_id": "v-bad-4", "selection": []int{0, 1},
		}},
		{"empty comment", "POST", te.srv.URL + "/api/polls/" + rankPID + "/comments", map[string]any{
			"name": "Guest", "text": "   ",
		}},
		{"too long comment", "POST", te.srv.URL + "/api/polls/" + rankPID + "/comments", map[string]any{
			"name": "Guest", "text": strings.Repeat("c", 305),
		}},
		{"bad comment id on restore", "POST", te.srv.URL + "/api/polls/" + rankPID + "/comments/bad-id/restore", nil},
	}

	for _, tc := range cases {
		code, body := doJSON(t, tc.method, tc.url, te.token, "198.51.120.1", tc.body)
		if code < 400 || code >= 500 {
			t.Fatalf("%s: expected 4xx, got %d %s", tc.name, code, body)
		}
	}

	// Wrong content type for image upload
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "bad.txt")
	_, _ = fw.Write([]byte("not an image at all"))
	mw.Close()
	imgReq, _ := http.NewRequest("POST", te.srv.URL+"/api/images", &buf)
	imgReq.Header.Set("Content-Type", mw.FormDataContentType())
	imgReq.Header.Set("Authorization", "Bearer "+te.token)
	imgResp, err := http.DefaultClient.Do(imgReq)
	if err != nil || imgResp.StatusCode < 400 || imgResp.StatusCode >= 500 {
		t.Fatalf("wrong image type: expected 4xx, got err=%v resp=%v", err, imgResp)
	}
	imgResp.Body.Close()

	// Confirm nothing invalid was stored in MongoDB
	pollsAfter, _ := database.Polls().CountDocuments(ctx, bson.M{})
	votesAfter, _ := database.Votes().CountDocuments(ctx, bson.M{})
	commentsAfter, _ := database.Comments().CountDocuments(ctx, bson.M{})
	imagesAfter, _ := database.Images().CountDocuments(ctx, bson.M{})
	if pollsAfter != pollsBefore || votesAfter != votesBefore || commentsAfter != commentsBefore || imagesAfter != imagesBefore {
		t.Fatalf("expected no records stored for invalid inputs: polls %d->%d votes %d->%d comments %d->%d images %d->%d",
			pollsBefore, pollsAfter, votesBefore, votesAfter, commentsBefore, commentsAfter, imagesBefore, imagesAfter)
	}
}
