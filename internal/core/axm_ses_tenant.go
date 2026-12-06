package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	"github.com/lib/pq"

	"github.com/knadh/listmonk/models"
)

// AXM (LST-108): the SES tenant of a campaign's mail. One rule decides the name: SESTenantFor reads
// everything it judges by (the campaign's state and messenger, what was recorded for it, the team of
// the user, the switch and the default) from one query and gives the name and where it came from.
// The pre-send confirmation, the status change and the test send all ask it, and nothing else
// chooses a tenant. Whether the name is attached to a mail is the sender's own decision at the moment
// it hands the mail over (internal/manager/axm_ses_tenant.go).

// The places a tenant name comes from (SESTenantInfo.Source).
const (
	SESTenantTeam             = "team"               // the tenant of the team of whoever sends
	SESTenantDefaultNoTeam    = "default_no_team"    // the default: the sender is in no team
	SESTenantDefaultEmptyTeam = "default_empty_team" // the default: the team has no tenant
	SESTenantNone             = "none"               // no name: the mail goes out for the account
	SESTenantOff              = "off"                // the switch is off
	SESTenantNotEmail         = "not_email"          // the campaign does not go by SMTP
)

// SESTenantInfo is the answer of SESTenantFor.
type SESTenantInfo struct {
	// Name is the tenant ("" = none). Source tells where it comes from, TeamID and TeamName
	// which team that is (0 and "" when the sender has none).
	Name     string `json:"name"`
	Source   string `json:"source"`
	TeamID   int    `json:"team_id"`
	TeamName string `json:"team_name"`

	// Enabled is the switch as it was read; the callers keep the sender's copy of it up to date.
	Enabled bool `json:"-"`

	status    string
	hasRecord bool
	recTeamID *int
	// newTeam: the team of this campaign is (re)set by whoever starts it now.
	newTeam bool
	// teamID is the team to record: the recorded one, or the sender's.
	teamID *int
}

// sesInputs is the row of axm-ses-tenant-inputs.
type sesInputs struct {
	Status         string  `db:"status"`
	Messenger      string  `db:"messenger"`
	HasRecord      bool    `db:"has_record"`
	RecTeamID      *int    `db:"rec_team_id"`
	RecTeamName    *string `db:"rec_team_name"`
	RecTeamTenant  *string `db:"rec_team_tenant"`
	RecTenant      *string `db:"rec_tenant"`
	RecSource      string  `db:"rec_source"`
	UserTeamID     *int    `db:"user_team_id"`
	UserTeamName   *string `db:"user_team_name"`
	UserTeamTenant *string `db:"user_team_tenant"`
	Enabled        bool    `db:"enabled"`
	DefaultTenant  string  `db:"default_tenant"`

	// Reconfirm: the save of a scheduled campaign settles its tenant again (not read from the row).
	Reconfirm bool `db:"-"`
}

func strOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// IsEmailMessenger tells whether a campaign's messenger goes by SMTP ("email" or "email-<name>").
func IsEmailMessenger(m string) bool {
	return m == "email" || strings.HasPrefix(m, "email-")
}

// resolveSESTenant is the rule (LST-108). It is a function of the row alone.
//
//   - A campaign that does not go by SMTP has no tenant (not_email), and so has everything while the
//     switch is off (a draft or a paused campaign still gets its team settled, see below).
//   - A running or scheduled campaign has the tenant that was confirmed when it was started or
//     scheduled (the recorded snapshot); with no record, none.
//   - A draft, and a paused campaign with no record, take the team of whoever sends now. A paused
//     campaign with a record keeps the team it was started with.
//   - The tenant of that team; when the team has none, the default; with no team, the default; with
//     no default, none.
func resolveSESTenant(in sesInputs) SESTenantInfo {
	info := SESTenantInfo{Source: SESTenantNone, Enabled: in.Enabled, status: in.Status, hasRecord: in.HasRecord, recTeamID: in.RecTeamID}
	live := in.Status == models.CampaignStatusRunning || in.Status == models.CampaignStatusScheduled
	if live && !in.Reconfirm {
		if !IsEmailMessenger(in.Messenger) {
			info.Source = SESTenantNotEmail
			return info
		}
		if !in.Enabled {
			info.Source = SESTenantOff
			return info
		}
		if in.HasRecord {
			info.Name = strOf(in.RecTenant)
			info.Source = in.RecSource
			if info.Source == "" {
				info.Source = SESTenantNone
			}
			if in.RecTeamID != nil {
				info.TeamID, info.TeamName = *in.RecTeamID, strOf(in.RecTeamName)
			}
		}
		return info
	}

	// The team: the recorded one for a paused (or, when the save of a scheduled campaign settles it
	// again, a scheduled) campaign that has a record, otherwise the sender's. The team is settled
	// whatever the messenger and the switch are, so that a campaign scheduled for a webhook and changed
	// to SMTP later, or started while the switch is off, still has its sender's team.
	var (
		teamID     *int
		teamName   string
		teamTenant string
	)
	if (in.Status == models.CampaignStatusPaused || in.Reconfirm) && in.HasRecord {
		teamID, teamName, teamTenant = in.RecTeamID, strOf(in.RecTeamName), strOf(in.RecTeamTenant)
	} else {
		info.newTeam = true
		teamID, teamName, teamTenant = in.UserTeamID, strOf(in.UserTeamName), strOf(in.UserTeamTenant)
	}
	info.teamID = teamID
	if teamID != nil {
		info.TeamID, info.TeamName = *teamID, teamName
	}
	if !IsEmailMessenger(in.Messenger) {
		info.Source = SESTenantNotEmail
		return info
	}
	// With the switch off there is no tenant, but the team is still settled (and recorded when the
	// campaign is started) so that a campaign started while it is off keeps its sender's team and
	// gets that team's tenant when it is resumed after the switch is turned on.
	if !in.Enabled {
		info.Source = SESTenantOff
		return info
	}
	switch {
	case teamID != nil && teamTenant != "":
		info.Name, info.Source = teamTenant, SESTenantTeam
	case in.DefaultTenant != "":
		info.Name = in.DefaultTenant
		info.Source = SESTenantDefaultNoTeam
		if teamID != nil {
			info.Source = SESTenantDefaultEmptyTeam
		}
	}
	return info
}

// sesTenantFail wraps a database error.
func (c *Core) sesTenantFail(err error) error {
	c.log.Printf("error reading the SES tenant: %v", pqErrMsg(err))
	return echo.NewHTTPError(http.StatusInternalServerError, c.i18n.T("globals.messages.internalError"))
}

// SESTenantFor is the tenant of campaign campID for the user userID who confirms, starts or tests it
// (LST-108). It takes nothing but the two IDs, so every caller gets the same answer from the same
// database state.
func (c *Core) SESTenantFor(campID, userID int) (SESTenantInfo, error) {
	return c.SESTenantForMessenger(campID, userID, "")
}

// SESTenantForMessenger is SESTenantFor for a test send whose request names a messenger of its own
// (a draft saved for a webhook may be tested by SMTP): that messenger, not the stored one, decides
// whether the mail goes by SMTP. "" means the campaign's own.
func (c *Core) SESTenantForMessenger(campID, userID int, messenger string) (SESTenantInfo, error) {
	var in sesInputs
	if err := c.q.AxmSESTenantInputs.Get(&in, campID, userID, messenger); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SESTenantInfo{}, echo.NewHTTPError(http.StatusBadRequest,
				c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
		}
		return SESTenantInfo{}, c.sesTenantFail(err)
	}
	return resolveSESTenant(in), nil
}

// sesTenantForTx is SESTenantFor on a transaction (the campaign row is locked by it).
func (c *Core) sesTenantForTx(tx *sqlx.Tx, campID, userID int) (SESTenantInfo, error) {
	var in sesInputs
	if err := tx.Stmtx(c.q.AxmSESTenantInputs).Get(&in, campID, userID, ""); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SESTenantInfo{}, echo.NewHTTPError(http.StatusBadRequest,
				c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
		}
		return SESTenantInfo{}, c.sesTenantFail(err)
	}
	return resolveSESTenant(in), nil
}

// confirmSESTenant runs inside the status change of campaign campID from one status to another by
// user userID. When the change starts or schedules the campaign (a draft or a paused campaign becoming
// running or scheduled) it settles the tenant by the one rule and records the team and the tenant.
// Nothing shows the tenant to the user, so there is nothing to compare it with: what is recorded is
// what the sender uses. A change that does not start anything, and a call with no user (the server
// itself), records nothing.
func (c *Core) confirmSESTenant(tx *sqlx.Tx, campID int, fromStatus, toStatus string, userID int) error {
	starts := (fromStatus == models.CampaignStatusDraft || fromStatus == models.CampaignStatusPaused) &&
		(toStatus == models.CampaignStatusRunning || toStatus == models.CampaignStatusScheduled)
	if !starts || userID <= 0 {
		return nil
	}
	return c.recordSESTenant(tx, campID, userID, false)
}

// reconfirmSESTenant settles the tenant of a scheduled campaign again after its save changed it (for
// example the messenger of a campaign scheduled for a webhook was changed to SMTP): the snapshot the
// sender uses was taken for the old messenger. The team stays the recorded one; a record without a
// team takes the team of the user who saves (userID 0: none).
func (c *Core) reconfirmSESTenant(tx *sqlx.Tx, campID, userID int) error {
	return c.recordSESTenant(tx, campID, userID, true)
}

func (c *Core) recordSESTenant(tx *sqlx.Tx, campID, userID int, reconfirm bool) error {
	var in sesInputs
	if err := tx.Stmtx(c.q.AxmSESTenantInputs).Get(&in, campID, userID, ""); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return echo.NewHTTPError(http.StatusBadRequest,
				c.i18n.Ts("globals.messages.notFound", "name", "{globals.terms.campaign}"))
		}
		return c.sesTenantFail(err)
	}
	if reconfirm {
		// Only a save that makes a campaign go by SMTP that was recorded as not going by SMTP (or has no
		// record) settles it again. Any other save (a title, the schedule, another user saving, the
		// switch being off meanwhile) leaves what was confirmed when it was scheduled as it is.
		if !IsEmailMessenger(in.Messenger) || (in.HasRecord && in.RecSource != SESTenantNotEmail) {
			return nil
		}
	}
	in.Reconfirm = reconfirm
	info := resolveSESTenant(in)
	var by any
	if userID > 0 {
		by = userID
	}

	// A paused campaign that has a record keeps its team: the rule above read it from the record.
	var team any
	if info.teamID != nil {
		team = *info.teamID
	}
	var tenant any
	if info.Name != "" {
		tenant = info.Name
	}
	if _, err := tx.Exec(`INSERT INTO axm_campaign_ses_tenants (campaign_id, team_role_id, team_set_by, team_set_at, tenant, tenant_source, tenant_set_by, tenant_set_at)
		VALUES ($1, $2, $3, NOW(), $4, $5, $3, NOW())
		ON CONFLICT (campaign_id) DO UPDATE SET
			team_role_id = CASE WHEN $6::BOOLEAN THEN EXCLUDED.team_role_id ELSE axm_campaign_ses_tenants.team_role_id END,
			team_set_by  = CASE WHEN $6::BOOLEAN THEN EXCLUDED.team_set_by  ELSE axm_campaign_ses_tenants.team_set_by  END,
			team_set_at  = CASE WHEN $6::BOOLEAN THEN NOW()                 ELSE axm_campaign_ses_tenants.team_set_at  END,
			tenant = EXCLUDED.tenant, tenant_source = EXCLUDED.tenant_source,
			tenant_set_by = EXCLUDED.tenant_set_by, tenant_set_at = NOW()`,
		campID, team, by, tenant, info.Source, info.newTeam); err != nil {
		return c.sesTenantFail(err)
	}
	return nil
}

// SESTenantSettings is the switch and the default tenant (LST-108). Revision is the later update time
// of the two settings, as text.
type SESTenantSettings struct {
	Enabled  bool   `db:"enabled" json:"enabled"`
	Default  string `db:"default_tenant" json:"default"`
	Revision string `db:"revision" json:"revision"`
}

// GetSESTenantSettings reads the switch and the default tenant.
func (c *Core) GetSESTenantSettings() (SESTenantSettings, error) {
	var s SESTenantSettings
	if err := c.q.AxmSESTenantSettings.Get(&s); err != nil {
		return s, c.sesTenantFail(err)
	}
	return s, nil
}

// SESTenantEnabled reads only the switch, for the sender's refresh.
func (c *Core) SESTenantEnabled() (bool, error) {
	s, err := c.GetSESTenantSettings()
	return s.Enabled, err
}

// UpdateSESTenantSettings changes the switch and the default tenant (LST-108). They are not part of
// the general settings: a full save of that form cannot overwrite them. Turning the switch off (with
// the default left as it is) always succeeds, whatever revision the caller holds, so that the
// emergency off cannot fail. Turning it on or changing the default needs the revision that was read
// (409 when somebody changed them since).
func (c *Core) UpdateSESTenantSettings(enabled bool, defPtr *string, revision string) (SESTenantSettings, error) {
	// A nil default leaves it as it is (the emergency off sends only the switch).
	var def string
	if defPtr != nil {
		def = strings.TrimSpace(*defPtr)
		if def != "" && !ValidSESTenant(def) {
			return SESTenantSettings{}, echo.NewHTTPError(http.StatusBadRequest, c.i18n.T("teams.sesTenantInvalid"))
		}
	}
	tx, err := c.db.Beginx()
	if err != nil {
		return SESTenantSettings{}, c.sesTenantFail(err)
	}
	defer tx.Rollback()
	// Lock both rows, in key order, before reading them.
	var keys []string
	if err := tx.Select(&keys, `SELECT key FROM settings WHERE key IN ('axm.ses_tenant_enabled', 'axm.ses_tenant_default') ORDER BY key FOR UPDATE`); err != nil {
		return SESTenantSettings{}, c.sesTenantFail(err)
	}
	if len(keys) != 2 {
		return SESTenantSettings{}, c.sesTenantFail(errors.New("the SES tenant settings rows are missing"))
	}
	var cur SESTenantSettings
	if err := tx.Stmtx(c.q.AxmSESTenantSettings).Get(&cur); err != nil {
		return SESTenantSettings{}, c.sesTenantFail(err)
	}
	if defPtr == nil {
		def = cur.Default
	}
	if !(cur.Enabled && !enabled && def == cur.Default) && !(cur.Enabled == enabled && def == cur.Default) {
		// A turn on or a change of the default: it must have been made from what is stored now.
		if revision != cur.Revision {
			return SESTenantSettings{}, echo.NewHTTPError(http.StatusConflict, c.i18n.T("settings.sesTenantChanged"))
		}
	}
	if cur.Enabled == enabled && def == cur.Default {
		return cur, nil
	}
	set := func(key string, v string) error {
		_, err := tx.Exec(`UPDATE settings SET value = $2::JSONB, updated_at = NOW() WHERE key = $1`, key, v)
		return err
	}
	if cur.Enabled != enabled {
		v := "false"
		if enabled {
			v = "true"
		}
		if err := set("axm.ses_tenant_enabled", v); err != nil {
			return SESTenantSettings{}, c.sesTenantFail(err)
		}
	}
	if def != cur.Default {
		b, _ := json.Marshal(def)
		if err := set("axm.ses_tenant_default", string(b)); err != nil {
			return SESTenantSettings{}, c.sesTenantFail(err)
		}
	}
	var out SESTenantSettings
	if err := tx.Stmtx(c.q.AxmSESTenantSettings).Get(&out); err != nil {
		return SESTenantSettings{}, c.sesTenantFail(err)
	}
	if err := tx.Commit(); err != nil {
		return SESTenantSettings{}, c.sesTenantFail(err)
	}
	return out, nil
}

// NextSESTenants reads the confirmed tenants of the campaigns the sender picks up, by campaign ID.
func (c *Core) NextSESTenants(ids []int) (map[int]string, error) {
	out := map[int]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		CampaignID int    `db:"campaign_id"`
		Tenant     string `db:"tenant"`
	}
	if err := c.q.AxmNextSESTenants.Select(&rows, pq.Array(ids)); err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.CampaignID] = r.Tenant
	}
	return out, nil
}
