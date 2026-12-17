package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// AXM (LST-126): the size of a campaign's mail. SES refuses every recipient of a mail over 40 MB
// (after base64), and the campaign ends "finished, sent 0". A start, resume or schedule and a save
// that keeps the schedule are judged on the campaign as they leave it, under its lock (judgeSize);
// the sender judges again when it picks the campaign up; a test send and a transactional send are
// refused over the limit, with the same text. The editor and the pre-send window show the same
// calculation for reference.

// maxMessageBytes reads the size limit of a mail, in bytes, from [app] axm_max_message_bytes
// (LISTMONK_app__axm_max_message_bytes), read when the app starts. Not set: the default
// (manager.DefaultMaxMessageBytes). A value that is not a whole number above 0 does not turn the
// check off: it is logged and the default is used.
func maxMessageBytes(v string) int64 {
	v = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(v, "_", ""), ",", ""))
	if v == "" {
		return manager.DefaultMaxMessageBytes
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 1 {
		lo.Printf("app.axm_max_message_bytes %q is not a size in bytes above 0, using %d", v, manager.DefaultMaxMessageBytes)
		return manager.DefaultMaxMessageBytes
	}
	return n
}

// sizeView is a size check as the API gives it.
type sizeView struct {
	// Applies is false when the campaign's messenger is not checked (not SMTP).
	Applies        bool   `json:"applies"`
	EstimatedBytes int64  `json:"estimated_bytes"`
	LimitBytes     int64  `json:"limit_bytes"`
	Exceeded       bool   `json:"exceeded"`
	Message        string `json:"message,omitempty"`
}

// sizeBlockView is the last time the sender stopped a campaign for the size of its mail, with the
// size and the limit of that moment.
type sizeBlockView struct {
	BlockedAt      time.Time `json:"blocked_at"`
	Phase          string    `json:"phase"`
	EstimatedBytes int64     `json:"estimated_bytes"`
	LimitBytes     int64     `json:"limit_bytes"`
	Message        string    `json:"message"`
}

// groupDigits writes n with a comma every three digits (38,000,000).
func groupDigits(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := ""
	if len(s) > 0 && s[0] == '-' {
		neg, s = "-", s[1:]
	}
	out := make([]byte, 0, len(s)+len(s)/3)
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return neg + string(out)
}

// mbText writes n bytes in MB (1,000,000 bytes) with d decimals, rounded half up: 53.6MB.
func mbText(n int64, d int) string {
	if n < 0 {
		n = 0
	}
	scale := int64(1)
	for range d {
		scale *= 10
	}
	step := int64(1_000_000) / scale // bytes per last digit
	q := (n + step/2) / step
	return fmt.Sprintf("%s.%0*dMB", groupDigits(q/scale), d, q%scale)
}

// sizeMB writes a size and its limit in MB with one decimal (approved design v1: 「53.6MB / 한도
// 38.0MB」). A size over the limit that would read the same as the limit gets more decimals, so
// that it never reads as equal or smaller (38,000,001 bytes: 38.000001MB over 38.000000MB).
func sizeMB(size, limit int64) (string, string) {
	d := 1
	for d < 6 && size > limit && mbText(size, d) == mbText(limit, d) {
		d++
	}
	return mbText(size, d), mbText(limit, d)
}

// sizeText is the reason a mail over the limit is refused, the same on the screen and in the API.
// The answers carry the exact bytes beside it (estimated_bytes, limit_bytes).
func (a *App) sizeText(estimated, limit int64) string {
	s, l := sizeMB(estimated, limit)
	return a.i18n.Ts("campaigns.size.exceeded", "size", s, "limit", l)
}

func (a *App) sizeView(s manager.MessageSize) sizeView {
	v := sizeView{Applies: s.Applies, EstimatedBytes: s.Estimated, LimitBytes: s.Limit, Exceeded: s.Exceeded}
	if s.Exceeded {
		v.Message = a.sizeText(s.Estimated, s.Limit)
	}
	return v
}

// sizeRefusal is the refusal (400) of a mail over the limit, nil for one that is not.
func (a *App) sizeRefusal(s manager.MessageSize) error {
	if !s.Exceeded {
		return nil
	}
	return echo.NewHTTPError(http.StatusBadRequest, a.sizeText(s.Estimated, s.Limit))
}

// CheckCampaignMessageSize tells the size of the campaign's mail as it is on the page (the unsaved
// editor state, as the tracking check takes it, with the tags and the files normalized as a save
// writes them) and the limit. It is shown for reference: it decides nothing (a save, a start or a
// schedule is judged on the campaign as it leaves it, judgeSize). It writes nothing; the sizes
// are the stored files': the client sends no size or limit.
func (a *App) CheckCampaignMessageSize(c echo.Context) error {
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	var req trackingCheckReq
	if err := c.Bind(&req); err != nil {
		return err
	}
	// The size of the send, not of a test send.
	req.Mode = ""
	camp, err := a.checkedCampaign(c, id, req)
	if err != nil {
		return err
	}
	if camp.AxmSESTenant, err = a.sizeTenant(id, auth.GetUser(c).ID, camp.Messenger); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("campaigns.size.failed", "error", err.Error()))
	}
	size, err := a.manager.CampaignMessageSize(&camp, dummySubscriber)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("campaigns.size.failed", "error", err.Error()))
	}
	return c.JSON(http.StatusOK, okResp{a.sizeView(size)})
}

// judgeSize is the core's judge of the size of the mail (core.SizeJudge): camp is the campaign as
// a save, a start, a resume or a schedule leaves it, read in tx under its lock as the sender reads
// it. It is measured by the sender's own calculation (manager.JudgeCampaignSizeIn), its files read
// in tx. Over the limit, or a mail that cannot be measured (a file that cannot be read), the change
// is refused (400).
func (a *App) judgeSize(tx *sqlx.Tx, camp models.Campaign) error {
	if a.manager == nil {
		return nil
	}
	size, err := a.manager.JudgeCampaignSizeIn(&camp, tx)
	if err != nil {
		a.log.Printf("error checking the mail size of campaign %d: %v", camp.ID, err)
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("campaigns.size.failed", "error", err.Error()))
	}
	return a.sizeRefusal(size)
}

// lastSizeBlock is the last block of campaign id by the sender, while it is the campaign's last
// status event (nil when there is none).
func (a *App) lastSizeBlock(id int, uuid string) *sizeBlockView {
	b, err := a.core.LastSizeBlock(id, uuid)
	if err != nil {
		a.log.Printf("error reading the size block of campaign %d: %v", id, err)
		return nil
	}
	if b == nil {
		return nil
	}
	return &sizeBlockView{BlockedAt: b.BlockedAt, Phase: b.Phase, EstimatedBytes: b.Estimated, LimitBytes: b.Limit,
		Message: a.sizeText(b.Estimated, b.Limit)}
}

// sizeTenant is the SES tenant counted in the editor's and the pre-send window's estimate of
// campaign id's mail (the header the sender adds, LST-108): the longer of the one the rule gives
// userID, which a start or a schedule records, and the one recorded, which a scheduled or resumed
// campaign may keep. messenger "" is the campaign's own. (The verdict reads the one recorded.)
func (a *App) sizeTenant(id, userID int, messenger string) (string, error) {
	t, err := a.core.SESTenantForMessenger(id, userID, messenger)
	if err != nil {
		return "", err
	}
	name := t.Name
	rec, err := a.core.NextSESTenants([]int{id})
	if err != nil {
		return "", err
	}
	if len(rec[id]) > len(name) {
		name = rec[id]
	}
	return name, nil
}
