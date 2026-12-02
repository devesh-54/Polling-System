package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"livepoll/database"
	"livepoll/models"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// castVoteScript atomically records a voter's encoded deltas in poll:{id}:choices
// and increments poll:{id}:votes. Returns 0 if the voter already voted.
var castVoteScript = redis.NewScript(`
if redis.call("HEXISTS", KEYS[1], ARGV[1]) == 1 then
	return 0
end
redis.call("HSET", KEYS[1], ARGV[1], ARGV[2])
for pair in string.gmatch(ARGV[2], "([^,]+)") do
	local field, amt = string.match(pair, "^([^:]+):(-?%d+)$")
	redis.call("HINCRBY", KEYS[2], field, tonumber(amt))
end
return 1
`)

// changeVoteScript atomically subtracts the voter's previous deltas, applies the new
// deltas, and updates poll:{id}:choices. Returns 0 if the voter has not voted yet.
var changeVoteScript = redis.NewScript(`
local old = redis.call("HGET", KEYS[1], ARGV[1])
if not old then
	return 0
end
for pair in string.gmatch(old, "([^,]+)") do
	local field, amt = string.match(pair, "^([^:]+):(-?%d+)$")
	redis.call("HINCRBY", KEYS[2], field, -tonumber(amt))
end
for pair in string.gmatch(ARGV[2], "([^,]+)") do
	local field, amt = string.match(pair, "^([^:]+):(-?%d+)$")
	redis.call("HINCRBY", KEYS[2], field, tonumber(amt))
end
redis.call("HSET", KEYS[1], ARGV[1], ARGV[2])
return 1
`)

// deleteVoteScript atomically subtracts the voter's deltas and removes their entry
// from poll:{id}:choices. Returns 0 if the voter has not voted.
var deleteVoteScript = redis.NewScript(`
local old = redis.call("HGET", KEYS[1], ARGV[1])
if not old then
	return 0
end
for pair in string.gmatch(old, "([^,]+)") do
	local field, amt = string.match(pair, "^([^:]+):(-?%d+)$")
	redis.call("HINCRBY", KEYS[2], field, -tonumber(amt))
end
redis.call("HDEL", KEYS[1], ARGV[1])
return 1
`)

var (
	rebuildMuMap         sync.Map // pollID -> *sync.Mutex
	consistencyMu        sync.Mutex
	consistencyLastCheck = make(map[string]time.Time)
)

const consistencyCheckCooldown = 10 * time.Second

func shouldCheckConsistency(pollID string) bool {
	now := time.Now()
	consistencyMu.Lock()
	defer consistencyMu.Unlock()
	if last, ok := consistencyLastCheck[pollID]; ok && now.Sub(last) < consistencyCheckCooldown {
		return false
	}
	consistencyLastCheck[pollID] = now
	return true
}

func getPollMutex(pollID string) *sync.Mutex {
	mu, _ := rebuildMuMap.LoadOrStore(pollID, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

func ChoicesKey(pollID string) string     { return database.RedisKey(fmt.Sprintf("poll:%s:choices", pollID)) }
func VotesKey(pollID string) string       { return database.RedisKey(fmt.Sprintf("poll:%s:votes", pollID)) }
func rebuildLockKey(pollID string) string { return database.RedisKey(fmt.Sprintf("poll:%s:rebuild_lock", pollID)) }
func UpdateChannel(pollID string) string {
	return database.RedisKey(fmt.Sprintf("poll-updates:%s", pollID))
}

// EncodeDeltas converts a validated selection into "field:delta,..." pairs for Lua scripts.
func EncodeDeltas(poll *models.Poll, selection []int) string {
	parts := make([]string, 0, len(selection))
	switch poll.Type {
	case models.PollTypeRanking:
		n := len(poll.Options)
		for pos, idx := range selection {
			parts = append(parts, fmt.Sprintf("%d:%d", idx, n-pos))
		}
	default:
		// multiple, image, rating: +1 on each chosen bucket
		for _, idx := range selection {
			parts = append(parts, fmt.Sprintf("%d:1", idx))
		}
	}
	return strings.Join(parts, ",")
}

// EnsurePollLoaded rebuilds poll:{id}:votes and poll:{id}:choices from MongoDB if
// either Redis key is missing. It uses a per-poll mutex plus a Redis NX lock and atomic
// Del+HSet writes so concurrent requests cannot rebuild twice or double-count.
func EnsurePollLoaded(ctx context.Context, poll *models.Poll) error {
	pollID := poll.ID.Hex()
	vKey := VotesKey(pollID)
	cKey := ChoicesKey(pollID)

	exists, err := database.Redis.Exists(ctx, vKey, cKey).Result()
	if err != nil {
		return err
	}
	if exists == 2 {
		return nil
	}
	return rebuildFromMongo(ctx, poll, false)
}

func rebuildFromMongo(ctx context.Context, poll *models.Poll, force bool) error {
	pollID := poll.ID.Hex()
	vKey := VotesKey(pollID)
	cKey := ChoicesKey(pollID)

	mu := getPollMutex(pollID)
	mu.Lock()
	defer mu.Unlock()

	if !force {
		exists, err := database.Redis.Exists(ctx, vKey, cKey).Result()
		if err != nil {
			return err
		}
		if exists == 2 {
			return nil
		}
	}

	lockKey := rebuildLockKey(pollID)
	acquired, err := database.Redis.SetNX(ctx, lockKey, "1", 10*time.Second).Result()
	if err != nil {
		return err
	}
	if !acquired {
		for i := 0; i < 20; i++ {
			time.Sleep(50 * time.Millisecond)
			n, err := database.Redis.Exists(ctx, vKey, cKey).Result()
			if err != nil {
				return err
			}
			if n == 2 && !force {
				return nil
			}
		}
		return nil
	}
	defer database.Redis.Del(ctx, lockKey)

	if !force {
		exists, err := database.Redis.Exists(ctx, vKey, cKey).Result()
		if err != nil {
			return err
		}
		if exists == 2 {
			return nil
		}
	}

	cur, err := database.Votes().Find(ctx, bson.M{"poll_id": poll.ID})
	if err != nil {
		return err
	}
	defer cur.Close(ctx)

	var votes []models.Vote
	if err := cur.All(ctx, &votes); err != nil {
		return err
	}
	if len(votes) == 0 {
		if force {
			return database.Redis.Del(ctx, cKey, vKey).Err()
		}
		return nil
	}

	choicesMap := make(map[string]any, len(votes))
	tally := make(map[int]int64)
	for _, v := range votes {
		choicesMap[v.VoterID] = EncodeDeltas(poll, v.Selection)
		if poll.Type == models.PollTypeRanking {
			n := len(poll.Options)
			for pos, idx := range v.Selection {
				tally[idx] += int64(n - pos)
			}
		} else {
			for _, idx := range v.Selection {
				tally[idx]++
			}
		}
	}

	countsMap := make(map[string]any, len(tally))
	for k, cnt := range tally {
		countsMap[strconv.Itoa(k)] = cnt
	}

	pipe := database.Redis.TxPipeline()
	pipe.Del(ctx, cKey, vKey)
	pipe.HSet(ctx, cKey, choicesMap)
	pipe.HSet(ctx, vKey, countsMap)
	_, err = pipe.Exec(ctx)
	return err
}

// CastVote atomically records a new vote. Returns false if the voter already voted.
func CastVote(ctx context.Context, poll *models.Poll, voterID string, selection []int) (bool, error) {
	if err := EnsurePollLoaded(ctx, poll); err != nil {
		return false, err
	}
	pollID := poll.ID.Hex()
	res, err := castVoteScript.Run(
		ctx,
		database.Redis,
		[]string{ChoicesKey(pollID), VotesKey(pollID)},
		voterID,
		EncodeDeltas(poll, selection),
	).Int()
	if err != nil {
		return false, err
	}
	return res == 1, nil
}

// ChangeVote atomically updates an existing vote. Returns false if the voter has not voted yet.
func ChangeVote(ctx context.Context, poll *models.Poll, voterID string, selection []int) (bool, error) {
	if err := EnsurePollLoaded(ctx, poll); err != nil {
		return false, err
	}
	pollID := poll.ID.Hex()
	res, err := changeVoteScript.Run(
		ctx,
		database.Redis,
		[]string{ChoicesKey(pollID), VotesKey(pollID)},
		voterID,
		EncodeDeltas(poll, selection),
	).Int()
	if err != nil {
		return false, err
	}
	return res == 1, nil
}

// DeleteVote atomically removes a voter's vote. Returns false if the voter has not voted.
func DeleteVote(ctx context.Context, poll *models.Poll, voterID string) (bool, error) {
	if err := EnsurePollLoaded(ctx, poll); err != nil {
		return false, err
	}
	pollID := poll.ID.Hex()
	res, err := deleteVoteScript.Run(
		ctx,
		database.Redis,
		[]string{ChoicesKey(pollID), VotesKey(pollID)},
		voterID,
	).Int()
	if err != nil {
		return false, err
	}
	return res == 1, nil
}

// HasVoted reports whether voterID has an active vote on the poll.
func HasVoted(ctx context.Context, poll *models.Poll, voterID string) (bool, error) {
	if voterID == "" {
		return false, nil
	}
	if err := EnsurePollLoaded(ctx, poll); err != nil {
		return false, err
	}
	return database.Redis.HExists(ctx, ChoicesKey(poll.ID.Hex()), voterID).Result()
}

// GetResults returns the bucket counts and total unique voters for a poll.
func GetResults(ctx context.Context, poll *models.Poll) ([]int64, int64, error) {
	if err := EnsurePollLoaded(ctx, poll); err != nil {
		return nil, 0, err
	}
	return readRedisResults(ctx, poll)
}

// GetResultsVerified returns the bucket counts and total unique voters for a poll,
// performing a rate-limited consistency check against MongoDB.
func GetResultsVerified(ctx context.Context, poll *models.Poll) ([]int64, int64, error) {
	if err := EnsurePollLoaded(ctx, poll); err != nil {
		return nil, 0, err
	}
	counts, totalVotes, err := readRedisResults(ctx, poll)
	if err != nil {
		return nil, 0, err
	}

	if shouldCheckConsistency(poll.ID.Hex()) {
		mongoCount, err := database.Votes().CountDocuments(ctx, bson.M{"poll_id": poll.ID})
		if err == nil {
			mismatch := totalVotes != mongoCount
			if !mismatch && !poll.Settings.AllowMultiple && poll.Type != models.PollTypeRanking {
				var sum int64
				for _, c := range counts {
					sum += c
				}
				if sum != mongoCount {
					mismatch = true
				}
			}
			if mismatch {
				if err := rebuildFromMongo(ctx, poll, true); err == nil {
					if rebuiltCounts, rebuiltTotal, err := readRedisResults(ctx, poll); err == nil {
						return rebuiltCounts, rebuiltTotal, nil
					}
				}
			}
		}
	}

	return counts, totalVotes, nil
}

func readRedisResults(ctx context.Context, poll *models.Poll) ([]int64, int64, error) {
	pollID := poll.ID.Hex()
	pipe := database.Redis.Pipeline()
	hgetCmd := pipe.HGetAll(ctx, VotesKey(pollID))
	hlenCmd := pipe.HLen(ctx, ChoicesKey(pollID))
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, 0, err
	}

	raw := hgetCmd.Val()
	totalVotes := hlenCmd.Val()
	buckets := poll.BucketCount()
	counts := make([]int64, buckets)

	for k, v := range raw {
		idx, err := strconv.Atoi(k)
		if err != nil {
			continue
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			continue
		}
		if poll.Type == models.PollTypeRating {
			// Rating scores are 1..scale -> stored at counts[score-1]
			if idx >= 1 && idx <= buckets {
				counts[idx-1] = n
			}
		} else if idx >= 0 && idx < buckets {
			counts[idx] = n
		}
	}
	return counts, totalVotes, nil
}

// RatingAverage computes the weighted average score from rating bucket counts.
func RatingAverage(counts []int64, totalVotes int64) float64 {
	if totalVotes == 0 {
		return 0
	}
	var sum int64
	for i, c := range counts {
		sum += int64(i+1) * c
	}
	return float64(sum) / float64(totalVotes)
}

// PublishEnvelope broadcasts a typed WebSocket envelope over Redis Pub/Sub.
func PublishEnvelope(ctx context.Context, pollID, msgType string, data any) error {
	payload, err := json.Marshal(map[string]any{
		"type": msgType,
		"data": data,
	})
	if err != nil {
		return err
	}
	return database.Redis.Publish(ctx, UpdateChannel(pollID), payload).Err()
}
