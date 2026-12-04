package models

import "time"

// Subscribers per country on the statistics dashboard (LST-99).

// Keys of the two rows that are not a country code.
const (
	// CountryUnspecified is the key of subscribers with no country value.
	CountryUnspecified = ""
	// CountryInvalid is the key of values that are not a two-letter code (a country name, say).
	CountryInvalid = "__invalid__"
)

// How the numbers of a CountryCounts were counted (the card tells the reader).
const (
	CountryBasisSubscribers   = "subscriber_status"
	CountryBasisSubscriptions = "subscription_status"
	CountryBasisDynamic       = "dynamic_members"
)

// CountryRow is one country: the two-letter code, CountryInvalid or CountryUnspecified.
type CountryRow struct {
	Key      string         `json:"key"`
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
}

// CountryCounts is the answer for one scope: all subscribers (ListID 0) or one list.
type CountryCounts struct {
	ListID     int            `json:"list_id"`
	ListName   string         `json:"list_name"`
	ListStatus string         `json:"list_status"`
	Dynamic    bool           `json:"dynamic"`
	Basis      string         `json:"basis"`
	ComputedAt time.Time      `json:"computed_at"`
	Total      int            `json:"total"`
	ByStatus   map[string]int `json:"by_status"`
	Rows       []CountryRow   `json:"rows"`
}

// CountryList is a list of the scope selector.
type CountryList struct {
	ID      int    `db:"id" json:"id"`
	Name    string `db:"name" json:"name"`
	Status  string `db:"status" json:"status"`
	Dynamic bool   `db:"dynamic" json:"dynamic"`
}
