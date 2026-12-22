package models

import "time"

// SendSkipReason is why people were skipped during a send (AXM, LST-127): kind "render" (the mail
// could not be rendered: part, header, line, column, function) or "send" (the messenger refused
// it: reply code and a fixed SES text). Other: the rest of the reasons of a kind. N people.
type SendSkipReason struct {
	Kind   string `json:"kind"`
	Part   string `json:"part,omitempty"`
	Header string `json:"header,omitempty"`
	Line   int    `json:"line,omitempty"`
	Col    int    `json:"col,omitempty"`
	Func   string `json:"func,omitempty"`
	Code   string `json:"code,omitempty"`
	Text   string `json:"text,omitempty"`
	Other  bool   `json:"other,omitempty"`
	N      int    `json:"n"`
}

// SendSkips is how many people a campaign's send passed over without a mail, as far as recorded.
// Minimum: a run of the campaign ended without its last record (the app was killed), so there
// may be more. Running: the campaign is still being sent and only what is confirmed so far counts.
type SendSkips struct {
	Render  int              `json:"render"`
	Send    int              `json:"send"`
	Total   int              `json:"total"`
	Reasons []SendSkipReason `json:"reasons"`
	LastAt  time.Time        `json:"last_at"`
	Minimum bool             `json:"minimum"`
}
