package main

import (
	"net/http"
	"net/textproto"
	"regexp"
	"strings"

	"github.com/knadh/listmonk/internal/core"
	"github.com/labstack/echo/v4"
)

// AXM (LST-108): the SES tenant of a team's campaign mail. The rule that names the tenant is
// core.SESTenantFor; whether it is attached is decided by the manager when it hands a message over
// (internal/manager/axm_ses_tenant.go). This file holds the pieces around them: what a campaign's own
// headers may not say, the switch's own API, and the SMTP server header that may not set a tenant.

// reFieldName is a header field name (RFC 5322): printable ASCII except the colon, not empty.
var reFieldName = regexp.MustCompile(`^[\x21-\x39\x3b-\x7e]+$`)

// sesReservedHeaders are the headers the tenant feature owns, by their canonical names: the campaign's
// own headers may not set them, so a user's header cannot choose or override a tenant.
var sesReservedHeaders = map[string]bool{
	"X-Ses-Tenant":            true,
	"X-Ses-Configuration-Set": true,
}

func strDeref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// badCampaignHeader returns the name of the first header a campaign may not have, or "": a name that
// is not a header field name (a mail with it would be built wrong), a reserved SES header, or a value
// with a line break (a template expression may produce one at the send, which the messenger removes).
func badCampaignHeader(headers []map[string]string) string {
	for _, set := range headers {
		for k, v := range set {
			if !reFieldName.MatchString(k) || sesReservedHeaders[textproto.CanonicalMIMEHeaderKey(k)] {
				return k
			}
			if !strings.Contains(v, "{{") && strings.ContainsAny(v, "\r\n") {
				return k
			}
		}
	}
	return ""
}

// badServerHeaders returns true when an SMTP server's headers set the tenant header: the tenant is
// chosen per team, not per server.
func badServerHeaders(headers []map[string]string) bool {
	for _, set := range headers {
		for k := range set {
			if textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(k)) == "X-Ses-Tenant" {
				return true
			}
		}
	}
	return false
}

// sesTenantSettingsKeys are the settings that only the SES tenant API changes.
func isSESTenantKey(key string) bool {
	return key == "axm.ses_tenant_enabled" || key == "axm.ses_tenant_default"
}

// GetSESTenantSettings returns the switch, the default tenant and their revision.
func (a *App) GetSESTenantSettings(c echo.Context) error {
	s, err := a.core.GetSESTenantSettings()
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, okResp{s})
}

// UpdateSESTenantSettings changes the switch and the default tenant (LST-108). It is a call of its
// own: the general settings form never writes these two. Turning the switch off needs no revision
// and always works; turning it on or changing the default needs the revision that was read.
func (a *App) UpdateSESTenantSettings(c echo.Context) error {
	var req struct {
		Enabled  *bool   `json:"enabled"`
		Default  *string `json:"default"`
		Revision string  `json:"revision"`
	}
	if err := c.Bind(&req); err != nil {
		return err
	}
	// The switch must be named: an empty body is not an emergency off.
	if req.Enabled == nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.Ts("globals.messages.invalidFields", "name", "enabled"))
	}
	before, err := a.core.GetSESTenantSettings()
	if err != nil {
		return err
	}
	out, err := a.core.UpdateSESTenantSettings(*req.Enabled, req.Default, req.Revision)
	if err != nil {
		return err
	}

	var keys []string
	if before.Enabled != out.Enabled {
		keys = append(keys, "axm.ses_tenant_enabled")
	}
	if before.Default != out.Default {
		keys = append(keys, "axm.ses_tenant_default")
	}
	if len(keys) > 0 {
		a.auditSettings(c, keys)
	}
	return c.JSON(http.StatusOK, okResp{out})
}

// sesInfoForAudit is what the audit rows of a start or a schedule say about the tenant.
func sesInfoForAudit(info core.SESTenantInfo) map[string]any {
	return map[string]any{"name": info.Name, "source": info.Source, "team_id": info.TeamID}
}
