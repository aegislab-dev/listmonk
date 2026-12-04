package models

import (
	"github.com/jmoiron/sqlx/types"
	"github.com/lib/pq"
	null "gopkg.in/volatiletech/null.v6"
)

const (
	ListTypePrivate    = "private"
	ListTypePublic     = "public"
	ListOptinSingle    = "single"
	ListOptinDouble    = "double"
	ListStatusActive   = "active"
	ListStatusArchived = "archived"
)

// List represents a mailing list.
type List struct {
	Base

	AxmFilter        *types.JSONText `db:"axm_filter" json:"axm_filter"`
	AxmPreset        string          `db:"axm_preset" json:"axm_preset"`
	UUID             string          `db:"uuid" json:"uuid"`
	Name             string          `db:"name" json:"name"`
	Type             string          `db:"type" json:"type"`
	Optin            string          `db:"optin" json:"optin"`
	Status           string          `db:"status" json:"status"`
	Tags             pq.StringArray  `db:"tags" json:"tags"`
	Description      string          `db:"description" json:"description"`
	SubscriberCount  int             `db:"subscriber_count" json:"subscriber_count"`
	SubscriberCounts StringIntMap    `db:"subscriber_statuses" json:"subscriber_statuses"`
	SubscriberID     int             `db:"subscriber_id" json:"-"`

	// NoTeam is sent by an admin who makes or saves a list on purpose without a team.
	NoTeam bool `db:"-" json:"no_team,omitempty"`

	// Pick* come with a save of a dynamic list that has a size limit (LST-101): the seed and
	// fingerprint the preview ("인원 확인") returned, and the wish to draw again. The server
	// draws again inside the save and refuses (409) when its pick differs from the fingerprint.
	PickSeed        int64  `db:"-" json:"pick_seed,omitempty"`
	PickFingerprint string `db:"-" json:"pick_fingerprint,omitempty"`
	PickRedraw      bool   `db:"-" json:"pick_redraw,omitempty"`

	// This is only relevant when querying the lists of a subscriber.
	SubscriptionStatus    string    `db:"subscription_status" json:"subscription_status,omitempty"`
	SubscriptionCreatedAt null.Time `db:"subscription_created_at" json:"subscription_created_at,omitempty"`
	SubscriptionUpdatedAt null.Time `db:"subscription_updated_at" json:"subscription_updated_at,omitempty"`

	// Pseudofield for getting the total number of subscribers
	// in searches and queries.
	Total int `db:"total" json:"-"`
}
