package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type PollType string

const (
	PollTypeMultiple PollType = "multiple"
	PollTypeImage    PollType = "image"
	PollTypeRanking  PollType = "ranking"
	PollTypeRating   PollType = "rating"
)

type EditPermission string

const (
	EditNobody    EditPermission = "nobody"
	EditAdmin     EditPermission = "admin"
	EditAdminOwn  EditPermission = "admin_own"
	EditOwn       EditPermission = "own"
	EditEverybody EditPermission = "everybody"
)

type ResultsVisibility string

const (
	VisibilityAlways    ResultsVisibility = "always"
	VisibilityAfterVote ResultsVisibility = "after_vote"
	VisibilityOwnerOnly ResultsVisibility = "owner_only"
)

type PollOption struct {
	Label   string `bson:"label" json:"label"`
	ImageID string `bson:"image_id,omitempty" json:"image_id,omitempty"`
}

type PollSettings struct {
	AllowMultiple     bool              `bson:"allow_multiple" json:"allow_multiple"`
	RequireNames      bool              `bson:"require_names" json:"require_names"`
	AllowOther        bool              `bson:"allow_other" json:"allow_other"`
	EditPermission    EditPermission    `bson:"edit_permission" json:"edit_permission"`
	ResultsVisibility ResultsVisibility `bson:"results_visibility" json:"results_visibility"`
	AllowComments     bool              `bson:"allow_comments" json:"allow_comments"`
	ClosesAt          *time.Time        `bson:"closes_at,omitempty" json:"closes_at,omitempty"`
	Closed            bool              `bson:"closed" json:"closed"`
}

type Poll struct {
	ID           bson.ObjectID `bson:"_id" json:"id"`
	OwnerID      bson.ObjectID `bson:"owner_id" json:"owner_id"`
	Type         PollType      `bson:"type" json:"type"`
	Question     string        `bson:"question" json:"question"`
	Description  string        `bson:"description,omitempty" json:"description,omitempty"`
	CoverImageID string        `bson:"cover_image_id,omitempty" json:"cover_image_id,omitempty"`
	Options      []PollOption  `bson:"options,omitempty" json:"options,omitempty"`
	Scale        int           `bson:"scale,omitempty" json:"scale,omitempty"`
	LowLabel     string        `bson:"low_label,omitempty" json:"low_label,omitempty"`
	HighLabel    string        `bson:"high_label,omitempty" json:"high_label,omitempty"`
	Settings     PollSettings  `bson:"settings" json:"settings"`
	CreatedAt    time.Time     `bson:"created_at" json:"created_at"`
}

// IsClosed reports whether the poll is closed either explicitly or past its scheduled close time.
func (p *Poll) IsClosed() bool {
	if p.Settings.Closed {
		return true
	}
	if p.Settings.ClosesAt != nil && !time.Now().UTC().Before(p.Settings.ClosesAt.UTC()) {
		return true
	}
	return false
}

// BucketCount returns the number of vote-count buckets stored for this poll.
func (p *Poll) BucketCount() int {
	if p.Type == PollTypeRating {
		return p.Scale
	}
	n := len(p.Options)
	if p.Type == PollTypeMultiple && p.Settings.AllowOther {
		n++
	}
	return n
}

type Vote struct {
	ID        bson.ObjectID `bson:"_id" json:"id"`
	PollID    bson.ObjectID `bson:"poll_id" json:"poll_id"`
	UserID    string        `bson:"user_id,omitempty" json:"user_id,omitempty"`
	VoterID   string        `bson:"voter_id" json:"voter_id"`
	Name      string        `bson:"name,omitempty" json:"name,omitempty"`
	Selection []int         `bson:"selection" json:"selection"`
	OtherText string        `bson:"other_text,omitempty" json:"other_text,omitempty"`
	CreatedAt time.Time     `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time     `bson:"updated_at" json:"updated_at"`
}
