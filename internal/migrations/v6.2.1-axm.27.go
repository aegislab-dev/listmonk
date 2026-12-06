package migrations

import (
	"log"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V6_2_1_axm_27 adds the SES tenant of a team (LST-108): the column on the team role, the table
// that records the team and tenant of each campaign when it is started, and the two settings
// (the switch and the default tenant). It only adds; running it again changes nothing.
func V6_2_1_axm_27(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf, lo *log.Logger) error {
	_, err := db.Exec(`-- AXM team SES tenants (LST-108). Keep this block identical to V6_2_1_axm_27.
-- The SES tenant of a team, kept on the team role (not on the tag: the name of a team may change).
ALTER TABLE roles ADD COLUMN IF NOT EXISTS axm_ses_tenant VARCHAR(64) NULL;

-- Who sent a campaign and the tenant its mail goes out with. team_* is the team of the user who
-- started (or scheduled) it; tenant is the name that the pre-send confirmation showed and the
-- sender uses (NULL = no tenant header). A team that is deleted leaves the name that was
-- confirmed.
CREATE TABLE IF NOT EXISTS axm_campaign_ses_tenants (
    campaign_id     INTEGER PRIMARY KEY REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    team_role_id    INTEGER NULL REFERENCES roles(id) ON DELETE SET NULL ON UPDATE CASCADE,
    team_set_by     INTEGER NULL REFERENCES users(id) ON DELETE SET NULL ON UPDATE CASCADE,
    team_set_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    tenant          VARCHAR(64) NULL,
    tenant_source   TEXT NOT NULL,
    tenant_set_by   INTEGER NULL REFERENCES users(id) ON DELETE SET NULL ON UPDATE CASCADE,
    tenant_set_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- The switch and the default tenant. They are changed only through their own API.
INSERT INTO settings (key, value) VALUES
    ('axm.ses_tenant_enabled', 'false'),
    ('axm.ses_tenant_default', '""')
    ON CONFLICT DO NOTHING;
-- End of AXM team SES tenants.`)
	return err
}
