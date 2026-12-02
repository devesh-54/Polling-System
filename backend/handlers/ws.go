package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"livepoll/database"

	"github.com/gin-gonic/gin"
)

// IssueWSTicket generates a short-lived, single-use WebSocket auth ticket stored in Redis.
// This avoids ever placing a JWT in a WebSocket URL query string.
func IssueWSTicket(c *gin.Context) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	ticket := hex.EncodeToString(buf)
	key := database.RedisKey("ws:ticket:" + ticket)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	if err := database.Redis.Set(ctx, key, c.GetString("userID"), 30*time.Second).Err(); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	c.JSON(200, gin.H{"ticket": ticket})
}
