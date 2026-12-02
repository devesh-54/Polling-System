package handlers

import (
	"context"
	"time"

	"livepoll/database"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func GetStats(c *gin.Context) {
	ownerID, err := bson.ObjectIDFromHex(c.GetString("userID"))
	if err != nil {
		c.JSON(401, gin.H{"error": "invalid user"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	cur, err := database.Polls().Find(ctx, bson.M{"owner_id": ownerID})
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	defer cur.Close(ctx)

	var pollIDs []bson.ObjectID
	for cur.Next(ctx) {
		var row struct {
			ID bson.ObjectID `bson:"_id"`
		}
		if err := cur.Decode(&row); err == nil {
			pollIDs = append(pollIDs, row.ID)
		}
	}

	var totalVotes int64
	if len(pollIDs) > 0 {
		totalVotes, err = database.Votes().CountDocuments(ctx, bson.M{"poll_id": bson.M{"$in": pollIDs}})
		if err != nil {
			c.JSON(500, gin.H{"error": "server error"})
			return
		}
	}

	c.JSON(200, gin.H{
		"total_polls": len(pollIDs),
		"total_votes": totalVotes,
	})
}
