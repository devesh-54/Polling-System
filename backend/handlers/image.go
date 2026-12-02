package handlers

import (
	"context"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"livepoll/database"
	"livepoll/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const (
	maxImageBytes           = 300 * 1024 // 300 KB
	defaultMaxImagesPerUser = 50
)

func maxImagesPerUser() int64 {
	if raw := os.Getenv("MAX_IMAGES_PER_USER"); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return defaultMaxImagesPerUser
}

func UploadImage(c *gin.Context) {
	if c.Request.ContentLength > maxImageBytes+8192 {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "image exceeds 300 KB limit"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImageBytes+8192)

	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(400, gin.H{"error": "image file is required (max 300 KB)"})
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil {
		c.JSON(400, gin.H{"error": "failed to read image"})
		return
	}
	if len(data) == 0 || len(data) > maxImageBytes {
		c.JSON(400, gin.H{"error": "image must be between 1 byte and 300 KB"})
		return
	}

	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/png", "image/jpeg", "image/webp":
	default:
		c.JSON(400, gin.H{"error": "only png, jpeg, and webp images are allowed"})
		return
	}

	ownerID, err := bson.ObjectIDFromHex(c.GetString("userID"))
	if err != nil {
		c.JSON(401, gin.H{"error": "invalid user"})
		return
	}

	img := models.Image{
		ID:          bson.NewObjectID(),
		OwnerID:     ownerID,
		ContentType: contentType,
		Data:        data,
		CreatedAt:   time.Now().UTC(),
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	capLimit := maxImagesPerUser()
	existingCount, err := database.Images().CountDocuments(ctx, bson.M{"owner_id": ownerID})
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}
	if existingCount >= capLimit {
		c.JSON(403, gin.H{"error": "image upload limit reached"})
		return
	}

	if _, err := database.Images().InsertOne(ctx, img); err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	c.JSON(201, gin.H{"id": img.ID.Hex(), "content_type": contentType})
}

func GetImage(c *gin.Context) {
	imgID, err := bson.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid image id"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	var img models.Image
	err = database.Images().FindOne(ctx, bson.M{"_id": imgID}).Decode(&img)
	if err == mongo.ErrNoDocuments {
		c.JSON(404, gin.H{"error": "image not found"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Data(200, img.ContentType, img.Data)
}
