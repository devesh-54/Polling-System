package services

import (
	"context"
	"fmt"
	"time"

	"livepoll/database"
	"livepoll/models"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func closingSetKey() string { return database.RedisKey("poll:closing") }

// ScheduleClose registers a poll's scheduled close timestamp in the Redis sorted set.
func ScheduleClose(ctx context.Context, pollID string, closesAt time.Time) error {
	return database.Redis.ZAdd(ctx, closingSetKey(), redis.Z{
		Score:  float64(closesAt.UTC().Unix()),
		Member: pollID,
	}).Err()
}

// UnscheduleClose removes a poll from the scheduled closing sorted set.
func UnscheduleClose(ctx context.Context, pollID string) error {
	return database.Redis.ZRem(ctx, closingSetKey(), pollID).Err()
}

// RebuildClosingSet populates poll:closing from MongoDB on startup.
func RebuildClosingSet(ctx context.Context) error {
	cur, err := database.Polls().Find(ctx, bson.M{
		"settings.closed":    false,
		"settings.closes_at": bson.M{"$ne": nil},
	})
	if err != nil {
		return err
	}
	defer cur.Close(ctx)

	var polls []models.Poll
	if err := cur.All(ctx, &polls); err != nil {
		return err
	}
	if len(polls) == 0 {
		return nil
	}

	zs := make([]redis.Z, 0, len(polls))
	for _, p := range polls {
		if p.Settings.ClosesAt != nil {
			zs = append(zs, redis.Z{
				Score:  float64(p.Settings.ClosesAt.UTC().Unix()),
				Member: p.ID.Hex(),
			})
		}
	}
	if len(zs) == 0 {
		return nil
	}
	return database.Redis.ZAdd(ctx, closingSetKey(), zs...).Err()
}

// ProcessDueClosings marks any polls whose closes_at <= now as closed in MongoDB
// and returns their IDs so the hub can broadcast "closed" events.
func ProcessDueClosings(ctx context.Context) ([]string, error) {
	nowScore := fmt.Sprintf("%d", time.Now().UTC().Unix())
	dueIDs, err := database.Redis.ZRangeByScore(ctx, closingSetKey(), &redis.ZRangeBy{
		Min: "-inf",
		Max: nowScore,
	}).Result()
	if err != nil || len(dueIDs) == 0 {
		return nil, err
	}

	closed := make([]string, 0, len(dueIDs))
	for _, idStr := range dueIDs {
		// Remove first so concurrent workers don't process the same due poll twice.
		removed, err := database.Redis.ZRem(ctx, closingSetKey(), idStr).Result()
		if err != nil || removed == 0 {
			continue
		}
		objID, err := bson.ObjectIDFromHex(idStr)
		if err != nil {
			continue
		}
		_, err = database.Polls().UpdateOne(
			ctx,
			bson.M{"_id": objID},
			bson.M{"$set": bson.M{"settings.closed": true}},
		)
		if err == nil {
			closed = append(closed, idStr)
		}
	}
	return closed, nil
}
