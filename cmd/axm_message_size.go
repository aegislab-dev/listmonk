package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/knadh/listmonk/internal/auth"
	"github.com/knadh/listmonk/internal/core"
	"github.com/knadh/listmonk/internal/manager"
	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
	null "gopkg.in/volatiletech/null.v6"
)

// AXM (LST-126): the size of a campaign's mail. SES refuses every recipient of a mail over 40 MB
// (after base64), and the campaign ends "finished, sent 0". The editor shows the size as it is
// edited, the pre-send window says it, and a start, resume or schedule, a save that keeps the
// schedule, a test send and a transactional send are refused over the limit, with the same text.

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

// sizeCheckReq is the editor's state for a size check: what the tracking check takes and the files
// picked on the page (left out: the saved ones).
type sizeCheckReq struct {
	trackingCheckReq
	MediaIDs *[]int `json:"media"`
}

// CheckCampaignMessageSize tells the size of the campaign's mail as it is on the page (the unsaved
// editor state, as the tracking check takes it) and the limit. It reads the sizes of the files and
// writes nothing. The sizes are the stored files': the client sends no size or limit.
func (a *App) CheckCampaignMessageSize(c echo.Context) error {
	id := getID(c)

	// Check if the user has access to the campaign.
	if err := a.checkCampaignPerm(auth.PermTypeGet, id, c); err != nil {
		return err
	}

	var req sizeCheckReq
	if err := c.Bind(&req); err != nil {
		return err
	}
	// The size of the send, not of a test send.
	req.Mode = ""
	camp, err := a.checkedCampaign(c, id, req.trackingCheckReq)
	if err != nil {
		return err
	}
	// The files picked on the page, saved or not. Their sizes are read from the media store.
	if req.MediaIDs != nil {
		camp.MediaIDs = nil
		for _, m := range *req.MediaIDs {
			if m > 0 {
				camp.MediaIDs = append(camp.MediaIDs, int64(m))
			}
		}
	}
	// The files as a save stores them: each once, those that still exist.
	if len(camp.MediaIDs) > 0 {
		ids := make([]int, len(camp.MediaIDs))
		for i, m := range camp.MediaIDs {
			ids[i] = int(m)
		}
		if camp.MediaIDs, err = a.core.SavedMediaIDs(ids); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("campaigns.size.failed", "error", err.Error()))
		}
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

// sizeFailed is the refusal of a change whose mail size could not be checked (a file that cannot
// be read): the sender could not send it either, and a size that is not known is not a pass.
func (a *App) sizeFailed(id int, err error) *core.SizeCheck {
	a.log.Printf("error checking the mail size of campaign %d: %v", id, err)
	return &core.SizeCheck{Unchecked: true,
		Err: echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("campaigns.size.failed", "error", err.Error()))}
}

// sizeTenant is the SES tenant counted in the size of campaign id's mail (the header the sender
// adds, LST-108): the longer of the one the rule gives userID, which a start or a schedule records,
// and the one recorded, which a scheduled or resumed campaign may keep. messenger "" is the
// campaign's own.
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

// statusSizeCheck checks the size of the mail of the stored campaign id before a status change by
// userID that starts, resumes or schedules it (from: the sender the change sets, if any). It reads
// the files and renders the mail outside the campaign's lock; the change applies the verdict under
// it, to the version that was checked. A mail whose size cannot be checked is refused.
func (a *App) statusSizeCheck(id, userID int, from string) *core.SizeCheck {
	if a.manager == nil {
		return nil
	}
	v1, err := a.core.GetSizeVersion(id)
	if err != nil {
		return a.sizeFailed(id, err)
	}
	camp, err := a.core.GetCampaignForSendCheck(id, 0)
	if err != nil {
		return a.sizeFailed(id, err)
	}
	if from != "" {
		camp.FromEmail = from
	}
	camp.UpdatedAt = null.TimeFrom(time.Now())
	if camp.AxmSESTenant, err = a.sizeTenant(id, userID, ""); err != nil {
		return a.sizeFailed(id, err)
	}
	size, err := a.manager.CampaignMessageSize(&camp, dummySubscriber)
	if err != nil {
		return a.sizeFailed(id, err)
	}
	v2, err := a.core.GetSizeVersion(id)
	if err != nil {
		return a.sizeFailed(id, err)
	}
	if v1 != v2 {
		// It changed while it was checked: the change refuses it as changed (409).
		return &core.SizeCheck{Version: v1}
	}
	return &core.SizeCheck{Version: v2, Err: a.sizeRefusal(size)}
}

// saveSizeCheck checks the size of the mail a save by userID writes, for a save that keeps or may
// keep a schedule: the stored campaign with what the save sets, its files as the save stores them
// (mediaIDs nil: the stored ones stay). A mail whose size cannot be checked is refused.
func (a *App) saveSizeCheck(id, userID int, o models.Campaign, mediaIDs []int, tags models.TagsInput) *core.SizeCheck {
	if a.manager == nil {
		return nil
	}
	tplID := 0
	if o.TemplateID.Valid && o.ContentType != models.CampaignContentTypeVisual {
		tplID = o.TemplateID.Int
	}
	tplVersion, err := a.core.TemplateSizeVersion(tplID)
	if err != nil {
		return a.sizeFailed(id, err)
	}
	camp, err := a.core.GetCampaignForSendCheck(id, tplID)
	if err != nil {
		return a.sizeFailed(id, err)
	}
	// Every field the save writes that the mail is made of.
	camp.Name, camp.Subject, camp.FromEmail, camp.ReplyTo = o.Name, o.Subject, o.FromEmail, o.ReplyTo
	camp.Body, camp.AltBody, camp.ContentType, camp.Messenger = o.Body, o.AltBody, o.ContentType, o.Messenger
	camp.Headers, camp.SendAt, camp.Attribs, camp.TemplateID = o.Headers, o.SendAt, o.Attribs, o.TemplateID
	camp.BodySource = o.BodySource
	if tags.Given {
		// Without "tags" in the request the stored ones stay (a template may test them).
		camp.Tags = core.SavedTags(o.Tags)
	}
	if camp.ContentType == models.CampaignContentTypeVisual {
		camp.TemplateBody = ""
	}
	if mediaIDs != nil {
		if camp.MediaIDs, err = a.core.SavedMediaIDs(mediaIDs); err != nil {
			return a.sizeFailed(id, err)
		}
	}
	if camp.AxmSESTenant, err = a.sizeTenant(id, userID, o.Messenger); err != nil {
		return a.sizeFailed(id, err)
	}
	size, err := a.manager.CampaignMessageSize(&camp, dummySubscriber)
	if err != nil {
		return a.sizeFailed(id, err)
	}
	// Under the lock the files and the tags as saved are compared with the ones counted here: another
	// save may have changed the stored ones this save keeps. Then the mail is checked again with them.
	recheck := func(media []int64, tags []string) error {
		c := camp
		c.MediaIDs, c.Tags = media, tags
		size, err := a.manager.CampaignMessageSize(&c, dummySubscriber)
		if err != nil {
			return a.sizeFailed(id, err).Err
		}
		return a.sizeRefusal(size)
	}
	return &core.SizeCheck{Version: core.SizeVersion{Template: tplVersion}, Err: a.sizeRefusal(size),
		Media: camp.MediaIDs, Tags: camp.Tags, Recheck: recheck}
}
