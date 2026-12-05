-- AXM team SES tenants (LST-108).

-- name: axm-ses-tenant-inputs
-- The only input of the tenant rule (core.SESTenantFor), read as one row: the campaign's status and
-- messenger, what was recorded for it (team and the confirmed tenant), the team of user $2 (a list
-- role with a team tag) and its tenant, the tenant of the recorded team, and the switch and the
-- default. The caller gives only the IDs (and, for a test send, the messenger the request names
-- instead of the stored one; '' = the stored one), so nothing it read earlier can differ from this.
SELECT c.status::TEXT AS status, COALESCE(NULLIF($3, ''), c.messenger) AS messenger,
    (r.campaign_id IS NOT NULL) AS has_record,
    r.team_role_id AS rec_team_id, rt.name AS rec_team_name, rt.axm_ses_tenant AS rec_team_tenant,
    r.tenant AS rec_tenant, COALESCE(r.tenant_source, '') AS rec_source,
    ut.id AS user_team_id, ut.name AS user_team_name, ut.axm_ses_tenant AS user_team_tenant,
    COALESCE((SELECT value = 'true'::JSONB FROM settings WHERE key = 'axm.ses_tenant_enabled'), FALSE) AS enabled,
    COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'axm.ses_tenant_default'), '') AS default_tenant
FROM campaigns c
LEFT JOIN axm_campaign_ses_tenants r ON r.campaign_id = c.id
LEFT JOIN roles rt ON rt.id = r.team_role_id
LEFT JOIN users u ON u.id = $2
LEFT JOIN roles ut ON ut.id = u.list_role_id AND ut.parent_id IS NULL AND ut.type = 'list' AND ut.axm_team_tag IS NOT NULL
WHERE c.id = $1;

-- name: axm-ses-tenant-settings
-- The switch and the default tenant, and the revision of the pair (the later of the two updated_at).
-- $1 is TRUE to lock the rows for a change.
SELECT
    COALESCE((SELECT value = 'true'::JSONB FROM settings WHERE key = 'axm.ses_tenant_enabled'), FALSE) AS enabled,
    COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'axm.ses_tenant_default'), '') AS default_tenant,
    COALESCE((SELECT TO_CHAR(MAX(updated_at) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
        FROM settings WHERE key IN ('axm.ses_tenant_enabled', 'axm.ses_tenant_default')), '') AS revision;

-- name: axm-next-ses-tenants
-- The confirmed tenants of campaigns $1 (the snapshot the sender uses).
SELECT campaign_id, COALESCE(tenant, '') AS tenant FROM axm_campaign_ses_tenants WHERE campaign_id = ANY($1::INT[]);
