package database

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var (
	Client *mongo.Client
	DB     *mongo.Database
	Redis  *redis.Client
)

func Connect() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	mc, err := mongo.Connect(options.Client().ApplyURI(os.Getenv("MONGO_URI")))
	if err != nil {
		log.Fatal(err)
	}
	if err := mc.Ping(ctx, nil); err != nil {
		log.Fatal("mongo ping failed: ", err)
	}
	Client = mc
	dbName := os.Getenv("MONGO_DB")
	if dbName == "" {
		dbName = "livepoll"
	}
	DB = mc.Database(dbName)

	// unique email index: the database itself blocks duplicate accounts
	_, err = DB.Collection("users").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		log.Fatal("index failed: ", err)
	}

	// unique (poll_id, voter_id) index: blocks duplicate votes at the DB level
	_, err = DB.Collection("votes").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "poll_id", Value: 1}, {Key: "voter_id", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		log.Fatal("votes index failed: ", err)
	}

	// index on polls (owner_id, created_at desc) for fast dashboard listing
	_, err = DB.Collection("polls").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "owner_id", Value: 1}, {Key: "created_at", Value: -1}},
	})
	if err != nil {
		log.Fatal("polls index failed: ", err)
	}

	// index on comments (poll_id, created_at desc) for fast paginated reads
	_, err = DB.Collection("comments").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "poll_id", Value: 1}, {Key: "created_at", Value: -1}},
	})
	if err != nil {
		log.Fatal("comments index failed: ", err)
	}

	// TTL index on comments.deleted_at (purges soft-deleted comments after 1 hour)
	_, err = DB.Collection("comments").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "deleted_at", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(3600),
	})
	if err != nil {
		log.Fatal("comments ttl index failed: ", err)
	}
	log.Println("MongoDB connected")

	opt, err := redis.ParseURL(os.Getenv("REDIS_URL"))
	if err != nil {
		log.Fatal(err)
	}
	Redis = redis.NewClient(opt)
	if err := Redis.Ping(ctx).Err(); err != nil {
		log.Fatal("redis ping failed: ", err)
	}
	log.Println("Redis connected")
}

// Close cleanly disconnects MongoDB and Redis during graceful shutdown.
func Close(ctx context.Context) {
	if Client != nil {
		_ = Client.Disconnect(ctx)
	}
	if Redis != nil {
		_ = Redis.Close()
	}
}

// Ping checks both MongoDB and Redis connectivity for /health.
func Ping(ctx context.Context) error {
	if Client == nil || Redis == nil {
		return context.DeadlineExceeded
	}
	if err := Client.Ping(ctx, nil); err != nil {
		return err
	}
	return Redis.Ping(ctx).Err()
}

// RedisKey prefixes Redis keys with REDIS_PREFIX (e.g., "test:" in tests).
func RedisKey(key string) string {
	return os.Getenv("REDIS_PREFIX") + key
}

func Users() *mongo.Collection    { return DB.Collection("users") }
func Polls() *mongo.Collection    { return DB.Collection("polls") }
func Votes() *mongo.Collection    { return DB.Collection("votes") }
func Comments() *mongo.Collection { return DB.Collection("comments") }
func Images() *mongo.Collection   { return DB.Collection("images") }
