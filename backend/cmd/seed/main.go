package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"strings"
	"time"

	"livepoll/database"
	"livepoll/models"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/crypto/bcrypt"
)

func makeSolidPNG(c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 120, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func ensureDemoUser(ctx context.Context, email, password string) bson.ObjectID {
	var existing models.User
	err := database.Users().FindOne(ctx, bson.M{"email": email}).Decode(&existing)
	if err == nil {
		return existing.ID
	}
	if err != mongo.ErrNoDocuments {
		log.Fatal("lookup demo user failed:", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	user := models.User{
		ID:        bson.NewObjectID(),
		Name:      "Demo Host",
		Email:     email,
		Password:  string(hash),
		CreatedAt: time.Now().UTC(),
	}
	if _, err := database.Users().InsertOne(ctx, user); err != nil {
		log.Fatal("insert demo user failed:", err)
	}
	return user.ID
}

func ensureDemoImage(ctx context.Context, ownerID bson.ObjectID, rgba color.RGBA) string {
	data := makeSolidPNG(rgba)
	img := models.Image{
		ID:          bson.NewObjectID(),
		OwnerID:     ownerID,
		ContentType: "image/png",
		Data:        data,
		CreatedAt:   time.Now().UTC(),
	}
	if _, err := database.Images().InsertOne(ctx, img); err != nil {
		log.Fatal("insert demo image failed:", err)
	}
	return img.ID.Hex()
}

func ensurePoll(ctx context.Context, poll models.Poll) string {
	var existing models.Poll
	err := database.Polls().FindOne(ctx, bson.M{
		"owner_id": poll.OwnerID,
		"question": poll.Question,
	}).Decode(&existing)
	if err == nil {
		return existing.ID.Hex()
	}
	if err != mongo.ErrNoDocuments {
		log.Fatal("lookup demo poll failed:", err)
	}

	if _, err := database.Polls().InsertOne(ctx, poll); err != nil {
		log.Fatal("insert demo poll failed:", err)
	}
	return poll.ID.Hex()
}

func main() {
	_ = godotenv.Load()
	email := strings.ToLower(strings.TrimSpace(os.Getenv("DEMO_EMAIL")))
	password := os.Getenv("DEMO_PASSWORD")
	if email == "" || len(password) < 8 {
		log.Fatal("DEMO_EMAIL and DEMO_PASSWORD (min 8 chars) must be set in environment")
	}

	database.Connect()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	defer database.Close(ctx)

	ownerID := ensureDemoUser(ctx, email, password)
	now := time.Now().UTC()

	// 1. Multiple choice
	id1 := ensurePoll(ctx, models.Poll{
		ID:       bson.NewObjectID(),
		OwnerID:  ownerID,
		Type:     models.PollTypeMultiple,
		Question: "Which AI tool do you use most for coding?",
		Options: []models.PollOption{
			{Label: "ChatGPT"},
			{Label: "Claude"},
			{Label: "Gemini"},
			{Label: "GitHub Copilot"},
			{Label: "Cursor / Antigravity"},
		},
		Settings: models.PollSettings{
			EditPermission:    models.EditOwn,
			ResultsVisibility: models.VisibilityAlways,
			AllowComments:     true,
		},
		CreatedAt: now,
	})

	// 2. Rating
	id2 := ensurePoll(ctx, models.Poll{
		ID:        bson.NewObjectID(),
		OwnerID:   ownerID,
		Type:      models.PollTypeRating,
		Question:  "How smooth is this real-time polling experience?",
		Scale:     5,
		LowLabel:  "Needs work",
		HighLabel: "Love it",
		Settings: models.PollSettings{
			EditPermission:    models.EditOwn,
			ResultsVisibility: models.VisibilityAlways,
		},
		CreatedAt: now,
	})

	// 3. Ranking
	id3 := ensurePoll(ctx, models.Poll{
		ID:       bson.NewObjectID(),
		OwnerID:  ownerID,
		Type:     models.PollTypeRanking,
		Question: "Rank your favourite backend languages",
		Options: []models.PollOption{
			{Label: "Go"},
			{Label: "Rust"},
			{Label: "TypeScript"},
			{Label: "Python"},
		},
		Settings: models.PollSettings{
			EditPermission:    models.EditOwn,
			ResultsVisibility: models.VisibilityAlways,
		},
		CreatedAt: now,
	})

	// 4. Image poll (only upload placeholder PNGs if poll doesn't exist yet)
	var existingImgPoll models.Poll
	imgQuestion := "Which accent color theme do you prefer?"
	err := database.Polls().FindOne(ctx, bson.M{
		"owner_id": ownerID,
		"question": imgQuestion,
	}).Decode(&existingImgPoll)
	var id4 string
	if err == nil {
		id4 = existingImgPoll.ID.Hex()
	} else {
		imgOrange := ensureDemoImage(ctx, ownerID, color.RGBA{R: 249, G: 115, B: 22, A: 255})
		imgSlate := ensureDemoImage(ctx, ownerID, color.RGBA{R: 51, G: 65, B: 85, A: 255})
		id4 = ensurePoll(ctx, models.Poll{
			ID:       bson.NewObjectID(),
			OwnerID:  ownerID,
			Type:     models.PollTypeImage,
			Question: imgQuestion,
			Options: []models.PollOption{
				{Label: "Warm Orange", ImageID: imgOrange},
				{Label: "Slate Gray", ImageID: imgSlate},
			},
			Settings: models.PollSettings{
				EditPermission:    models.EditOwn,
				ResultsVisibility: models.VisibilityAlways,
			},
			CreatedAt: now,
		})
	}

	frontendURL := strings.TrimRight(os.Getenv("FRONTEND_URL"), "/")
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}
	fmt.Println("Seeded demo polls:")
	fmt.Printf("  1. Multiple choice : %s/poll/%s\n", frontendURL, id1)
	fmt.Printf("  2. Rating          : %s/poll/%s\n", frontendURL, id2)
	fmt.Printf("  3. Ranking         : %s/poll/%s\n", frontendURL, id3)
	fmt.Printf("  4. Image           : %s/poll/%s\n", frontendURL, id4)
}
