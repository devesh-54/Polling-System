package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Comment struct {
	ID        bson.ObjectID `bson:"_id" json:"id"`
	PollID    bson.ObjectID `bson:"poll_id" json:"poll_id"`
	UserID    string        `bson:"user_id,omitempty" json:"user_id,omitempty"`
	Name      string        `bson:"name" json:"name"`
	Text      string        `bson:"text" json:"text"`
	CreatedAt time.Time     `bson:"created_at" json:"created_at"`
	DeletedAt *time.Time    `bson:"deleted_at,omitempty" json:"deleted_at,omitempty"`
}

type Image struct {
	ID          bson.ObjectID `bson:"_id" json:"id"`
	OwnerID     bson.ObjectID `bson:"owner_id" json:"owner_id"`
	ContentType string        `bson:"content_type" json:"content_type"`
	Data        []byte        `bson:"data" json:"-"`
	CreatedAt   time.Time     `bson:"created_at" json:"created_at"`
}
