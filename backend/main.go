package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"livepoll/database"
	"livepoll/handlers"
	"livepoll/middleware"
	"livepoll/realtime"
	"livepoll/services"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func validateEnv() {
	required := []string{"MONGO_URI", "REDIS_URL", "JWT_SECRET"}
	for _, k := range required {
		if strings.TrimSpace(os.Getenv(k)) == "" {
			log.Fatalf("missing required environment variable: %s", k)
		}
	}
	if len(os.Getenv("JWT_SECRET")) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 characters")
	}
}

func setupRouter(hub *realtime.Hub) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.SecurityHeaders())
	r.Use(gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		// Log only URL.Path (never RawQuery) so ticket and voter_id never appear in logs.
		return fmt.Sprintf("[GIN] %s | %3d | %13v | %15s | %-7s %q\n",
			param.TimeStamp.Format("2006/01/02 - 15:04:05"),
			param.StatusCode,
			param.Latency,
			param.ClientIP,
			param.Method,
			param.Request.URL.Path,
		)
	}))

	var trustedProxies []string
	if raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				trustedProxies = append(trustedProxies, trimmed)
			}
		}
	}
	if err := r.SetTrustedProxies(trustedProxies); err != nil {
		log.Fatal("invalid TRUSTED_PROXIES: ", err)
	}

	r.Use(cors.New(cors.Config{
		AllowOrigins:     realtime.AllowedOrigins(),
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Voter-ID"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	r.GET("/health", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		if err := database.Ping(ctx); err != nil {
			c.JSON(503, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})

	jsonLimit := middleware.MaxJSONBody(64 * 1024)
	authLimiter := middleware.RateLimit(10, time.Minute)
	voteLimiter := middleware.RateLimit(120, time.Minute)
	commentLimiter := middleware.RateLimit(30, time.Minute)
	imageLimiter := middleware.RateLimit(30, time.Minute)

	auth := r.Group("/api/auth", jsonLimit)
	auth.POST("/signup", authLimiter, handlers.Signup)
	auth.POST("/login", authLimiter, handlers.Login)

	api := r.Group("/api", middleware.AuthRequired())
	api.GET("/me", handlers.Me)
	api.POST("/ws-ticket", handlers.IssueWSTicket)
	api.GET("/stats", handlers.GetStats)
	api.POST("/polls", jsonLimit, handlers.CreatePoll)
	api.GET("/polls", handlers.ListMyPolls)
	api.POST("/polls/:id/close", handlers.ClosePoll)
	api.DELETE("/polls/:id/votes/:voter_id", handlers.DeleteVote)
	api.DELETE("/polls/:id/comments/:cid", handlers.DeleteComment)
	api.POST("/polls/:id/comments/:cid/restore", handlers.RestoreComment)
	api.POST("/images", imageLimiter, handlers.UploadImage)

	r.GET("/api/polls/:id", handlers.GetPoll)
	r.POST("/api/polls/:id/vote", jsonLimit, voteLimiter, handlers.VotePoll)
	r.PUT("/api/polls/:id/vote", jsonLimit, voteLimiter, handlers.ChangeVote)
	r.GET("/api/polls/:id/comments", handlers.ListComments)
	r.POST("/api/polls/:id/comments", jsonLimit, commentLimiter, handlers.CreateComment)
	r.GET("/api/images/:id", handlers.GetImage)
	r.GET("/ws/polls/:id", hub.ServeWS)

	return r
}

func main() {
	_ = godotenv.Load()
	validateEnv()
	database.Connect()

	initCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := services.RebuildClosingSet(initCtx); err != nil {
		log.Println("warning: rebuild closing set failed:", err)
	}
	cancel()

	hub := realtime.NewHub()
	hubCtx, hubCancel := context.WithCancel(context.Background())
	go hub.Run(hubCtx)

	r := setupRouter(hub)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	<-quit
	log.Println("shutting down gracefully...")

	hubCancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	database.Close(shutdownCtx)
	log.Println("shutdown complete")
}
