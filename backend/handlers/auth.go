package handlers

import (
	"context"
	"strings"
	"time"

	"livepoll/database"
	"livepoll/models"
	"livepoll/utils"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/crypto/bcrypt"
)

type signupReq struct {
	Name     string `json:"name" binding:"required,min=2,max=50"`
	Email    string `json:"email" binding:"required,email,max=100"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type loginReq struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func Signup(c *gin.Context) {
	var req signupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid input: name 2-50 chars, valid email, password 8-72 chars"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	user := models.User{
		ID:        bson.NewObjectID(),
		Name:      strings.TrimSpace(req.Name),
		Email:     strings.ToLower(strings.TrimSpace(req.Email)),
		Password:  string(hash),
		CreatedAt: time.Now(),
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	if _, err := database.Users().InsertOne(ctx, user); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			c.JSON(409, gin.H{"error": "email already registered"})
			return
		}
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	token, err := utils.GenerateToken(user.ID.Hex())
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	c.JSON(201, gin.H{"token": token, "user": user})
}

func Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid input"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var user models.User
	email := strings.ToLower(strings.TrimSpace(req.Email))
	err := database.Users().FindOne(ctx, bson.M{"email": email}).Decode(&user)
	// same message for unknown email and wrong password, so attackers can't tell which
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)) != nil {
		c.JSON(401, gin.H{"error": "invalid email or password"})
		return
	}
	token, err := utils.GenerateToken(user.ID.Hex())
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	c.JSON(200, gin.H{"token": token, "user": user})
}

func Me(c *gin.Context) {
	c.JSON(200, gin.H{"user_id": c.GetString("userID")})
}
