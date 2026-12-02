package middleware

import (
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type visitor struct {
	count   int
	resetAt time.Time
}

// RateLimit restricts each client IP to `limit` requests per `window`.
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	var mu sync.Mutex
	visitors := make(map[string]*visitor)

	// Periodically prune expired entries to bound memory usage.
	go func() {
		ticker := time.NewTicker(window)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			mu.Lock()
			for ip, v := range visitors {
				if now.After(v.resetAt) {
					delete(visitors, ip)
				}
			}
			mu.Unlock()
		}
	}()

	return func(c *gin.Context) {
		ip := c.ClientIP()
		now := time.Now()

		mu.Lock()
		v, ok := visitors[ip]
		if !ok || now.After(v.resetAt) {
			visitors[ip] = &visitor{count: 1, resetAt: now.Add(window)}
			mu.Unlock()
			c.Next()
			return
		}
		if v.count >= limit {
			mu.Unlock()
			c.AbortWithStatusJSON(429, gin.H{"error": "too many requests, please try again later"})
			return
		}
		v.count++
		mu.Unlock()
		c.Next()
	}
}
