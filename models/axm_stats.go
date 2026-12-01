package models

import (
	"encoding/json"
	"time"

	"github.com/lib/pq"
	null "gopkg.in/volatiletech/null.v6"
)

// StatsCampaign is one campaign of the statistics dashboard (LST-64). Aggregates only: the
// lists of a campaign are included when Own is true for the caller.
type StatsCampaign struct {
	ID            int            `db:"id" json:"id"`
	Name          string         `db:"name" json:"name"`
	Subject       string         `db:"subject" json:"subject"`
	Status        string         `db:"status" json:"status"`
	StartedAt     null.Time      `db:"started_at" json:"started_at"`
	Sent          int            `db:"sent" json:"sent"`
	ToSend        int            `db:"to_send" json:"to_send"`
	ListIDs       pq.Int64Array  `db:"list_ids" json:"-"`
	ListNames     pq.StringArray `db:"list_names" json:"-"`
	ListSources   pq.StringArray `db:"list_sources" json:"-"`
	ListCreatedAt pq.StringArray `db:"list_created_at" json:"-"`
	ListsN        int            `db:"lists_n" json:"lists_n"`
	TeamTags      pq.StringArray `db:"team_tags" json:"team_tags"`
	Viewers       int            `db:"viewers" json:"viewers"`
	Clickers      int            `db:"clickers" json:"clickers"`
	Hard          int            `db:"hard" json:"hard"`
	Soft          int            `db:"soft" json:"soft"`
	Complaint     int            `db:"complaint" json:"complaint"`
	LedgerRows    int            `db:"ledger_rows" json:"ledger_rows"`
	// TrackingOff: opens and clicks were not recorded when the campaign went out.
	TrackingOff        bool             `db:"tracking_off" json:"tracking_off"`
	FollowupOf         null.Int         `db:"followup_of" json:"followup_of"`
	FollowupCondition  *json.RawMessage `db:"followup_condition" json:"followup_condition,omitempty"`
	FollowupParentSent null.Int         `db:"followup_parent_sent" json:"followup_parent_sent"`
	CombinedViewers    null.Int         `db:"combined_viewers" json:"combined_viewers"`
	CombinedClickers   null.Int         `db:"combined_clickers" json:"combined_clickers"`

	// Set by the handler for the caller.
	Own   bool        `db:"-" json:"own"`
	Lists []StatsList `db:"-" json:"lists,omitempty"`
}

// StatsList is a list of an own campaign.
type StatsList struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Source    string `json:"source,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// StatsOverlap counts earlier sends per campaign, or distinct recipients per team when ID is 0.
type StatsOverlap struct {
	ID         int    `db:"id" json:"id"`
	Team       string `db:"team" json:"team"`
	Recipients int    `db:"recipients" json:"recipients"`
	LedgerRows int    `db:"ledger_rows" json:"ledger_rows"`
	Overlap7   int    `db:"overlap7" json:"overlap7"`
	Overlap30  int    `db:"overlap30" json:"overlap30"`
}

// StatsRecipientGroup is an aggregate for a team ("" is everyone). Groups below
// StatsMinGroup unique recipients use StatsOtherKey.
type StatsRecipientGroup struct {
	Team              string `db:"team" json:"team"`
	Key               string `db:"key" json:"key"`
	Sent              int    `db:"sent" json:"sent"`
	Recipients        int    `db:"recipients" json:"recipients"`
	TrackedSent       int    `db:"tracked_sent" json:"tracked_sent"`
	TrackedRecipients int    `db:"tracked_recipients" json:"tracked_recipients"`
	Opened            int    `db:"opened" json:"opened"`
	Clicked           int    `db:"clicked" json:"clicked"`
	Bounced           int    `db:"bounced" json:"bounced"`
}

// StatsTeam is a team role and the number of lists that carry its tag.
type StatsTeam struct {
	Name  string `db:"name" json:"name"`
	Tag   string `db:"tag" json:"tag"`
	Lists int    `db:"lists" json:"lists"`
}

// Recipient groups smaller than StatsMinGroup are shown as "other" so that a small group
// cannot point at a person.
const (
	StatsMinGroup        = 30
	StatsOtherKey        = "__other__"
	StatsNoTeamKey       = "__none__"
	StatsSourceTagPrefix = "출처:"
)

// Campaign analytics flow chart (LST-88): the share of the recipients that opened, clicked or bounced by N hours
// after the send, for one campaign and for a group of comparable campaigns.
const (
	StatsFlowHours      = 72  // the chart runs from the send to this many hours later (the three days a result needs to settle)
	StatsFlowMinSent    = 200 // the same smallest campaign as the dashboard's rates (MIN.campaignSent in stats-definitions.js)
	StatsFlowSettleDays = 3   // the same age a campaign needs to count (SETTLE_DAYS)
	StatsFlowListMax    = 50  // campaigns of the group named in the answer
)

// Flow chart states of the campaign itself.
const (
	StatsFlowOK        = "ok"
	StatsFlowNotSent   = "notSent"   // a draft or a scheduled campaign: nothing to draw yet
	StatsFlowSmall     = "small"     // fewer sends than a rate needs
	StatsFlowUntracked = "untracked" // opens and clicks are not recorded for it
)

// StatsFlowOptions is what a request chooses of the comparison group.
type StatsFlowOptions struct {
	Type      string // views, clicks or bounces
	SameTeam  bool
	Ratio     float64 // size window: 0.5 = +-50% of the campaign's sent count
	Months    int
	Followups bool
	Group     bool // false: the campaign's own line only
}

// StatsFlowPoint is one hour of the chart, in percent of the sent count. The group's values are nil
// when there is no group, the campaign's own when its time has not come yet.
type StatsFlowPoint struct {
	H       int      `json:"h"`
	P25     *float64 `json:"p25"`
	P50     *float64 `json:"p50"`
	P75     *float64 `json:"p75"`
	Target  *float64 `json:"target"`
	TargetN *int     `json:"target_n"` // the same as a count of people, for bounces
}

// StatsFlowCampaign names a campaign of the comparison group.
type StatsFlowCampaign struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Sent      int       `json:"sent"`
	StartedAt time.Time `json:"started_at"`
}

// StatsFlowDay is the number of people whose first open (click, bounce) fell on a day (Korea time).
type StatsFlowDay struct {
	Day   string `db:"day" json:"day"`
	Count int    `db:"count" json:"count"`
}

// StatsFlow is the answer of the flow chart. The thresholds that decide whether the group is big enough
// are the screen's (stats-definitions.js), so the group is always sent as it is.
type StatsFlow struct {
	State     string              `json:"state"`
	Team      string              `json:"team"` // the first team of the campaign (a tag), "" for none
	Sent      int                 `json:"sent"`
	GroupN    int                 `json:"group_n"`
	GroupSent int                 `json:"group_sent"`
	GroupMin  int                 `json:"group_sent_min"`
	GroupMax  int                 `json:"group_sent_max"`
	Group     []StatsFlowCampaign `json:"group"`
	Points    []StatsFlowPoint    `json:"points"`
	Daily     []StatsFlowDay      `json:"daily,omitempty"`
}

// StatsFlowTarget is what the chart needs to know about its campaign.
type StatsFlowTarget struct {
	Sent        int            `db:"sent"`
	Status      string         `db:"status"`
	StartedAt   null.Time      `db:"started_at"`
	Tracked     bool           `db:"tracked"`
	TrackingOff bool           `db:"tracking_off"`
	Teams       pq.StringArray `db:"teams"`
}

// StatsFlowRow is the one row of the flow query; the two lists come as JSON.
type StatsFlowRow struct {
	GroupN    int             `db:"group_n"`
	GroupSent int             `db:"group_sent"`
	GroupMin  int             `db:"group_sent_min"`
	GroupMax  int             `db:"group_sent_max"`
	Campaigns json.RawMessage `db:"campaigns"`
	Points    json.RawMessage `db:"points"`
}
