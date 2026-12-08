DROP TYPE IF EXISTS list_type CASCADE; CREATE TYPE list_type AS ENUM ('public', 'private', 'temporary');
DROP TYPE IF EXISTS list_optin CASCADE; CREATE TYPE list_optin AS ENUM ('single', 'double');
DROP TYPE IF EXISTS list_status CASCADE; CREATE TYPE list_status AS ENUM ('active', 'archived');
DROP TYPE IF EXISTS subscriber_status CASCADE; CREATE TYPE subscriber_status AS ENUM ('enabled', 'disabled', 'blocklisted');
DROP TYPE IF EXISTS subscription_status CASCADE; CREATE TYPE subscription_status AS ENUM ('unconfirmed', 'confirmed', 'unsubscribed');
DROP TYPE IF EXISTS campaign_status CASCADE; CREATE TYPE campaign_status AS ENUM ('draft', 'running', 'scheduled', 'paused', 'cancelled', 'finished');
DROP TYPE IF EXISTS campaign_type CASCADE; CREATE TYPE campaign_type AS ENUM ('regular', 'optin');
DROP TYPE IF EXISTS content_type CASCADE; CREATE TYPE content_type AS ENUM ('richtext', 'html', 'plain', 'markdown', 'visual');
DROP TYPE IF EXISTS bounce_type CASCADE; CREATE TYPE bounce_type AS ENUM ('soft', 'hard', 'complaint');
DROP TYPE IF EXISTS template_type CASCADE; CREATE TYPE template_type AS ENUM ('campaign', 'campaign_visual', 'tx');
DROP TYPE IF EXISTS user_type CASCADE; CREATE TYPE user_type AS ENUM ('user', 'api');
DROP TYPE IF EXISTS user_status CASCADE; CREATE TYPE user_status AS ENUM ('enabled', 'disabled');
DROP TYPE IF EXISTS role_type CASCADE; CREATE TYPE role_type AS ENUM ('user', 'list');
DROP TYPE IF EXISTS twofa_type CASCADE; CREATE TYPE twofa_type AS ENUM ('none', 'totp');

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- subscribers
DROP TABLE IF EXISTS subscribers CASCADE;
CREATE TABLE subscribers (
    id              SERIAL PRIMARY KEY,
    uuid uuid       NOT NULL UNIQUE,
    email           TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    attribs         JSONB NOT NULL DEFAULT '{}',
    status          subscriber_status NOT NULL DEFAULT 'enabled',

    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
DROP INDEX IF EXISTS idx_subs_email; CREATE UNIQUE INDEX idx_subs_email ON subscribers(LOWER(email));
DROP INDEX IF EXISTS idx_subs_status; CREATE INDEX idx_subs_status ON subscribers(status);
DROP INDEX IF EXISTS idx_subs_id_status; CREATE INDEX idx_subs_id_status ON subscribers(id, status);
DROP INDEX IF EXISTS idx_subs_created_at; CREATE INDEX idx_subs_created_at ON subscribers(created_at);
DROP INDEX IF EXISTS idx_subs_updated_at; CREATE INDEX idx_subs_updated_at ON subscribers(updated_at);

-- lists
DROP TABLE IF EXISTS lists CASCADE;
CREATE TABLE lists (
    axm_filter JSONB NULL,
    -- The column preset the subscribers table shows for this list (see core.ColumnPresets).
    axm_preset TEXT NOT NULL DEFAULT 'creator',
    id              SERIAL PRIMARY KEY,
    uuid            uuid NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    type            list_type NOT NULL,
    optin           list_optin NOT NULL DEFAULT 'single',
    status          list_status NOT NULL DEFAULT 'active',
    tags            VARCHAR(100)[],
    description     TEXT NOT NULL DEFAULT '',

    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
DROP INDEX IF EXISTS idx_lists_type; CREATE INDEX idx_lists_type ON lists(type);
DROP INDEX IF EXISTS idx_lists_optin; CREATE INDEX idx_lists_optin ON lists(optin);
DROP INDEX IF EXISTS idx_lists_status; CREATE INDEX idx_lists_status ON lists(status);
DROP INDEX IF EXISTS idx_lists_name; CREATE INDEX idx_lists_name ON lists(name);
DROP INDEX IF EXISTS idx_lists_created_at; CREATE INDEX idx_lists_created_at ON lists(created_at);
DROP INDEX IF EXISTS idx_lists_updated_at; CREATE INDEX idx_lists_updated_at ON lists(updated_at);


DROP TABLE IF EXISTS subscriber_lists CASCADE;
CREATE TABLE subscriber_lists (
    subscriber_id      INTEGER REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    list_id            INTEGER NULL REFERENCES lists(id) ON DELETE CASCADE ON UPDATE CASCADE,
    meta               JSONB NOT NULL DEFAULT '{}',
    status             subscription_status NOT NULL DEFAULT 'unconfirmed',

    created_at         TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at         TIMESTAMP WITH TIME ZONE DEFAULT NOW(),

    PRIMARY KEY(subscriber_id, list_id)
);
DROP INDEX IF EXISTS idx_sub_lists_sub_id; CREATE INDEX idx_sub_lists_sub_id ON subscriber_lists(subscriber_id);
DROP INDEX IF EXISTS idx_sub_lists_list_id; CREATE INDEX idx_sub_lists_list_id ON subscriber_lists(list_id);
DROP INDEX IF EXISTS idx_sub_lists_status; CREATE INDEX idx_sub_lists_status ON subscriber_lists(status);

-- templates
DROP TABLE IF EXISTS templates CASCADE;
CREATE TABLE templates (
    id              SERIAL PRIMARY KEY,
    name            TEXT NOT NULL,
    type            template_type NOT NULL DEFAULT 'campaign',
    subject         TEXT NOT NULL,
    body            TEXT NOT NULL,
    body_source     TEXT NULL,
    is_default      BOOLEAN NOT NULL DEFAULT false,

    created_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE UNIQUE INDEX ON templates (is_default) WHERE is_default = true;


-- campaigns
DROP TABLE IF EXISTS campaigns CASCADE;
CREATE TABLE campaigns (
    id               SERIAL PRIMARY KEY,
    uuid uuid        NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    subject          TEXT NOT NULL,
    from_email       TEXT NOT NULL,
    reply_to         TEXT NOT NULL DEFAULT '',
    body             TEXT NOT NULL,
    body_source      TEXT NULL,
    altbody          TEXT NULL,
    content_type     content_type NOT NULL DEFAULT 'richtext',
    send_at          TIMESTAMP WITH TIME ZONE,
    headers          JSONB NOT NULL DEFAULT '[]',
    attribs          JSONB NOT NULL DEFAULT '{}',
    status           campaign_status NOT NULL DEFAULT 'draft',
    tags             VARCHAR(100)[],

    -- The subscription statuses of subscribers to which a campaign will be sent.
    -- For opt-in campaigns, this will be 'unsubscribed'.
    type campaign_type DEFAULT 'regular',

    -- The ID of the messenger backend used to send this campaign.
    messenger        TEXT NOT NULL,
    template_id      INTEGER REFERENCES templates(id) ON DELETE SET NULL,

    -- Progress and stats.
    to_send            INT NOT NULL DEFAULT 0,
    sent               INT NOT NULL DEFAULT 0,
    max_subscriber_id  INT NOT NULL DEFAULT 0,
    last_subscriber_id INT NOT NULL DEFAULT 0,

    -- Publishing.
    archive             BOOLEAN NOT NULL DEFAULT false,
    archive_slug        TEXT NULL UNIQUE,
    archive_template_id INTEGER REFERENCES templates(id) ON DELETE SET NULL,
    archive_meta        JSONB NOT NULL DEFAULT '{}',

    started_at       TIMESTAMP WITH TIME ZONE,
    created_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
DROP INDEX IF EXISTS idx_camps_status; CREATE INDEX idx_camps_status ON campaigns(status);
DROP INDEX IF EXISTS idx_camps_name; CREATE INDEX idx_camps_name ON campaigns(name);
DROP INDEX IF EXISTS idx_camps_created_at; CREATE INDEX idx_camps_created_at ON campaigns(created_at);
DROP INDEX IF EXISTS idx_camps_updated_at; CREATE INDEX idx_camps_updated_at ON campaigns(updated_at);


DROP TABLE IF EXISTS campaign_lists CASCADE;
CREATE TABLE campaign_lists (
    id           BIGSERIAL PRIMARY KEY,
    campaign_id  INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,

    -- Lists may be deleted, so list_id is nullable
    -- and a copy of the original list name is maintained here.
    list_id      INTEGER NULL REFERENCES lists(id) ON DELETE SET NULL ON UPDATE CASCADE,
    list_name    TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX ON campaign_lists (campaign_id, list_id);
DROP INDEX IF EXISTS idx_camp_lists_camp_id; CREATE INDEX idx_camp_lists_camp_id ON campaign_lists(campaign_id);
DROP INDEX IF EXISTS idx_camp_lists_list_id; CREATE INDEX idx_camp_lists_list_id ON campaign_lists(list_id);

DROP TABLE IF EXISTS campaign_views CASCADE;
CREATE TABLE campaign_views (
    id               BIGSERIAL PRIMARY KEY,
    campaign_id      INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,

    -- Subscribers may be deleted, but the view counts should remain.
    subscriber_id    INTEGER NULL REFERENCES subscribers(id) ON DELETE SET NULL ON UPDATE CASCADE,
    created_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
DROP INDEX IF EXISTS idx_views_camp_id; CREATE INDEX idx_views_camp_id ON campaign_views(campaign_id);
DROP INDEX IF EXISTS idx_views_subscriber_id; CREATE INDEX idx_views_subscriber_id ON campaign_views(subscriber_id);
DROP INDEX IF EXISTS idx_views_date; CREATE INDEX idx_views_date ON campaign_views(created_at);

-- media
DROP TABLE IF EXISTS media CASCADE;
CREATE TABLE media (
    id               SERIAL PRIMARY KEY,
    uuid uuid        NOT NULL UNIQUE,
    provider         TEXT NOT NULL DEFAULT '',
    filename         TEXT NOT NULL,
    content_type     TEXT NOT NULL DEFAULT 'application/octet-stream',
    thumb            TEXT NOT NULL,
    meta             JSONB NOT NULL DEFAULT '{}',
    created_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
DROP INDEX IF EXISTS idx_media_filename; CREATE INDEX idx_media_filename ON media(provider, filename);

-- campaign_media
DROP TABLE IF EXISTS campaign_media CASCADE;
CREATE TABLE campaign_media (
    campaign_id  INTEGER REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,

    -- Media items may be deleted, so media_id is nullable
    -- and a copy of the original name is maintained here.
    media_id     INTEGER NULL REFERENCES media(id) ON DELETE SET NULL ON UPDATE CASCADE,

    filename     TEXT NOT NULL DEFAULT ''
);
DROP INDEX IF EXISTS idx_camp_media_id; CREATE UNIQUE INDEX idx_camp_media_id ON campaign_media (campaign_id, media_id);
DROP INDEX IF EXISTS idx_camp_media_camp_id; CREATE INDEX idx_camp_media_camp_id ON campaign_media(campaign_id);


-- links
DROP TABLE IF EXISTS links CASCADE;
CREATE TABLE links (
    id               SERIAL PRIMARY KEY,
    uuid uuid        NOT NULL UNIQUE,
    url              TEXT NOT NULL UNIQUE,
    created_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

DROP TABLE IF EXISTS link_clicks CASCADE;
CREATE TABLE link_clicks (
    id               BIGSERIAL PRIMARY KEY,
    campaign_id      INTEGER NULL REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    link_id          INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE ON UPDATE CASCADE,

    -- Subscribers may be deleted, but the link counts should remain.
    subscriber_id    INTEGER NULL REFERENCES subscribers(id) ON DELETE SET NULL ON UPDATE CASCADE,
    created_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
DROP INDEX IF EXISTS idx_clicks_camp_id; CREATE INDEX idx_clicks_camp_id ON link_clicks(campaign_id);
DROP INDEX IF EXISTS idx_clicks_link_id; CREATE INDEX idx_clicks_link_id ON link_clicks(link_id);
DROP INDEX IF EXISTS idx_clicks_sub_id; CREATE INDEX idx_clicks_sub_id ON link_clicks(subscriber_id);
DROP INDEX IF EXISTS idx_clicks_date; CREATE INDEX idx_clicks_date ON link_clicks(created_at);

-- settings
DROP TABLE IF EXISTS settings CASCADE;
CREATE TABLE settings (
    key             TEXT NOT NULL UNIQUE,
    value           JSONB NOT NULL DEFAULT '{}',
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
DROP INDEX IF EXISTS idx_settings_key; CREATE INDEX idx_settings_key ON settings(key);
INSERT INTO settings (key, value) VALUES
    ('axm.sender_domains', '[]'),
    ('axm.test_domains', '[]'),
    ('axm.default_from', '""'),
    ('axm.default_reply_to', '""'),
    ('axm.from_addresses', '[]'),
    ('axm.business_footer', '{"enabled": false, "company_name": "", "representative": "", "registration_no": "", "address": "", "phone": "", "email": "", "extra": ""}'),
    ('app.site_name', '"Mailing list"'),
    ('app.root_url', '"http://localhost:9000"'),
    ('app.favicon_url', '""'),
    ('app.from_email', '"listmonk <noreply@listmonk.yoursite.com>"'),
    ('app.logo_url', '""'),
    ('app.concurrency', '10'),
    ('app.message_rate', '10'),
    ('app.batch_size', '1000'),
    ('app.max_send_errors', '1000'),
    ('app.message_sliding_window', 'false'),
    ('app.message_sliding_window_duration', '"1h"'),
    ('app.message_sliding_window_rate', '10000'),
    ('app.cache_slow_queries', 'false'),
    ('app.cache_slow_queries_interval', '"0 3 * * *"'),
    ('app.enable_public_archive', 'true'),
    ('app.enable_public_subscription_page', 'true'),
    ('app.show_optin_page', 'true'),
    ('app.enable_public_archive_rss_content', 'true'),
    ('app.send_optin_confirmation', 'true'),
    ('app.check_updates', 'true'),
    ('app.notify_emails', '[]'),
    ('app.lang', '"en"'),
    ('privacy.individual_tracking', 'false'),
    ('privacy.disable_tracking', 'false'),
    ('privacy.unsubscribe_header', 'true'),
    ('privacy.allow_blocklist', 'true'),
    ('privacy.allow_export', 'true'),
    ('privacy.allow_wipe', 'true'),
    ('privacy.allow_preferences', 'true'),
    ('privacy.exportable', '["profile", "subscriptions", "campaign_views", "link_clicks"]'),
    ('privacy.domain_blocklist', '[]'),
    ('privacy.domain_allowlist', '[]'),
    ('privacy.record_optin_ip', 'false'),
    ('security.captcha', '{"altcha": {"enabled": false, "complexity": 300000}, "hcaptcha": {"enabled": false, "key": "", "secret": ""}}'),
    ('security.oidc', '{"enabled": false, "provider_url": "", "provider_name": "", "client_id": "", "client_secret": "", "auto_create_users": false, "default_user_role_id": null, "default_list_role_id": null}'),
    ('security.trusted_urls', '[]'),
    ('upload.provider', '"filesystem"'),
    ('upload.max_file_size', '5000'),
    ('upload.extensions', '["jpg","jpeg","png","gif","svg","*"]'),
    ('upload.filesystem.upload_path', '"uploads"'),
    ('upload.filesystem.upload_uri', '"/uploads"'),
    ('upload.s3.url', '"https://ap-south-1.s3.amazonaws.com"'),
    ('upload.s3.public_url', '""'),
    ('upload.s3.aws_access_key_id', '""'),
    ('upload.s3.aws_secret_access_key', '""'),
    ('upload.s3.aws_default_region', '"ap-south-1"'),
    ('upload.s3.bucket', '""'),
    ('upload.s3.bucket_domain', '""'),
    ('upload.s3.bucket_path', '"/"'),
    ('upload.s3.bucket_type', '"public"'),
    ('upload.s3.expiry', '"167h"'),
    ('smtp',
        '[{"enabled":true, "host":"smtp.yoursite.com","port":25,"auth_protocol":"cram","username":"username","password":"password","hello_hostname":"","max_conns":10,"idle_timeout":"15s","wait_timeout":"5s","max_msg_retries":2,"msg_retry_delay":"10ms","tls_type":"STARTTLS","tls_skip_verify":false,"email_headers":[], "from_addresses":[]},
          {"enabled":false, "host":"smtp.gmail.com","port":465,"auth_protocol":"login","username":"username@gmail.com","password":"password","hello_hostname":"","max_conns":10,"idle_timeout":"15s","wait_timeout":"5s","max_msg_retries":2,"msg_retry_delay":"10ms","tls_type":"TLS","tls_skip_verify":false,"email_headers":[], "from_addresses":[]}]'),
    ('messengers', '[]'),
    ('bounce.enabled', 'false'),
    ('bounce.webhooks_enabled', 'false'),
    ('bounce.actions', '{"soft": {"count": 2, "action": "none"}, "hard": {"count": 1, "action": "blocklist"}, "complaint" : {"count": 1, "action": "blocklist"}}'),
    ('bounce.ses_enabled', 'false'),
    ('bounce.azure', '{"enabled": false, "shared_secret": "", "shared_secret_header": ""}'),
    ('bounce.sendgrid_enabled', 'false'),
    ('bounce.sendgrid_key', '""'),
    ('bounce.postmark', '{"enabled": false, "username": "", "password": ""}'),
    ('bounce.forwardemail', '{"enabled": false, "key": ""}'),
    ('bounce.lettermint', '{"enabled": false, "key": ""}'),
    ('bounce.mailboxes',
        '[{"enabled":false, "type": "pop", "host":"pop.yoursite.com","port":995,"auth_protocol":"userpass","username":"username","password":"password","return_path": "bounce@listmonk.yoursite.com","scan_interval":"15m","tls_enabled":true,"tls_skip_verify":false}]'),
    ('appearance.admin.custom_css', '""'),
    ('appearance.admin.custom_js', '""'),
    ('appearance.public.custom_css', '""'),
    ('appearance.public.custom_js', '""'),
    ('maintenance.db', '{"vacuum": false, "vacuum_cron_interval": "0 2 * * *"}');

-- bounces
DROP TABLE IF EXISTS bounces CASCADE;
CREATE TABLE bounces (
    id               SERIAL PRIMARY KEY,
    subscriber_id    INTEGER NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    campaign_id      INTEGER NULL REFERENCES campaigns(id) ON DELETE SET NULL ON UPDATE CASCADE,
    type             bounce_type NOT NULL DEFAULT 'hard',
    source           TEXT NOT NULL DEFAULT '',
    meta             JSONB NOT NULL DEFAULT '{}',
    created_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
DROP INDEX IF EXISTS idx_bounces_sub_id; CREATE INDEX idx_bounces_sub_id ON bounces(subscriber_id);
DROP INDEX IF EXISTS idx_bounces_camp_id; CREATE INDEX idx_bounces_camp_id ON bounces(campaign_id);
DROP INDEX IF EXISTS idx_bounces_source; CREATE INDEX idx_bounces_source ON bounces(source);
DROP INDEX IF EXISTS idx_bounces_date; CREATE INDEX idx_bounces_date ON bounces(created_at);

-- roles
DROP TABLE IF EXISTS roles CASCADE;
CREATE TABLE roles (
    id               SERIAL PRIMARY KEY,
    type             role_type NOT NULL DEFAULT 'user',
    parent_id        INTEGER NULL REFERENCES roles(id) ON DELETE CASCADE ON UPDATE CASCADE,
    list_id          INTEGER NULL REFERENCES lists(id) ON DELETE CASCADE ON UPDATE CASCADE,
    permissions      TEXT[] NOT NULL DEFAULT '{}',
    name             TEXT NULL,
    created_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE UNIQUE INDEX idx_roles ON roles (parent_id, list_id);
CREATE UNIQUE INDEX idx_roles_name ON roles (type, name) WHERE name IS NOT NULL;

-- users
DROP TABLE IF EXISTS users CASCADE;
CREATE TABLE users (
    id               SERIAL PRIMARY KEY,
    username         TEXT NOT NULL UNIQUE,
    password_login   BOOLEAN NOT NULL DEFAULT false,
    password         TEXT NULL,
    email            TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    avatar           TEXT NULL,
    type             user_type NOT NULL DEFAULT 'user',
    user_role_id     INTEGER NOT NULL REFERENCES roles(id) ON DELETE RESTRICT,
    list_role_id     INTEGER NULL REFERENCES roles(id) ON DELETE CASCADE,
    status           user_status NOT NULL DEFAULT 'disabled',
    twofa_type       twofa_type NOT NULL DEFAULT 'none',
    twofa_key        TEXT NULL,
    loggedin_at      TIMESTAMP WITH TIME ZONE NULL,
    created_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at       TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- user sessions
DROP TABLE IF EXISTS sessions CASCADE;
CREATE TABLE sessions (
    id TEXT NOT NULL PRIMARY KEY,
    data JSONB DEFAULT '{}'::jsonb NOT NULL,
    created_at TIMESTAMP WITHOUT TIME ZONE DEFAULT now() NOT NULL
);
DROP INDEX IF EXISTS idx_sessions; CREATE INDEX idx_sessions ON sessions (id, created_at);

-- materialized views

-- dashboard stats
DROP MATERIALIZED VIEW IF EXISTS mat_dashboard_counts;
CREATE MATERIALIZED VIEW mat_dashboard_counts AS
    WITH subs AS (
        SELECT COUNT(*) AS num, status FROM subscribers GROUP BY status
    )
    SELECT NOW() AS updated_at,
        JSON_BUILD_OBJECT(
            'subscribers', JSON_BUILD_OBJECT(
                'total', (SELECT SUM(num) FROM subs),
                'blocklisted', (SELECT num FROM subs WHERE status='blocklisted'),
                'orphans', (
                    SELECT COUNT(id) FROM subscribers
                    LEFT JOIN subscriber_lists ON (subscribers.id = subscriber_lists.subscriber_id)
                    WHERE subscriber_lists.subscriber_id IS NULL
                )
            ),
            'lists', JSON_BUILD_OBJECT(
                'total', (SELECT COUNT(*) FROM lists),
                'private', (SELECT COUNT(*) FROM lists WHERE type='private'),
                'public', (SELECT COUNT(*) FROM lists WHERE type='public'),
                'optin_single', (SELECT COUNT(*) FROM lists WHERE optin='single'),
                'optin_double', (SELECT COUNT(*) FROM lists WHERE optin='double')
            ),
            'campaigns', JSON_BUILD_OBJECT(
                'total', (SELECT COUNT(*) FROM campaigns),
                'by_status', (
                    SELECT JSON_OBJECT_AGG (status, num) FROM
                    (SELECT status, COUNT(*) AS num FROM campaigns GROUP BY status) r
                )
            ),
            'messages', (SELECT SUM(sent) AS messages FROM campaigns)
        ) AS data;
DROP INDEX IF EXISTS mat_dashboard_stats_idx; CREATE UNIQUE INDEX mat_dashboard_stats_idx ON mat_dashboard_counts (updated_at);


DROP MATERIALIZED VIEW IF EXISTS mat_dashboard_charts;
CREATE MATERIALIZED VIEW mat_dashboard_charts AS
    WITH clicks AS (
        SELECT JSON_AGG(ROW_TO_JSON(row))
        FROM (
            WITH viewDates AS (
              SELECT created_at::DATE AS to_date,
                     created_at::DATE - INTERVAL '30 DAY' AS from_date
                     FROM link_clicks ORDER BY id DESC LIMIT 1
            )
            SELECT COUNT(*) AS count, created_at::DATE as date FROM link_clicks
              WHERE created_at >= (SELECT from_date FROM viewDates)
                AND created_at < (SELECT to_date FROM viewDates) + INTERVAL '1 day'
              GROUP by date ORDER BY date
        ) row
    ),
    views AS (
        SELECT JSON_AGG(ROW_TO_JSON(row))
        FROM (
            WITH viewDates AS (
              SELECT created_at::DATE AS to_date,
                     created_at::DATE - INTERVAL '30 DAY' AS from_date
                     FROM campaign_views ORDER BY id DESC LIMIT 1
            )
            SELECT COUNT(*) AS count, created_at::DATE as date FROM campaign_views
              WHERE created_at >= (SELECT from_date FROM viewDates)
                AND created_at < (SELECT to_date FROM viewDates) + INTERVAL '1 day'
              GROUP by date ORDER BY date
        ) row
    )
    SELECT NOW() AS updated_at, JSON_BUILD_OBJECT('link_clicks', COALESCE((SELECT * FROM clicks), '[]'),
                                  'campaign_views', COALESCE((SELECT * FROM views), '[]')
                                ) AS data;
DROP INDEX IF EXISTS mat_dashboard_charts_idx; CREATE UNIQUE INDEX mat_dashboard_charts_idx ON mat_dashboard_charts (updated_at);

-- subscriber counts stats for lists
DROP MATERIALIZED VIEW IF EXISTS mat_list_subscriber_stats;
CREATE MATERIALIZED VIEW mat_list_subscriber_stats AS
    SELECT NOW() AS updated_at, lists.id AS list_id, subscriber_lists.status, COUNT(subscriber_lists.status) AS subscriber_count FROM lists
    LEFT JOIN subscriber_lists ON (subscriber_lists.list_id = lists.id)
    GROUP BY lists.id, subscriber_lists.status
    UNION ALL
    SELECT NOW() AS updated_at, 0 AS list_id, NULL AS status, COUNT(id) AS subscriber_count FROM subscribers;
DROP INDEX IF EXISTS mat_list_subscriber_stats_idx; CREATE UNIQUE INDEX mat_list_subscriber_stats_idx ON mat_list_subscriber_stats (list_id, status);

-- AXM dynamic list conditions. Keep this block identical to V6_2_1_axm_4.
-- Reads a JSON number, or a JSON string that holds one, as NUMERIC. A string of up to 64
-- characters may have blanks around it, a sign, a fraction, and either a two-digit exponent
-- or thousands commas in groups of three. Any other value is NULL, never an error: each cast
-- runs only after its pattern matched, and the patterns admit nothing NUMERIC rejects.
CREATE OR REPLACE FUNCTION axm_to_number(p JSONB)
RETURNS NUMERIC LANGUAGE SQL IMMUTABLE PARALLEL SAFE AS $$
    SELECT CASE jsonb_typeof(p)
        WHEN 'number' THEN p::NUMERIC
        WHEN 'string' THEN CASE
            WHEN length(p #>> '{}') > 64 THEN NULL
            WHEN btrim(p #>> '{}', E' \t\n\r') ~ '^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]{1,2})?$'
                THEN btrim(p #>> '{}', E' \t\n\r')::NUMERIC
            WHEN btrim(p #>> '{}', E' \t\n\r') ~ '^[+-]?[0-9]{1,3}(,[0-9]{3})+(\.[0-9]*)?$'
                THEN replace(btrim(p #>> '{}', E' \t\n\r'), ',', '')::NUMERIC
        END
    END;
$$;

CREATE OR REPLACE FUNCTION axm_filter_match(p_attribs JSONB, p_filter JSONB)
RETURNS BOOLEAN LANGUAGE plpgsql IMMUTABLE PARALLEL SAFE AS $$
DECLARE
    c JSONB;
    v JSONB;
    w JSONB;
    n NUMERIC;
    a NUMERIC;
    op TEXT;
    hit BOOLEAN;
    result BOOLEAN;
BEGIN
    IF p_filter->>'version' IS DISTINCT FROM '1'
       OR p_filter->>'match' IS NULL OR p_filter->>'match' NOT IN ('all', 'any')
       OR jsonb_typeof(p_filter->'conditions') IS DISTINCT FROM 'array' THEN
        RETURN FALSE;
    END IF;
    IF jsonb_array_length(p_filter->'conditions') NOT BETWEEN 1 AND 20 THEN RETURN FALSE; END IF;
    result := p_filter->>'match' = 'all';
    FOR i IN 0 .. jsonb_array_length(p_filter->'conditions') - 1 LOOP
        c := p_filter->'conditions'->i;
        IF jsonb_typeof(c) IS DISTINCT FROM 'object'
            OR jsonb_typeof(c->'key') IS DISTINCT FROM 'string'
            OR length(c->>'key') NOT BETWEEN 1 AND 64 THEN
            RETURN FALSE;
        END IF;
        v := p_attribs->(c->>'key');
        op := c->>'op';
        IF op IN ('gte', 'gt', 'lte', 'lt', 'between', 'not_number') THEN
            -- Plain variables keep the inlined axm_to_number() from repeating JSON lookups.
            w := c->'value';
            n := axm_to_number(v);
            a := axm_to_number(w);
            hit := CASE op
                WHEN 'gte' THEN n >= a
                WHEN 'gt' THEN n > a
                WHEN 'lte' THEN n <= a
                WHEN 'lt' THEN n < a
                WHEN 'between' THEN n >= a AND n < axm_to_number(c->'value2')
                -- Preview diagnostic, not accepted in saved filters: a value that is not a number.
                ELSE n IS NULL AND NOT (v IS NULL OR v = 'null'::JSONB OR v = '[]'::JSONB
                    OR (jsonb_typeof(v) = 'string' AND btrim(v #>> '{}', E' \t\n\r') = ''))
            END;
        ELSE
            hit := CASE op
                WHEN 'eq' THEN jsonb_typeof(v) IN ('string', 'number', 'boolean') AND v #>> '{}' = c->>'value'
                -- ne/in/not_in (axm.30): a missing or non-scalar value counts as "not equal" / "not in".
                WHEN 'ne' THEN NOT COALESCE(jsonb_typeof(v) IN ('string', 'number', 'boolean') AND v #>> '{}' = c->>'value', FALSE)
                WHEN 'in' THEN jsonb_typeof(c->'values') = 'array' AND jsonb_typeof(v) IN ('string', 'number', 'boolean')
                    AND (c->'values') ? (v #>> '{}')
                WHEN 'not_in' THEN jsonb_typeof(c->'values') = 'array' AND NOT COALESCE(
                    jsonb_typeof(v) IN ('string', 'number', 'boolean') AND (c->'values') ? (v #>> '{}'), FALSE)
                WHEN 'contains' THEN jsonb_typeof(v) IN ('string', 'number', 'boolean')
                    AND strpos(lower(v #>> '{}'), lower(c->>'value')) > 0
                WHEN 'empty' THEN v IS NULL OR v = 'null'::JSONB OR v = '[]'::JSONB
                    OR (jsonb_typeof(v) = 'string' AND btrim(v #>> '{}', E' \t\n\r') = '')
                WHEN 'has' THEN jsonb_typeof(v) = 'array' AND v @> jsonb_build_array(c->>'value')
                ELSE FALSE
            END;
        END IF;
        IF p_filter->>'match' = 'all' THEN result := result AND COALESCE(hit, FALSE);
        ELSE result := result OR COALESCE(hit, FALSE); END IF;
    END LOOP;
    RETURN result;
END;
$$;

-- AXM dynamic list members and guard. Keep this block identical to V6_2_1_axm_3.
CREATE OR REPLACE FUNCTION axm_filter_members(p_filter JSONB, p_list_id INT,
    p_after INT DEFAULT 0, p_upto INT DEFAULT 2147483647, p_limit INT DEFAULT NULL)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE AS $$
    SELECT s.id FROM subscribers s
    WHERE s.status != 'blocklisted' AND s.id > p_after AND s.id <= p_upto
        AND axm_filter_match(s.attribs, p_filter)
        AND EXISTS (
            SELECT 1 FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id
            WHERE sl.subscriber_id = s.id AND l.axm_filter IS NULL
                AND (p_filter->'base'->>'type' = 'all' OR
                    (p_filter->'base'->>'type' = 'lists' AND
                        COALESCE(p_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
                    ELSE sl.status != 'unsubscribed' END
        )
        AND (p_list_id IS NULL OR NOT EXISTS (
            SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = s.id
                AND ex.list_id = p_list_id AND ex.status = 'unsubscribed'
        ))
    ORDER BY s.id LIMIT p_limit;
$$;

CREATE OR REPLACE FUNCTION axm_dynamic_list_members(p_list_id INT,
    p_after INT DEFAULT 0, p_upto INT DEFAULT 2147483647, p_limit INT DEFAULT NULL)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE AS $$
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_filter_members(l.axm_filter, l.id, p_after, p_upto, p_limit) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL;
$$;

CREATE OR REPLACE FUNCTION axm_guard_dynamic_subscription()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status != 'unsubscribed' AND EXISTS (
        SELECT 1 FROM lists WHERE id = NEW.list_id AND axm_filter IS NOT NULL
    ) THEN RETURN NULL; END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS axm_guard_dynamic_subscription ON subscriber_lists;
CREATE TRIGGER axm_guard_dynamic_subscription BEFORE INSERT OR UPDATE ON subscriber_lists
    FOR EACH ROW EXECUTE FUNCTION axm_guard_dynamic_subscription();

-- AXM dynamic list planning hints. Keep this block identical to V6_2_1_axm_4.
ALTER FUNCTION axm_filter_members(JSONB, INT, INT, INT, INT) PARALLEL SAFE;
ALTER FUNCTION axm_dynamic_list_members(INT, INT, INT, INT) PARALLEL SAFE;


-- Verified external reply addresses (AXM).

CREATE TABLE IF NOT EXISTS sender_addresses (
    id SERIAL PRIMARY KEY,
    email TEXT NOT NULL UNIQUE CHECK (email = LOWER(email)),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'verified')),
    token_hash TEXT NULL,
    token_expires_at TIMESTAMPTZ NULL,
    requested_by INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
    verified_at TIMESTAMPTZ NULL,
    last_sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_sender_token ON sender_addresses(token_hash) WHERE token_hash IS NOT NULL;

-- A fresh install starts without send records. Dropping subscribers and campaigns above
-- would otherwise leave this table behind with its rows and without its foreign keys.
DROP TABLE IF EXISTS axm_campaign_sends CASCADE;
DROP TABLE IF EXISTS axm_campaign_expired_sends;
-- The same for the list draw tables: they reference lists, users and campaigns.
DROP TABLE IF EXISTS axm_list_draw_campaigns CASCADE;
DROP TABLE IF EXISTS axm_list_draws CASCADE;
DROP TABLE IF EXISTS axm_suppressed_emails CASCADE;
DROP TABLE IF EXISTS axm_audit_log CASCADE;
DROP TABLE IF EXISTS axm_deleted_list_picks CASCADE;
DROP TABLE IF EXISTS axm_dynamic_picks CASCADE;
DROP TABLE IF EXISTS axm_deleted_list_subs CASCADE;
DROP TABLE IF EXISTS axm_deleted_lists CASCADE;
DROP TABLE IF EXISTS axm_column_presets CASCADE;
DROP TABLE IF EXISTS axm_campaign_recent_rules CASCADE;
DROP TABLE IF EXISTS axm_campaign_recent_holds CASCADE;
DROP TABLE IF EXISTS axm_campaign_recent_hold_lanes CASCADE;
DROP TABLE IF EXISTS axm_test_addresses CASCADE;
DROP TABLE IF EXISTS axm_bounced_emails CASCADE;
DROP TABLE IF EXISTS axm_email_changes CASCADE;
DROP TABLE IF EXISTS axm_campaign_followup_holds CASCADE;
DROP TABLE IF EXISTS axm_campaign_followup_claims CASCADE;
DROP TABLE IF EXISTS axm_campaign_followup_members CASCADE;
DROP TABLE IF EXISTS axm_tracking_off CASCADE;
DROP TABLE IF EXISTS axm_campaign_followup_reactions CASCADE;
DROP TABLE IF EXISTS axm_campaign_followups CASCADE;
DROP TABLE IF EXISTS axm_campaign_ses_tenants CASCADE;

-- AXM campaign send records. Keep this block identical to V6_2_1_axm_6.
-- One row per campaign message that a messenger accepted: who got which campaign and when,
-- and what came back for it. A row is written only after a successful send, so a missing
-- row means the message did not go out (or its record was lost), never the reverse.
-- open_kind / click_kind hold the client class (models.AgentKind*) of the first request;
-- open_kinds / click_kinds are bitmasks (1 << kind) of every class seen. The raw
-- user-agent and the IP address are never stored. Reaction columns stay NULL until the
-- first open or click.
CREATE TABLE IF NOT EXISTS axm_campaign_sends (
    campaign_id      INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    subscriber_id    INTEGER NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    sent_at          TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),

    opened_at        TIMESTAMP WITH TIME ZONE NULL,
    last_opened_at   TIMESTAMP WITH TIME ZONE NULL,
    open_count       INTEGER NULL,
    open_kind        SMALLINT NULL,
    open_kinds       SMALLINT NULL,

    clicked_at       TIMESTAMP WITH TIME ZONE NULL,
    last_clicked_at  TIMESTAMP WITH TIME ZONE NULL,
    click_count      INTEGER NULL,
    click_kind       SMALLINT NULL,
    click_kinds      SMALLINT NULL,

    PRIMARY KEY (campaign_id, subscriber_id)
);
-- Per-subscriber history, and the lookup that deleting a subscriber cascades through.
CREATE INDEX IF NOT EXISTS idx_axm_sends_sub ON axm_campaign_sends(subscriber_id, sent_at DESC);
-- Time ranges (recent sends, retention). Rows are inserted in sent_at order, so a BRIN
-- index is a few pages. It stays selective for recent ranges. For old ranges it loses
-- selectivity as pages are reused, at worst down to a full scan for the daily retention job.
CREATE INDEX IF NOT EXISTS idx_axm_sends_sent_at ON axm_campaign_sends USING BRIN (sent_at);
-- End of AXM campaign send records.

-- AXM list draws and exclude lists. Keep this block identical to V6_2_1_axm_7.
-- Dynamic list rules of version 2 may name exclude lists ("exclude": {"lists": [...]}):
-- a subscriber with a subscription row (any status) on one of them is left out. A version 2
-- rule may have no conditions. Version 1 rules give exactly the members they gave before.
CREATE OR REPLACE FUNCTION axm_filter_members(p_filter JSONB, p_list_id INT,
    p_after INT DEFAULT 0, p_upto INT DEFAULT 2147483647, p_limit INT DEFAULT NULL)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE PARALLEL SAFE AS $$
    SELECT s.id FROM subscribers s
    WHERE s.status != 'blocklisted' AND s.id > p_after AND s.id <= p_upto
        AND CASE
            WHEN p_filter->>'version' IS DISTINCT FROM '2' THEN axm_filter_match(s.attribs, p_filter)
            WHEN p_filter->'conditions' = '[]'::JSONB THEN TRUE
            ELSE axm_filter_match(s.attribs, jsonb_set(p_filter, '{version}', '1'::JSONB))
        END
        AND EXISTS (
            SELECT 1 FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id
            WHERE sl.subscriber_id = s.id AND l.axm_filter IS NULL
                AND (p_filter->'base'->>'type' = 'all' OR
                    (p_filter->'base'->>'type' = 'lists' AND
                        COALESCE(p_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
                    ELSE sl.status != 'unsubscribed' END
        )
        AND (p_filter->>'version' IS DISTINCT FROM '2' OR NOT EXISTS (
            SELECT 1 FROM subscriber_lists xl WHERE xl.subscriber_id = s.id
                AND COALESCE(p_filter->'exclude'->'lists', '[]'::JSONB) @> to_jsonb(xl.list_id)
        ))
        AND (p_list_id IS NULL OR NOT EXISTS (
            SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = s.id
                AND ex.list_id = p_list_id AND ex.status = 'unsubscribed'
        ))
    ORDER BY s.id LIMIT p_limit;
$$;

-- One row per list made by drawing from another list. The source and the people drawn
-- stay on record after either list is deleted (the list columns turn NULL).
CREATE TABLE IF NOT EXISTS axm_list_draws (
    id               SERIAL PRIMARY KEY,
    list_id          INTEGER NULL UNIQUE REFERENCES lists(id) ON DELETE SET NULL ON UPDATE CASCADE,
    source_list_id   INTEGER NULL REFERENCES lists(id) ON DELETE SET NULL ON UPDATE CASCADE,
    source_name      TEXT NOT NULL,
    list_name        TEXT NOT NULL,
    drawn_at         TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    drawn_by         INTEGER NULL REFERENCES users(id) ON DELETE SET NULL ON UPDATE CASCADE,
    settings         JSONB NOT NULL DEFAULT '{}',
    result           JSONB NOT NULL DEFAULT '{}',
    deleted_at       TIMESTAMP WITH TIME ZONE NULL
);
CREATE INDEX IF NOT EXISTS idx_axm_draws_source ON axm_list_draws(source_list_id);

-- Campaigns that were sent to a drawn list that has since been deleted, kept per source so
-- the people who got them stay excluded from the same source's next draw.
CREATE TABLE IF NOT EXISTS axm_list_draw_campaigns (
    source_list_id   INTEGER NOT NULL REFERENCES lists(id) ON DELETE CASCADE ON UPDATE CASCADE DEFERRABLE INITIALLY DEFERRED,
    campaign_id      INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    PRIMARY KEY (source_list_id, campaign_id)
);

-- The people a list targets now. A regular list follows the rule campaigns use to read
-- it (not blocklisted, confirmed on a double opt-in list, not unsubscribed otherwise).
CREATE OR REPLACE FUNCTION axm_list_target(p_list_id INT)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE AS $$
    SELECT m.subscriber_id FROM axm_dynamic_list_members(p_list_id) m
    UNION ALL
    SELECT s.id FROM lists l
    JOIN subscriber_lists sl ON sl.list_id = l.id
    JOIN subscribers s ON s.id = sl.subscriber_id
    WHERE l.id = p_list_id AND l.axm_filter IS NULL AND s.status != 'blocklisted'
        AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
            ELSE sl.status != 'unsubscribed' END;
$$;

-- Everyone a draw from p_source looks at, with why they are left out: 0 = a candidate,
-- 1 = already drawn into a list from the same source, 2 = already received a campaign.
-- p_scope 'same_source' counts the campaigns sent to the source or to lists drawn from it
-- (also lists deleted since), 'all' counts every campaign. p_days > 0 limits the look back.
CREATE OR REPLACE FUNCTION axm_draw_candidates(p_source INT, p_scope TEXT, p_days INT)
RETURNS TABLE(subscriber_id INT, reason SMALLINT) LANGUAGE SQL STABLE AS $$
    WITH camps AS MATERIALIZED (
        SELECT cl.campaign_id FROM campaign_lists cl
        WHERE cl.list_id = p_source
            OR cl.list_id IN (SELECT d.list_id FROM axm_list_draws d WHERE d.source_list_id = p_source)
        UNION
        SELECT dc.campaign_id FROM axm_list_draw_campaigns dc WHERE dc.source_list_id = p_source
    )
    SELECT t.subscriber_id,
        (CASE
            WHEN EXISTS (
                SELECT 1 FROM axm_list_draws d JOIN subscriber_lists dl ON dl.list_id = d.list_id
                WHERE d.source_list_id = p_source AND dl.subscriber_id = t.subscriber_id
            ) THEN 1
            WHEN EXISTS (
                SELECT 1 FROM axm_campaign_sends cs WHERE cs.subscriber_id = t.subscriber_id
                    AND (COALESCE(p_days, 0) <= 0 OR cs.sent_at > NOW() - make_interval(days => p_days))
                    AND (p_scope = 'all' OR cs.campaign_id IN (SELECT campaign_id FROM camps))
            ) THEN 2
            ELSE 0
        END)::SMALLINT
    FROM axm_list_target(p_source) t;
$$;

-- A subscriber who unsubscribes from a source list also leaves the lists drawn from it, and
-- one who unsubscribes from a drawn list also leaves its source (a dynamic source gets the
-- same exclusion row and base list unsubscribes as an unsubscribe through its campaign).
-- Rows that are already unsubscribed are not touched again, so the two directions stop.
CREATE OR REPLACE FUNCTION axm_propagate_draw_unsub()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    d RECORD;
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.status = 'unsubscribed' THEN RETURN NULL; END IF;
    IF NOT EXISTS (SELECT 1 FROM axm_list_draws) THEN RETURN NULL; END IF;
    UPDATE subscriber_lists dl SET status = 'unsubscribed', updated_at = NOW()
    FROM axm_list_draws dr JOIN lists sl ON sl.id = dr.source_list_id
    WHERE dr.list_id = dl.list_id AND dl.subscriber_id = NEW.subscriber_id
        AND dl.status != 'unsubscribed' AND dr.list_id != NEW.list_id
        AND (
            (sl.axm_filter IS NULL AND sl.id = NEW.list_id)
            OR (sl.axm_filter IS NOT NULL AND NOT (
                EXISTS (SELECT 1 FROM subscribers s WHERE s.id = NEW.subscriber_id AND s.status != 'blocklisted')
                AND EXISTS (
                    SELECT 1 FROM subscriber_lists bl JOIN lists l ON l.id = bl.list_id
                    WHERE bl.subscriber_id = NEW.subscriber_id AND l.axm_filter IS NULL
                        AND NOT EXISTS (SELECT 1 FROM axm_list_draws xd WHERE xd.list_id = l.id)
                        AND (sl.axm_filter->'base'->>'type' = 'all' OR
                            (sl.axm_filter->'base'->>'type' = 'lists' AND
                                COALESCE(sl.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                        AND CASE WHEN l.optin = 'double' THEN bl.status = 'confirmed'
                            ELSE bl.status != 'unsubscribed' END
                )
                AND NOT EXISTS (
                    SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = NEW.subscriber_id
                        AND ex.list_id = sl.id AND ex.status = 'unsubscribed'
                )
            ))
        );
    FOR d IN SELECT dr.source_list_id, sl.axm_filter FROM axm_list_draws dr
        JOIN lists sl ON sl.id = dr.source_list_id WHERE dr.list_id = NEW.list_id
    LOOP
        IF d.axm_filter IS NULL THEN
            UPDATE subscriber_lists SET status = 'unsubscribed', updated_at = NOW()
            WHERE list_id = d.source_list_id AND subscriber_id = NEW.subscriber_id AND status != 'unsubscribed';
        ELSE
            INSERT INTO subscriber_lists (subscriber_id, list_id, status)
            VALUES (NEW.subscriber_id, d.source_list_id, 'unsubscribed')
            ON CONFLICT (subscriber_id, list_id) DO UPDATE SET status = 'unsubscribed', updated_at = NOW()
            WHERE subscriber_lists.status != 'unsubscribed';
            UPDATE subscriber_lists SET status = 'unsubscribed', updated_at = NOW()
            WHERE subscriber_id = NEW.subscriber_id AND status != 'unsubscribed' AND list_id IN (
                SELECT l.id FROM lists l WHERE l.axm_filter IS NULL
                    AND (d.axm_filter->'base'->>'type' = 'all' OR
                        (d.axm_filter->'base'->>'type' = 'lists' AND
                            COALESCE(d.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
            );
        END IF;
    END LOOP;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_propagate_draw_unsub ON subscriber_lists;
CREATE TRIGGER axm_propagate_draw_unsub AFTER INSERT OR UPDATE OF status ON subscriber_lists
    FOR EACH ROW WHEN (NEW.status = 'unsubscribed') EXECUTE FUNCTION axm_propagate_draw_unsub();

-- Deleting a drawn list keeps the campaigns that were sent to it, per source, and marks the
-- draw as deleted. People who got those campaigns stay excluded from the source's draws.
CREATE OR REPLACE FUNCTION axm_keep_draw_campaigns()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO axm_list_draw_campaigns (source_list_id, campaign_id)
    SELECT dr.source_list_id, cl.campaign_id FROM axm_list_draws dr
    JOIN campaign_lists cl ON cl.list_id = dr.list_id
    WHERE dr.list_id = OLD.id AND dr.source_list_id IS NOT NULL
    ON CONFLICT DO NOTHING;
    UPDATE axm_list_draws SET deleted_at = NOW(), result = result || jsonb_build_object(
        'campaigns', (SELECT COUNT(*) FROM campaign_lists cl WHERE cl.list_id = OLD.id),
        'campaigns_finished', (SELECT COUNT(*) FROM campaign_lists cl JOIN campaigns c ON c.id = cl.campaign_id
            WHERE cl.list_id = OLD.id AND c.status = 'finished'))
    WHERE list_id = OLD.id;
    RETURN OLD;
END;
$$;
DROP TRIGGER IF EXISTS axm_keep_draw_campaigns ON lists;
CREATE TRIGGER axm_keep_draw_campaigns BEFORE DELETE ON lists
    FOR EACH ROW EXECUTE FUNCTION axm_keep_draw_campaigns();

-- A list that a dynamic list names as an exclude list cannot be deleted: its people would
-- silently become members (and recipients) again. Remove it from the rule first.
CREATE OR REPLACE FUNCTION axm_guard_exclude_list_delete()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    dyn TEXT;
BEGIN
    SELECT l.name INTO dyn FROM lists l
    WHERE l.axm_filter IS NOT NULL AND l.id != OLD.id
        AND COALESCE(l.axm_filter->'exclude'->'lists', '[]'::JSONB) @> to_jsonb(OLD.id)
    LIMIT 1;
    IF dyn IS NOT NULL THEN
        RAISE EXCEPTION 'list % is an exclude list of the dynamic list "%"', OLD.id, dyn USING ERRCODE = 'AX001';
    END IF;
    RETURN OLD;
END;
$$;
DROP TRIGGER IF EXISTS axm_guard_exclude_list_delete ON lists;
CREATE TRIGGER axm_guard_exclude_list_delete BEFORE DELETE ON lists
    FOR EACH ROW EXECUTE FUNCTION axm_guard_exclude_list_delete();
-- End of AXM list draws and exclude lists.

-- AXM team roles. Keep this block identical to V6_2_1_axm_8.
-- Team roles: a list role whose axm_team_tag is set holds exactly the lists that carry
-- that tag, as ordinary child rows (parent_id, list_id) with list:get and list:manage.
-- Nothing else about roles changes, so the permission checks read them as before.
ALTER TABLE roles ADD COLUMN IF NOT EXISTS axm_team_tag VARCHAR(100) NULL;
-- The user role that members of the team get when an admin adds them (a convenience default).
ALTER TABLE roles ADD COLUMN IF NOT EXISTS axm_team_user_role_id INTEGER NULL REFERENCES roles(id) ON DELETE SET NULL ON UPDATE CASCADE;
CREATE UNIQUE INDEX IF NOT EXISTS idx_roles_axm_team_tag ON roles(axm_team_tag) WHERE axm_team_tag IS NOT NULL;

-- Makes the child rows of the team roles match the lists' tags. p_role_id / p_list_id
-- limit the work to one role or one list (NULL = all). Safe to run again.
CREATE OR REPLACE FUNCTION axm_sync_team_lists(p_role_id INT, p_list_id INT)
RETURNS VOID LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM roles c USING roles r
    WHERE c.parent_id = r.id AND r.parent_id IS NULL AND r.type = 'list' AND r.axm_team_tag IS NOT NULL
        AND (p_role_id IS NULL OR r.id = p_role_id)
        AND (p_list_id IS NULL OR c.list_id = p_list_id)
        AND NOT EXISTS (SELECT 1 FROM lists l WHERE l.id = c.list_id AND r.axm_team_tag = ANY(l.tags));

    INSERT INTO roles (parent_id, list_id, type, permissions)
    SELECT r.id, l.id, 'list', ARRAY['list:get', 'list:manage']
    FROM roles r JOIN lists l ON r.axm_team_tag = ANY(l.tags)
    WHERE r.parent_id IS NULL AND r.type = 'list' AND r.axm_team_tag IS NOT NULL
        AND (p_role_id IS NULL OR r.id = p_role_id)
        AND (p_list_id IS NULL OR l.id = p_list_id)
    ON CONFLICT (parent_id, list_id) DO UPDATE SET permissions = EXCLUDED.permissions;
END;
$$;

CREATE OR REPLACE FUNCTION axm_team_lists_trigger()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM roles WHERE axm_team_tag IS NOT NULL) THEN
        PERFORM axm_sync_team_lists(NULL, NEW.id);
    END IF;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_team_lists_sync ON lists;
CREATE TRIGGER axm_team_lists_sync AFTER INSERT OR UPDATE OF tags ON lists
    FOR EACH ROW EXECUTE FUNCTION axm_team_lists_trigger();

CREATE OR REPLACE FUNCTION axm_team_role_trigger()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM axm_sync_team_lists(NEW.id, NULL);
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_team_role_sync ON roles;
CREATE TRIGGER axm_team_role_sync AFTER INSERT OR UPDATE OF axm_team_tag ON roles
    FOR EACH ROW WHEN (NEW.parent_id IS NULL AND NEW.type = 'list' AND NEW.axm_team_tag IS NOT NULL)
    EXECUTE FUNCTION axm_team_role_trigger();
-- End of AXM team roles.

-- AXM suppressed addresses. Keep this block identical to V6_2_1_axm_9.
-- Addresses that were blocklisted stay blocklisted when the subscriber row is deleted and the
-- address is added or imported again. Only a hash of the lowercased address is kept. The
-- table follows subscribers.status: it gets a row when a subscriber is blocklisted and loses
-- it when the subscriber is unblocked. Deleting a blocklisted subscriber leaves the row.
CREATE TABLE IF NOT EXISTS axm_suppressed_emails (
    email_hash       BYTEA PRIMARY KEY,
    reason           TEXT NOT NULL DEFAULT 'blocklist',
    created_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE OR REPLACE FUNCTION axm_email_hash(p_email TEXT)
RETURNS BYTEA LANGUAGE SQL IMMUTABLE PARALLEL SAFE AS $$
    SELECT sha256(convert_to(lower(btrim(p_email)), 'UTF8'));
$$;

INSERT INTO axm_suppressed_emails (email_hash, reason)
    SELECT axm_email_hash(email), 'blocklist' FROM subscribers WHERE status = 'blocklisted'
    ON CONFLICT (email_hash) DO NOTHING;

-- A new subscriber with a suppressed address starts blocklisted.
CREATE OR REPLACE FUNCTION axm_suppress_new_subscriber()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM axm_suppressed_emails WHERE email_hash = axm_email_hash(NEW.email)) THEN
        NEW.status = 'blocklisted';
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS axm_suppress_new_subscriber ON subscribers;
CREATE TRIGGER axm_suppress_new_subscriber BEFORE INSERT ON subscribers
    FOR EACH ROW EXECUTE FUNCTION axm_suppress_new_subscriber();

-- A subscriber whose e-mail is changed to a suppressed address becomes blocklisted, as a new
-- subscriber with that address would. Its subscriptions are unsubscribed when the statement is
-- done (a deferred trigger): the statements that edit a subscriber also write its
-- subscriptions, and a trigger must not change those rows in the middle of them.
CREATE OR REPLACE FUNCTION axm_suppress_changed_email()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status != 'blocklisted'
        AND EXISTS (SELECT 1 FROM axm_suppressed_emails WHERE email_hash = axm_email_hash(NEW.email)) THEN
        NEW.status = 'blocklisted';
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS axm_suppress_changed_email ON subscribers;
CREATE TRIGGER axm_suppress_changed_email BEFORE UPDATE OF email ON subscribers
    FOR EACH ROW WHEN (lower(btrim(NEW.email)) != lower(btrim(OLD.email))) EXECUTE FUNCTION axm_suppress_changed_email();

CREATE OR REPLACE FUNCTION axm_unsubscribe_blocked_email()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    UPDATE subscriber_lists SET status = 'unsubscribed', updated_at = NOW()
        WHERE subscriber_id = NEW.id AND status != 'unsubscribed';
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_unsubscribe_blocked_email ON subscribers;
CREATE CONSTRAINT TRIGGER axm_unsubscribe_blocked_email AFTER UPDATE OF email ON subscribers
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (NEW.status = 'blocklisted' AND OLD.status != 'blocklisted')
    EXECUTE FUNCTION axm_unsubscribe_blocked_email();

-- Keeps the table equal to the blocklisted addresses. An address is released only when its
-- subscriber is taken off the blocklist; editing the e-mail of a blocked subscriber keeps the
-- old address blocked and blocks the new one too.
CREATE OR REPLACE FUNCTION axm_track_blocklist()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.status = 'blocklisted' AND NEW.status != 'blocklisted' THEN
        DELETE FROM axm_suppressed_emails WHERE email_hash = axm_email_hash(OLD.email);
    END IF;
    IF NEW.status = 'blocklisted' THEN
        INSERT INTO axm_suppressed_emails (email_hash) VALUES (axm_email_hash(NEW.email))
            ON CONFLICT (email_hash) DO NOTHING;
    END IF;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_track_blocklist ON subscribers;
DROP TRIGGER IF EXISTS axm_track_blocklist_ins ON subscribers;
DROP TRIGGER IF EXISTS axm_track_blocklist_upd ON subscribers;
-- The WHEN clauses keep the function from running for the ordinary subscriber.
CREATE TRIGGER axm_track_blocklist_ins AFTER INSERT ON subscribers
    FOR EACH ROW WHEN (NEW.status = 'blocklisted') EXECUTE FUNCTION axm_track_blocklist();
CREATE TRIGGER axm_track_blocklist_upd AFTER UPDATE OF status, email ON subscribers
    FOR EACH ROW WHEN (OLD.status = 'blocklisted' OR NEW.status = 'blocklisted') EXECUTE FUNCTION axm_track_blocklist();

-- Deleting a blocklisted subscriber keeps its address suppressed.
CREATE OR REPLACE FUNCTION axm_keep_blocklist()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status = 'blocklisted' THEN
        INSERT INTO axm_suppressed_emails (email_hash, reason) VALUES (axm_email_hash(OLD.email), 'delete')
            ON CONFLICT (email_hash) DO NOTHING;
    END IF;
    RETURN OLD;
END;
$$;
DROP TRIGGER IF EXISTS axm_keep_blocklist ON subscribers;
CREATE TRIGGER axm_keep_blocklist BEFORE DELETE ON subscribers
    FOR EACH ROW EXECUTE FUNCTION axm_keep_blocklist();

-- A blocklisted subscriber is never subscribed to anything, whichever way the row arrives.
CREATE OR REPLACE FUNCTION axm_block_subscription()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM subscribers WHERE id = NEW.subscriber_id AND status = 'blocklisted') THEN
        NEW.status = 'unsubscribed';
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS axm_block_subscription ON subscriber_lists;
CREATE TRIGGER axm_block_subscription BEFORE INSERT OR UPDATE ON subscriber_lists
    FOR EACH ROW WHEN (NEW.status != 'unsubscribed') EXECUTE FUNCTION axm_block_subscription();
-- End of AXM suppressed addresses.

-- AXM audit log. Keep this block identical to V6_2_1_axm_10.
-- One row per action somebody (or the server) took that changes lists, subscribers, imports,
-- campaigns, roles, users or settings. Who is copied in (user_id has no foreign key) so a
-- row outlives the account. No subscriber e-mail, name or attribute value is ever stored:
-- a subscriber is an ID or a count. Rows are only added; the screen and the API read them,
-- and the daily job deletes the ones past the retention period.
CREATE TABLE IF NOT EXISTS axm_audit_log (
    id               BIGSERIAL PRIMARY KEY,
    created_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    user_id          INTEGER NULL,
    username         TEXT NOT NULL DEFAULT '',
    user_name        TEXT NOT NULL DEFAULT '',
    user_type        TEXT NOT NULL DEFAULT '',
    action           TEXT NOT NULL,
    target_type      TEXT NOT NULL DEFAULT '',
    target_id        INTEGER NULL,
    target_name      TEXT NOT NULL DEFAULT '',
    count            INTEGER NULL,
    detail           JSONB NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_axm_audit_created ON axm_audit_log (created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_axm_audit_action ON axm_audit_log (action);
CREATE INDEX IF NOT EXISTS idx_axm_audit_user ON axm_audit_log (user_id);
CREATE INDEX IF NOT EXISTS idx_axm_audit_target ON axm_audit_log (target_type, target_id);
-- End of AXM audit log.

-- AXM list trash. Keep this block identical to V6_2_1_axm_11.
-- Deleting a list keeps what it took with it for a while: the list row, who deleted it and
-- when, its subscriptions (subscriber ID, status, meta, dates) and the ids of the rows that
-- pointed at it (campaign links, list role rows, draw records). Restoring puts them back.
-- No e-mail or name is copied. A subscriber who is deleted leaves the trash with them.
CREATE TABLE IF NOT EXISTS axm_deleted_lists (
    list_id              INTEGER PRIMARY KEY,
    uuid                 UUID NOT NULL,
    name                 TEXT NOT NULL,
    list                 JSONB NOT NULL,
    sub_count            INTEGER NOT NULL DEFAULT 0,
    deleted_by           INTEGER NULL,
    deleted_by_username  TEXT NOT NULL DEFAULT '',
    deleted_by_name      TEXT NOT NULL DEFAULT '',
    deleted_at           TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    campaign_links       INTEGER[] NOT NULL DEFAULT '{}',
    roles                JSONB NOT NULL DEFAULT '[]',
    draws                INTEGER[] NOT NULL DEFAULT '{}',
    source_draws         INTEGER[] NOT NULL DEFAULT '{}',
    draw_campaigns       INTEGER[] NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_axm_deleted_lists_at ON axm_deleted_lists (deleted_at);

CREATE TABLE IF NOT EXISTS axm_deleted_list_subs (
    list_id          INTEGER NOT NULL REFERENCES axm_deleted_lists(list_id) ON DELETE CASCADE ON UPDATE CASCADE,
    subscriber_id    INTEGER NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    status           subscription_status NOT NULL,
    meta             JSONB NOT NULL DEFAULT '{}',
    created_at       TIMESTAMP WITH TIME ZONE NULL,
    updated_at       TIMESTAMP WITH TIME ZONE NULL,
    PRIMARY KEY (list_id, subscriber_id)
);
-- The lookup that deleting a subscriber cascades through.
CREATE INDEX IF NOT EXISTS idx_axm_deleted_list_subs_sub ON axm_deleted_list_subs (subscriber_id);
-- End of AXM list trash.

-- AXM column presets. Keep this block identical to V6_2_1_axm_12.
-- Presets people make for the subscribers table: a name and the attribute keys to show, in order.
CREATE TABLE IF NOT EXISTS axm_column_presets (
    id          SERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    columns     TEXT[] NOT NULL,
    created_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_axm_column_presets_name ON axm_column_presets (lower(name));
-- End of AXM column presets.

-- AXM recent-send exclusion. Keep this block identical to V6_2_1_axm_13.
CREATE TABLE IF NOT EXISTS axm_campaign_recent_rules (
    campaign_id   INTEGER PRIMARY KEY REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    days          SMALLINT NOT NULL CHECK (days IN (7, 14, 30)),
    scope         TEXT NOT NULL CHECK (scope IN ('all', 'team', 'campaigns')),
    campaign_ids  INTEGER[] NOT NULL DEFAULT '{}',
    updated_by    INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
    updated_at    TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- A subscriber can be eligible through more than one ordinary or dynamic list.
CREATE OR REPLACE FUNCTION axm_campaign_audience(p_lists INT[])
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE AS $$
    SELECT DISTINCT t.subscriber_id
    FROM unnest(p_lists) AS l(list_id)
    CROSS JOIN LATERAL axm_list_target(l.list_id) AS t;
$$;

CREATE OR REPLACE FUNCTION axm_recent_exclusion(
    p_lists INT[], p_days INT, p_scope TEXT, p_campaigns INT[], p_self INT
)
RETURNS TABLE(subscriber_id INT, excluded BOOL) LANGUAGE SQL STABLE AS $$
    WITH team_tags AS (
        SELECT DISTINCT tag
        FROM lists l CROSS JOIN LATERAL unnest(l.tags) AS t(tag)
        WHERE p_scope = 'team' AND l.id = ANY(p_lists) AND tag LIKE '팀:_%'
    ), camps AS MATERIALIZED (
        SELECT c.id
        FROM campaigns c
        WHERE c.type = 'regular' AND c.id <> COALESCE(p_self, 0)
            AND (p_scope = 'all'
                OR (p_scope = 'campaigns' AND c.id = ANY(p_campaigns))
                OR (p_scope = 'team' AND c.id IN (
                    SELECT cl.campaign_id
                    FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id
                    WHERE l.tags && ARRAY(SELECT tag FROM team_tags)
                )))
    )
    SELECT t.subscriber_id, EXISTS (
        SELECT 1 FROM axm_campaign_sends cs
        WHERE cs.subscriber_id = t.subscriber_id
            AND cs.sent_at > NOW() - make_interval(days => p_days)
            AND cs.campaign_id <> COALESCE(p_self, 0)
            AND cs.campaign_id IN (SELECT id FROM camps)
    )
    FROM axm_campaign_audience(p_lists) t;
$$;
-- End of AXM recent-send exclusion.

-- AXM test addresses (LST-41). Keep this block identical to V6_2_1_axm_14.
CREATE TABLE IF NOT EXISTS axm_test_addresses (
    user_id           INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE ON UPDATE CASCADE,
    email             TEXT NOT NULL CHECK (email = LOWER(email)),
    token_hash        TEXT NULL,
    token_expires_at  TIMESTAMP WITH TIME ZONE NULL,
    verified_at       TIMESTAMP WITH TIME ZONE NULL,
    last_sent_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_axm_test_addr_token ON axm_test_addresses(token_hash) WHERE token_hash IS NOT NULL;
-- End of AXM test addresses.

-- AXM bounced addresses (LST-56). Keep this block identical to V6_2_1_axm_16.
-- Addresses that had a hard bounce or a complaint stay known when the subscriber row is deleted
-- (the bounce rows go with it), so that a person cannot add them again. Only a hash of the
-- lowercased address is kept. A row with bounce_id is for that bounce record and goes when a
-- person deletes the record (not when the subscriber is deleted, which takes its bounce rows
-- with it). A row without bounce_id is a bounce that left no record of its own (the subscriber
-- was blocklisted already, or over the count of the bounce action): it goes with the last hard
-- bounce or complaint record of its subscriber_id, or when a person deletes that subscriber's
-- bounces. One with no subscriber at all (the address is nobody's any more) only goes by SQL
-- (FORK.md).
-- RecordBounce names the address the bounce is for in the setting axm.bounce_email of its
-- transaction: the address the bounce gives, or else axm_mailed_email. Failing to keep the
-- address never loses the bounce: the trigger only warns.
CREATE TABLE IF NOT EXISTS axm_bounced_emails (
    email_hash     BYTEA NOT NULL,
    kind           TEXT NOT NULL,
    bounce_id      INT NULL,
    subscriber_id  INT NULL,
    created_at     TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_axm_bounced_hash ON axm_bounced_emails(email_hash);
CREATE UNIQUE INDEX IF NOT EXISTS idx_axm_bounced_bounce ON axm_bounced_emails(bounce_id) WHERE bounce_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_axm_bounced_sub ON axm_bounced_emails(subscriber_id) WHERE bounce_id IS NULL;

-- When a subscriber's address last changed: a bounce that does not say its address is for the
-- current one only when it has not changed since the mail. Before this table, an edit may have
-- changed it: the last edit stands for a change.
CREATE TABLE IF NOT EXISTS axm_email_changes (
    subscriber_id  INT PRIMARY KEY REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    changed_at     TIMESTAMP WITH TIME ZONE NOT NULL
);
INSERT INTO axm_email_changes (subscriber_id, changed_at)
    SELECT id, updated_at FROM subscribers WHERE updated_at > created_at
    ON CONFLICT (subscriber_id) DO NOTHING;

CREATE OR REPLACE FUNCTION axm_email_changed()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO axm_email_changes (subscriber_id, changed_at) VALUES (NEW.id, NOW())
        ON CONFLICT (subscriber_id) DO UPDATE SET changed_at = EXCLUDED.changed_at;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_email_changed ON subscribers;
CREATE TRIGGER axm_email_changed AFTER UPDATE OF email ON subscribers
    FOR EACH ROW WHEN (OLD.email IS DISTINCT FROM NEW.email)
    EXECUTE FUNCTION axm_email_changed();

-- The address a mail of the campaign (NULL: an opt-in or a transactional mail, or not known)
-- went to, when it is surely the subscriber's current one: it never changed, or it changed more
-- than an hour (a send in progress) before the recorded send of that campaign to them. NULL
-- otherwise: a send record that is gone (retention) proves nothing.
CREATE OR REPLACE FUNCTION axm_mailed_email(p_subscriber INT, p_campaign INT)
RETURNS TEXT LANGUAGE sql STABLE AS $$
    SELECT s.email FROM subscribers s
    WHERE s.id = p_subscriber AND NOT EXISTS (
        SELECT 1 FROM axm_email_changes c WHERE c.subscriber_id = s.id AND c.changed_at >= COALESCE(
            (SELECT x.sent_at - INTERVAL '1 hour' FROM axm_campaign_sends x
                WHERE x.campaign_id = p_campaign AND x.subscriber_id = s.id), '-infinity'))
$$;

-- The bounces recorded before: the webhooks say in their payload which address a bounce was for,
-- each in its own field. The others are taken in by axm_mailed_email. SES and SendGrid are taken
-- in by the migration's Go code (V6_2_1_axm_16), by the addresses their notifications name alone,
-- tied to no record or subscriber: a person lets such an address go by deleting its row (FORK.md).
INSERT INTO axm_bounced_emails (email_hash, kind, bounce_id, subscriber_id)
    SELECT axm_email_hash(a.addr), b.type::TEXT, b.id, b.subscriber_id
    FROM bounces b
    CROSS JOIN LATERAL (SELECT COALESCE(CASE b.source
        WHEN 'postmark' THEN NULLIF(b.meta->>'Email', '')
        WHEN 'forwardemail' THEN NULLIF(b.meta->>'recipient', '')
        WHEN 'lettermint' THEN NULLIF(b.meta->'data'->>'recipient', '')
        WHEN 'azure' THEN NULLIF(b.meta->'data'->>'recipient', '')
        END, axm_mailed_email(b.subscriber_id, b.campaign_id)) AS addr) a
    WHERE b.type IN ('hard', 'complaint') AND b.source NOT IN ('ses', 'sendgrid') AND a.addr LIKE '%@%'
    ON CONFLICT (bounce_id) WHERE bounce_id IS NOT NULL DO NOTHING;

CREATE OR REPLACE FUNCTION axm_bounced_record()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    v_email TEXT := NULLIF(current_setting('axm.bounce_email', true), '');
BEGIN
    IF v_email IS NOT NULL THEN
        BEGIN
            INSERT INTO axm_bounced_emails (email_hash, kind, bounce_id, subscriber_id)
                VALUES (axm_email_hash(v_email), NEW.type::TEXT, NEW.id, NEW.subscriber_id);
            PERFORM set_config('axm.bounce_recorded', '1', true);
        EXCEPTION WHEN OTHERS THEN
            -- The bounce itself must not be lost for the sake of the address.
            RAISE WARNING 'axm_bounced_record: %', SQLERRM;
        END;
    END IF;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_bounced_record ON bounces;
CREATE TRIGGER axm_bounced_record AFTER INSERT ON bounces
    FOR EACH ROW WHEN (NEW.type IN ('hard', 'complaint'))
    EXECUTE FUNCTION axm_bounced_record();

CREATE OR REPLACE FUNCTION axm_bounced_release()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    -- The subscriber is gone when the bounce rows are deleted with it: the address stays.
    IF EXISTS (SELECT 1 FROM subscribers WHERE id = OLD.subscriber_id) THEN
        DELETE FROM axm_bounced_emails WHERE bounce_id = OLD.id;
        IF NOT EXISTS (SELECT 1 FROM bounces WHERE subscriber_id = OLD.subscriber_id AND type IN ('hard', 'complaint')) THEN
            DELETE FROM axm_bounced_emails WHERE subscriber_id = OLD.subscriber_id AND bounce_id IS NULL;
        END IF;
    END IF;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_bounced_release ON bounces;
CREATE TRIGGER axm_bounced_release AFTER DELETE ON bounces
    FOR EACH ROW WHEN (OLD.type IN ('hard', 'complaint'))
    EXECUTE FUNCTION axm_bounced_release();
-- End of AXM bounced addresses.
-- AXM campaign follow-ups (LST-47). Keep this block identical to V6_2_1_axm_17.
CREATE TABLE IF NOT EXISTS axm_campaign_followups (
    campaign_id        INTEGER PRIMARY KEY REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    parent_campaign_id INTEGER NOT NULL UNIQUE REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    -- The follow-up list by its UUID: a list that goes to the trash and comes back has the same UUID.
    list_uuid          UUID NOT NULL,
    condition          JSONB NOT NULL,
    counts             JSONB NOT NULL DEFAULT '{}',
    -- Who the sender left out so far, by reason, and how many batches it judged.
    recheck            JSONB NOT NULL DEFAULT '{}',
    rechecked_at       TIMESTAMP WITH TIME ZONE NULL,
    created_by         INTEGER NULL REFERENCES users(id) ON DELETE SET NULL,
    created_at         TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    CHECK (campaign_id <> parent_campaign_id)
);
-- People the sender left out of a follow-up campaign when it judged their batch, with the reason
-- (as axm_followup_judge, and 5: no longer subscribed through the campaign's lists). Their
-- subscriptions are not changed. A later judgement of the same person replaces the row.
CREATE TABLE IF NOT EXISTS axm_campaign_followup_holds (
    campaign_id   INTEGER NOT NULL REFERENCES axm_campaign_followups(campaign_id) ON DELETE CASCADE ON UPDATE CASCADE,
    subscriber_id INTEGER NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    reason        SMALLINT NOT NULL,
    PRIMARY KEY (campaign_id, subscriber_id)
);
-- People the sender decided to send a follow-up campaign to, written in the judgement of their
-- batch before their message is queued; sent is set when their send record is written. A finished
-- follow-up counts them as its to_send (whatever happened to their subscription, send record or
-- data later: the row has only the number and outlives the subscriber); one who is judged again
-- before their message went out (a pause drops queued messages) and left out loses the row. The
-- rows belong to the campaign, not to its link to the original: when the original is deleted the
-- campaign goes on as an ordinary one, and still does not send to whom it was sent to.
CREATE TABLE IF NOT EXISTS axm_campaign_followup_claims (
    campaign_id   INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    subscriber_id INTEGER NOT NULL,
    sent          BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (campaign_id, subscriber_id)
);
-- Who got the original campaign, kept when the follow-up is made (and when a send record of the
-- original comes later), and whether the draft was made for them (made_for: put on the follow-up
-- list then). They are judged whatever happens to their list row or to the original's send
-- records, which expire.
CREATE TABLE IF NOT EXISTS axm_campaign_followup_members (
    campaign_id   INTEGER NOT NULL REFERENCES axm_campaign_followups(campaign_id) ON DELETE CASCADE ON UPDATE CASCADE,
    subscriber_id INTEGER NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    made_for      BOOLEAN NOT NULL,
    PRIMARY KEY (campaign_id, subscriber_id)
);
-- The times opens and clicks were not recorded per subscriber (individual tracking off, or
-- tracking switched off). Settings take effect when the app starts, so a time begins at a start
-- with tracking off and ends at the next start with it on. A follow-up of a campaign that went
-- out before such a time ended cannot see its people's reactions of that time.
CREATE TABLE IF NOT EXISTS axm_tracking_off (
    started_at TIMESTAMP WITH TIME ZONE PRIMARY KEY,
    ended_at   TIMESTAMP WITH TIME ZONE NULL
);
-- Opens and clicks of the original campaign, kept for the follow-up as they are recorded (and
-- copied from the records when it is made): clearing the statistics or the send records' keeping
-- time does not take them away.
CREATE TABLE IF NOT EXISTS axm_campaign_followup_reactions (
    campaign_id   INTEGER NOT NULL REFERENCES axm_campaign_followups(campaign_id) ON DELETE CASCADE ON UPDATE CASCADE,
    subscriber_id INTEGER NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    opened        BOOLEAN NOT NULL DEFAULT FALSE,
    clicked       BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (campaign_id, subscriber_id)
);
-- Whether follow-up campaign p_campaign also reaches p_sub through a list other than its
-- follow-up list(s) p_lists (a list added to it by hand): such a person is not left out.
CREATE OR REPLACE FUNCTION axm_followup_reaches_otherwise(p_campaign INT, p_sub INT, p_lists INT[])
RETURNS BOOLEAN LANGUAGE SQL STABLE AS $$
    SELECT EXISTS (
        SELECT 1 FROM campaign_lists cl JOIN lists ol ON ol.id = cl.list_id
        WHERE cl.campaign_id = p_campaign AND NOT (cl.list_id = ANY(p_lists)) AND (
            (ol.axm_filter IS NULL AND EXISTS (
                SELECT 1 FROM subscriber_lists o WHERE o.list_id = ol.id AND o.subscriber_id = p_sub
                    AND CASE WHEN ol.optin = 'double' THEN o.status = 'confirmed' ELSE o.status != 'unsubscribed' END))
            OR (ol.axm_filter IS NOT NULL AND EXISTS (
                SELECT 1 FROM axm_dynamic_list_members(ol.id, p_sub - 1, p_sub, 1))))
    );
$$;
-- The judgement of who a follow-up leaves out, in one place: the sender reads it for every batch
-- just before sending (axm-followup-claim), and the count of who would be left out now reads it. One row per person on the follow-up list (subscribed, not sent the follow-up yet, not
-- reached through another list of the campaign) who got the original, with the reason to hold
-- them back: 0 none, 1 blocked, 2 opted out of the original's lists, 4 reactions cannot be seen
-- (per-subscriber tracking off now, p_tracking, or for a time since the original went out), -1
-- the condition is broken. A reaction counts from the copy kept for the follow-up or any record
-- of it still there. A "did" condition held for the people the draft was made for. p_subs NULL
-- means everyone.
CREATE OR REPLACE FUNCTION axm_followup_judge(p_campaign INT, p_subs INT[], p_tracking BOOLEAN)
RETURNS TABLE (subscriber_id INT, sub_status TEXT, optin TEXT, reason INT)
LANGUAGE SQL STABLE AS $$
    WITH f AS (
        SELECT fu.parent_campaign_id AS parent, fu.condition->>'open' AS open, fu.condition->>'click' AS click,
            fu.list_uuid, COALESCE(pc.started_at, pc.created_at) AS parent_start
        FROM axm_campaign_followups fu JOIN campaigns pc ON pc.id = fu.parent_campaign_id
        WHERE fu.campaign_id = p_campaign
    ),
    lst AS (
        SELECT l.id, l.optin::TEXT AS optin FROM f
        JOIN lists l ON l.uuid = f.list_uuid AND l.axm_filter IS NULL
        JOIN campaign_lists cl ON cl.list_id = l.id AND cl.campaign_id = p_campaign
    ),
    known AS (
        SELECT (f.open <> 'no' AND f.click <> 'no') OR (p_tracking AND NOT EXISTS (
            SELECT 1 FROM axm_tracking_off o WHERE o.ended_at IS NULL OR o.ended_at > f.parent_start)) AS ok
        FROM f
    )
    SELECT sl.subscriber_id, sl.status::TEXT, lst.optin, CASE
        WHEN s.status = 'blocklisted' THEN 1
        WHEN EXISTS (
            SELECT 1 FROM campaign_lists pl JOIN subscriber_lists u ON u.list_id = pl.list_id
            WHERE pl.campaign_id = f.parent AND u.subscriber_id = sl.subscriber_id AND u.status = 'unsubscribed'
        ) THEN 2
        WHEN NOT known.ok THEN 4
        WHEN (f.open = 'no' AND (
                EXISTS (SELECT 1 FROM axm_campaign_followup_reactions r WHERE r.campaign_id = p_campaign AND r.subscriber_id = sl.subscriber_id AND r.opened)
                OR EXISTS (SELECT 1 FROM campaign_views v WHERE v.campaign_id = f.parent AND v.subscriber_id = sl.subscriber_id)
                OR EXISTS (SELECT 1 FROM axm_campaign_sends x WHERE x.campaign_id = f.parent AND x.subscriber_id = sl.subscriber_id AND x.opened_at IS NOT NULL)))
            OR (f.click = 'no' AND (
                EXISTS (SELECT 1 FROM axm_campaign_followup_reactions r WHERE r.campaign_id = p_campaign AND r.subscriber_id = sl.subscriber_id AND r.clicked)
                OR EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id = f.parent AND k.subscriber_id = sl.subscriber_id)
                OR EXISTS (SELECT 1 FROM axm_campaign_sends x WHERE x.campaign_id = f.parent AND x.subscriber_id = sl.subscriber_id AND x.clicked_at IS NOT NULL)))
            OR (NOT m.made_for AND (
                (f.open = 'yes' AND NOT (
                    EXISTS (SELECT 1 FROM axm_campaign_followup_reactions r WHERE r.campaign_id = p_campaign AND r.subscriber_id = sl.subscriber_id AND r.opened)
                    OR EXISTS (SELECT 1 FROM campaign_views v WHERE v.campaign_id = f.parent AND v.subscriber_id = sl.subscriber_id)
                    OR EXISTS (SELECT 1 FROM axm_campaign_sends x WHERE x.campaign_id = f.parent AND x.subscriber_id = sl.subscriber_id AND x.opened_at IS NOT NULL)))
                OR (f.click = 'yes' AND NOT (
                    EXISTS (SELECT 1 FROM axm_campaign_followup_reactions r WHERE r.campaign_id = p_campaign AND r.subscriber_id = sl.subscriber_id AND r.clicked)
                    OR EXISTS (SELECT 1 FROM link_clicks k WHERE k.campaign_id = f.parent AND k.subscriber_id = sl.subscriber_id)
                    OR EXISTS (SELECT 1 FROM axm_campaign_sends x WHERE x.campaign_id = f.parent AND x.subscriber_id = sl.subscriber_id AND x.clicked_at IS NOT NULL)))))
            THEN -1
        ELSE 0
    END
    FROM f CROSS JOIN known CROSS JOIN lst
    JOIN subscriber_lists sl ON sl.list_id = lst.id
    JOIN subscribers s ON s.id = sl.subscriber_id
    JOIN axm_campaign_followup_members m ON m.campaign_id = p_campaign AND m.subscriber_id = sl.subscriber_id
    WHERE sl.status != 'unsubscribed' AND (p_subs IS NULL OR sl.subscriber_id = ANY(p_subs))
        AND NOT EXISTS (SELECT 1 FROM axm_campaign_sends sent WHERE sent.campaign_id = p_campaign AND sent.subscriber_id = sl.subscriber_id)
        AND NOT axm_followup_reaches_otherwise(p_campaign, sl.subscriber_id, ARRAY[lst.id]);
$$;
-- Keeps an open or click of an original campaign for its follow-up as it is recorded: a view or
-- click row, or the open or click time written on the send record (that can come later than the
-- row, and the row can be cleared meanwhile).
CREATE OR REPLACE FUNCTION axm_followup_reaction()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    f RECORD;
    o BOOLEAN;
    k BOOLEAN;
BEGIN
    IF TG_TABLE_NAME = 'axm_campaign_sends' THEN
        o := NEW.opened_at IS NOT NULL;
        k := NEW.clicked_at IS NOT NULL;
    ELSE
        o := TG_TABLE_NAME = 'campaign_views';
        k := TG_TABLE_NAME = 'link_clicks';
    END IF;
    -- A follow-up being made of this campaign, and the sender judging a batch of one, take this
    -- lock exclusively: they wait for this reaction to be committed and then see it.
    PERFORM pg_advisory_xact_lock_shared(4747, NEW.campaign_id);
    FOR f IN SELECT fu.campaign_id FROM axm_campaign_followups fu JOIN campaigns c ON c.id = fu.campaign_id
        WHERE fu.parent_campaign_id = NEW.campaign_id AND c.status NOT IN ('finished', 'cancelled')
    LOOP
        INSERT INTO axm_campaign_followup_reactions (campaign_id, subscriber_id, opened, clicked)
        VALUES (f.campaign_id, NEW.subscriber_id, o, k)
        ON CONFLICT (campaign_id, subscriber_id) DO UPDATE SET
            opened = axm_campaign_followup_reactions.opened OR EXCLUDED.opened,
            clicked = axm_campaign_followup_reactions.clicked OR EXCLUDED.clicked;
    END LOOP;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_followup_reaction_view ON campaign_views;
CREATE TRIGGER axm_followup_reaction_view AFTER INSERT ON campaign_views
    FOR EACH ROW WHEN (NEW.subscriber_id IS NOT NULL) EXECUTE FUNCTION axm_followup_reaction();
DROP TRIGGER IF EXISTS axm_followup_reaction_click ON link_clicks;
CREATE TRIGGER axm_followup_reaction_click AFTER INSERT ON link_clicks
    FOR EACH ROW WHEN (NEW.subscriber_id IS NOT NULL) EXECUTE FUNCTION axm_followup_reaction();
-- Send records of an original campaign written after a follow-up of it was made (they are saved
-- shortly after the messages went out): the people are kept for the follow-up as well.
CREATE OR REPLACE FUNCTION axm_followup_recipients()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock_shared(4747, c.campaign_id) FROM (SELECT DISTINCT campaign_id FROM axm_new_sends) c;
    INSERT INTO axm_campaign_followup_members (campaign_id, subscriber_id, made_for)
    SELECT f.campaign_id, n.subscriber_id, FALSE
    FROM axm_new_sends n JOIN axm_campaign_followups f ON f.parent_campaign_id = n.campaign_id
    ON CONFLICT (campaign_id, subscriber_id) DO NOTHING;
    -- A follow-up's own send records mark the decisions as sent.
    UPDATE axm_campaign_followup_claims c SET sent = TRUE
    FROM axm_new_sends n WHERE c.campaign_id = n.campaign_id AND c.subscriber_id = n.subscriber_id AND NOT c.sent;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_followup_recipients ON axm_campaign_sends;
CREATE TRIGGER axm_followup_recipients AFTER INSERT ON axm_campaign_sends
    REFERENCING NEW TABLE AS axm_new_sends FOR EACH STATEMENT EXECUTE FUNCTION axm_followup_recipients();
DROP TRIGGER IF EXISTS axm_followup_reaction_send ON axm_campaign_sends;
CREATE TRIGGER axm_followup_reaction_send AFTER UPDATE OF opened_at, clicked_at ON axm_campaign_sends
    FOR EACH ROW WHEN ((OLD.opened_at IS NULL AND NEW.opened_at IS NOT NULL) OR (OLD.clicked_at IS NULL AND NEW.clicked_at IS NOT NULL))
    EXECUTE FUNCTION axm_followup_reaction();
-- What follow-up campaign p_campaign means to send, in one statement: the people it decided to send
-- to, and the people on its lists now whom the sender has not left out.
CREATE OR REPLACE FUNCTION axm_followup_to_send(p_campaign INT)
RETURNS INT LANGUAGE SQL STABLE AS $$
    SELECT COUNT(*)::INT FROM (
        SELECT c.subscriber_id FROM axm_campaign_followup_claims c WHERE c.campaign_id = p_campaign
        UNION
        SELECT m.id FROM (
            SELECT sl.subscriber_id AS id FROM campaign_lists cl
            JOIN lists l ON l.id = cl.list_id AND l.axm_filter IS NULL
            JOIN subscriber_lists sl ON sl.list_id = l.id
                AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed' ELSE sl.status != 'unsubscribed' END
            JOIN subscribers s ON s.id = sl.subscriber_id AND s.status != 'blocklisted'
            WHERE cl.campaign_id = p_campaign
            UNION
            SELECT dm.subscriber_id FROM campaign_lists cl
            JOIN lists l ON l.id = cl.list_id AND l.axm_filter IS NOT NULL
            CROSS JOIN LATERAL axm_dynamic_list_members(l.id) dm
            WHERE cl.campaign_id = p_campaign
        ) m
        WHERE NOT EXISTS (SELECT 1 FROM axm_campaign_followup_holds h WHERE h.campaign_id = p_campaign AND h.subscriber_id = m.id)
    ) x;
$$;
-- The start of a follow-up's run (next-campaigns sets to_send and max_subscriber_id together, and
-- is the only statement that sets max_subscriber_id) sets its to_send to axm_followup_to_send, and
-- its finish to the people it decided to send to. Ordinary campaigns are left as they are.
CREATE OR REPLACE FUNCTION axm_followup_recount()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM axm_campaign_followups WHERE campaign_id = NEW.id) THEN
        RETURN NEW;
    END IF;
    IF TG_ARGV[0] = 'finish' THEN
        NEW.to_send := (SELECT COUNT(*) FROM axm_campaign_followup_claims c WHERE c.campaign_id = NEW.id);
        RETURN NEW;
    END IF;
    NEW.to_send := axm_followup_to_send(NEW.id);
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS axm_followup_recount ON campaigns;
CREATE TRIGGER axm_followup_recount BEFORE UPDATE OF max_subscriber_id ON campaigns
    FOR EACH ROW EXECUTE FUNCTION axm_followup_recount('start');
DROP TRIGGER IF EXISTS axm_followup_finished ON campaigns;
CREATE TRIGGER axm_followup_finished BEFORE UPDATE OF status ON campaigns
    FOR EACH ROW WHEN (NEW.status = 'finished' AND OLD.status IS DISTINCT FROM 'finished')
    EXECUTE FUNCTION axm_followup_recount('finish');
-- End of AXM campaign follow-ups.

-- AXM unbounded dynamic list membership (LST-67). Keep this block identical to V6_2_1_axm_18.
-- Keep JIT local to this enumeration: compiling the joins per list costs hundreds of
-- milliseconds on the 400k fixture, and hiding the function body keeps unused branches
-- from triggering JIT for static-only campaign counts.
CREATE OR REPLACE FUNCTION axm_filter_members_unlimited(p_filter JSONB, p_list_id INT, p_after INT, p_upto INT)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE PARALLEL SAFE SET jit = off AS $$
    WITH rule AS MATERIALIZED (
        SELECT p_filter #>> '{base,type}' AS base_type,
            COALESCE(p_filter #> '{base,lists}', '[]'::JSONB) AS base_lists,
            CASE WHEN p_filter->>'version' = '2' THEN COALESCE(p_filter #> '{exclude,lists}', '[]'::JSONB)
                ELSE '[]'::JSONB END AS exclude_lists,
            CASE WHEN p_filter->>'version' = '2' THEN jsonb_set(p_filter, '{version}', '1'::JSONB)
                ELSE p_filter END AS matcher,
            p_filter->>'version' = '2' AND p_filter->'conditions' = '[]'::JSONB AS match_all
    ),
    -- For a single equality, the 'all' and 'any' forms are identical. Resolve the
    -- validated key and value once for the attribute-first path.
    match_rule AS MATERIALIZED (
        SELECT r.*, cond->>'value' AS eq_value, CASE
            -- A numeric JSON value prints as a number; true and false also match
            -- their textual spellings. Other alphabetic values only match strings.
            WHEN cond->>'value' ~ '^[[:alpha:]]' AND cond->>'value' NOT IN ('true', 'false')
            THEN to_jsonb(cond->>'value') END AS eq_text, CASE
            WHEN r.matcher->>'version' = '1' AND r.matcher->>'match' IN ('all', 'any')
              AND r.matcher->'conditions' = jsonb_build_array(cond)
              AND cond->>'op' = 'eq' AND jsonb_typeof(cond->'key') = 'string'
              AND length(cond->>'key') BETWEEN 1 AND 64
            THEN cond->>'key' END AS eq_key
        FROM rule r CROSS JOIN LATERAL (SELECT r.matcher->'conditions'->0 AS cond) c
    ),
    base_lists AS MATERIALIZED (
        SELECT l.id, l.optin FROM lists l CROSS JOIN rule r
        WHERE l.axm_filter IS NULL
          AND (r.base_type = 'all' OR (r.base_type = 'lists' AND r.base_lists @> to_jsonb(l.id)))
    ),
    base_members AS NOT MATERIALIZED (
        SELECT sl.subscriber_id FROM base_lists l
        CROSS JOIN LATERAL (
            SELECT sl.subscriber_id FROM subscriber_lists sl
            WHERE sl.list_id = l.id AND sl.subscriber_id > p_after AND sl.subscriber_id <= p_upto
              AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
                  ELSE sl.status != 'unsubscribed' END
            OFFSET 0
        ) sl
    ),
    -- Limit the size probe. Narrow bases evaluate conditions only for their members.
    -- The attribute scan saves index lookups for broad bases with a cheap comparison.
    strategy AS MATERIALIZED (
        SELECT CASE
            WHEN NOT EXISTS (SELECT 1 FROM base_members OFFSET 4095 LIMIT 1) THEN 'scoped'
            WHEN r.eq_key IS NOT NULL THEN 'attributes'
            ELSE 'default'
        END AS path FROM match_rule r
    ),
    scoped AS MATERIALIZED (
        SELECT DISTINCT subscriber_id FROM base_members
        WHERE (SELECT path FROM strategy) = 'scoped'
    ),
    matched AS MATERIALIZED (
        SELECT s.id FROM subscribers s CROSS JOIN match_rule r
        WHERE (SELECT path FROM strategy) = 'attributes'
          AND s.status != 'blocklisted' AND s.id > p_after AND s.id <= p_upto
          AND CASE WHEN r.eq_text IS NOT NULL THEN s.attribs->r.eq_key = r.eq_text
              ELSE jsonb_typeof(s.attribs->r.eq_key) IN ('string', 'number', 'boolean')
                  AND (s.attribs->r.eq_key) #>> '{}' = r.eq_value
          END
    ),
    candidates AS (
        SELECT s.id FROM matched s
        WHERE EXISTS (
            SELECT 1 FROM subscriber_lists sl JOIN base_lists l ON l.id = sl.list_id
            WHERE sl.subscriber_id = s.id
              AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
                  ELSE sl.status != 'unsubscribed' END
        )
        UNION ALL
        SELECT found.id FROM scoped b CROSS JOIN rule r
        CROSS JOIN LATERAL (
            SELECT s.id FROM subscribers s
            WHERE s.id = b.subscriber_id AND s.status != 'blocklisted'
              AND (r.match_all OR axm_filter_match(s.attribs, r.matcher))
            OFFSET 0
        ) found
    )
    SELECT s.id FROM candidates s CROSS JOIN rule r
    WHERE (r.exclude_lists = '[]'::JSONB OR NOT EXISTS (
        SELECT 1 FROM subscriber_lists xl
        WHERE xl.subscriber_id = s.id AND r.exclude_lists @> to_jsonb(xl.list_id)
    ))
    AND NOT EXISTS (
        SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = s.id
          AND ex.list_id = p_list_id AND ex.status = 'unsubscribed'
    )
    UNION ALL
    SELECT m.subscriber_id FROM axm_filter_members(p_filter, p_list_id, p_after, p_upto) m
    WHERE (SELECT path FROM strategy) = 'default'
    ORDER BY 1;
$$;

-- Keep the bounded query for batches and samples so their LIMIT can stop the scan early.
CREATE OR REPLACE FUNCTION axm_dynamic_list_members(p_list_id INT,
    p_after INT DEFAULT 0, p_upto INT DEFAULT 2147483647, p_limit INT DEFAULT NULL)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE PARALLEL SAFE AS $$
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_filter_members_unlimited(l.axm_filter, l.id, p_after, p_upto) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL AND p_limit IS NULL
    UNION ALL
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_filter_members(l.axm_filter, l.id, p_after, p_upto, p_limit) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL AND p_limit IS NOT NULL;
$$;
-- End of AXM unbounded dynamic list membership.

-- AXM expired send totals (LST-67). Keep this block identical to V6_2_1_axm_19.
CREATE TABLE IF NOT EXISTS axm_campaign_expired_sends (
    campaign_id INT PRIMARY KEY REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    sent BIGINT NOT NULL CHECK (sent > 0)
);
-- End of AXM expired send totals.

-- AXM preserve removed send totals (LST-67). Keep this block identical to V6_2_1_axm_20.
-- Only backfill once. Campaigns first sent after this migration have a complete tally.
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid = 'campaigns'::regclass
        AND attname = 'axm_legacy_send_history' AND NOT attisdropped) THEN
        ALTER TABLE campaigns ADD COLUMN axm_legacy_send_history BOOLEAN NOT NULL DEFAULT FALSE;
        UPDATE campaigns SET axm_legacy_send_history = TRUE
        WHERE started_at IS NOT NULL OR sent > 0 OR last_subscriber_id > 0;
    END IF;
END $$;

-- Lock parent campaigns before subscriber deletion cascades to their ledger rows.
-- Campaign deletion takes the parent lock first as well.
CREATE OR REPLACE FUNCTION axm_lock_send_campaigns_on_subscriber_delete()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM c.id FROM axm_campaign_sends s
    JOIN campaigns c ON c.id = s.campaign_id
    WHERE s.subscriber_id = OLD.id
    ORDER BY c.id
    FOR KEY SHARE OF c;
    RETURN OLD;
END;
$$;

CREATE OR REPLACE FUNCTION axm_count_removed_campaign_sends()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO axm_campaign_expired_sends AS tally (campaign_id, sent)
    SELECT r.campaign_id, COUNT(*)
    FROM removed_sends r
    JOIN campaigns c ON c.id = r.campaign_id
    -- When the campaign itself was deleted it has no parent row. A surviving
    -- follow-up decision already records the delivery, so skip that as well.
    WHERE NOT EXISTS (
        SELECT 1 FROM axm_campaign_followup_claims k
        WHERE k.campaign_id = r.campaign_id AND k.subscriber_id = r.subscriber_id AND k.sent
    )
    GROUP BY r.campaign_id
    ORDER BY r.campaign_id
    ON CONFLICT (campaign_id) DO UPDATE SET sent = tally.sent + EXCLUDED.sent;
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS axm_lock_send_campaigns_on_subscriber_delete ON subscribers;
CREATE TRIGGER axm_lock_send_campaigns_on_subscriber_delete
BEFORE DELETE ON subscribers FOR EACH ROW EXECUTE FUNCTION axm_lock_send_campaigns_on_subscriber_delete();

DROP TRIGGER IF EXISTS axm_count_removed_campaign_sends ON axm_campaign_sends;
CREATE TRIGGER axm_count_removed_campaign_sends
AFTER DELETE ON axm_campaign_sends REFERENCING OLD TABLE AS removed_sends
FOR EACH STATEMENT EXECUTE FUNCTION axm_count_removed_campaign_sends();
-- End of AXM preserve removed send totals.

-- AXM recent-send exclusion at send time (LST-65). Keep this block identical to V6_2_1_axm_21.
-- Who a campaign with a recent-send rule has left out so far. The sender decides it when it reads a
-- batch and the person stays out of that campaign afterwards (a pause that outlasts the rule's days,
-- a restart, or the expiry of a send record does not let them in). The rows go with the campaign.
-- Each concurrent writer checks a different parent row, avoiding shared
-- MultiXact locks on the campaign row for every subscriber in the batch.
CREATE TABLE IF NOT EXISTS axm_campaign_recent_hold_lanes (
    campaign_id INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE ON UPDATE CASCADE,
    lane SMALLINT NOT NULL CHECK (lane IN (0, 1, 2)),
    PRIMARY KEY (campaign_id, lane)
);
CREATE OR REPLACE FUNCTION axm_seed_recent_hold_lanes()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO axm_campaign_recent_hold_lanes (campaign_id, lane)
    SELECT c.id, lanes.lane
    FROM inserted_campaigns c CROSS JOIN (VALUES (0), (1), (2)) lanes(lane);
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_seed_recent_hold_lanes ON campaigns;
CREATE TRIGGER axm_seed_recent_hold_lanes AFTER INSERT ON campaigns
    REFERENCING NEW TABLE AS inserted_campaigns
    FOR EACH STATEMENT EXECUTE FUNCTION axm_seed_recent_hold_lanes();
INSERT INTO axm_campaign_recent_hold_lanes (campaign_id, lane)
SELECT c.id, lanes.lane
FROM campaigns c CROSS JOIN (VALUES (0), (1), (2)) lanes(lane)
ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS axm_campaign_recent_holds (
    campaign_id   INTEGER NOT NULL,
    subscriber_id INTEGER NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE ON UPDATE CASCADE,
    held_at       TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    lane          SMALLINT NOT NULL DEFAULT 0,
    PRIMARY KEY (campaign_id, subscriber_id),
    FOREIGN KEY (campaign_id, lane) REFERENCES axm_campaign_recent_hold_lanes(campaign_id, lane)
        ON DELETE CASCADE ON UPDATE CASCADE
);
-- Subscriber deletion cascades by subscriber_id without a campaign filter.
CREATE INDEX IF NOT EXISTS idx_axm_recent_holds_subscriber ON axm_campaign_recent_holds(subscriber_id);
-- Bounded keyset reads within each campaign list.
CREATE INDEX IF NOT EXISTS idx_axm_subscriber_lists_list_sub ON subscriber_lists(list_id, subscriber_id);
-- Whether the sender must apply the saved rule and preserve its holds. A rule whose chosen
-- campaigns were all deleted has no new matches, but any existing holds still apply.
CREATE OR REPLACE FUNCTION axm_recent_rule_on(p_campaign INT)
RETURNS BOOL LANGUAGE SQL STABLE AS $$
    SELECT EXISTS (
        SELECT 1 FROM axm_campaign_recent_rules rule
        JOIN campaigns own ON own.id = rule.campaign_id AND own.type = 'regular'
        WHERE rule.campaign_id = p_campaign
            AND NOT EXISTS (SELECT 1 FROM axm_campaign_followups f WHERE f.campaign_id = p_campaign)
    );
$$;
-- Which of p_subs the recent-send rule of campaign p_campaign leaves out now: the people with a send
-- record of a campaign in the rule's scope (as axm_recent_exclusion counts it) in the last days of
-- the rule. A campaign without a rule, a follow-up campaign and a campaign other than a regular one
-- leave out nobody; a person this campaign already sent to is never left out later.
CREATE OR REPLACE FUNCTION axm_recent_received(p_campaign INT, p_subs INT[])
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE AS $$
    WITH r AS (
        SELECT rule.days, rule.scope, rule.campaign_ids
        FROM axm_campaign_recent_rules rule
        WHERE rule.campaign_id = p_campaign AND axm_recent_rule_on(p_campaign)
    ), team_tags AS (
        SELECT DISTINCT tag
        FROM r, campaign_lists cl
        JOIN lists l ON l.id = cl.list_id
        CROSS JOIN LATERAL unnest(l.tags) AS t(tag)
        WHERE r.scope = 'team' AND cl.campaign_id = p_campaign AND tag LIKE '팀:_%'
    ), camps AS MATERIALIZED (
        SELECT c.id
        FROM campaigns c, r
        WHERE c.type = 'regular' AND c.id <> p_campaign
            AND (r.scope = 'all'
                OR (r.scope = 'campaigns' AND c.id = ANY(r.campaign_ids))
                OR (r.scope = 'team' AND c.id IN (
                    SELECT cl.campaign_id
                    FROM campaign_lists cl JOIN lists l ON l.id = cl.list_id
                    WHERE l.tags && ARRAY(SELECT tag FROM team_tags)
                )))
    )
    SELECT s.id
    FROM unnest(p_subs) AS s(id), r
    CROSS JOIN LATERAL (
        SELECT 1
        FROM (
            -- Keep the scope filter outside this lookup so Postgres starts with the
            -- (subscriber_id, sent_at) index instead of probing by every campaign ID.
            SELECT cs.campaign_id FROM axm_campaign_sends cs
            WHERE cs.subscriber_id = s.id
                AND cs.sent_at > NOW() - make_interval(days => r.days)
            OFFSET 0
        ) history
        WHERE history.campaign_id = ANY(ARRAY(SELECT id FROM camps))
        LIMIT 1
    ) received
    WHERE EXISTS (SELECT 1 FROM camps)
        AND NOT EXISTS (
            SELECT 1 FROM axm_campaign_sends own
            WHERE own.campaign_id = p_campaign AND own.subscriber_id = s.id
        );
$$;
-- End of AXM recent-send exclusion at send time.

-- AXM completed recent-send counts (LST-65). Keep this block identical to V6_2_1_axm_22.
ALTER TABLE axm_campaign_recent_rules ADD COLUMN IF NOT EXISTS finished_held_count INTEGER;

-- AXM-22 AUTOCOMMIT BOUNDARY

-- Save the aggregate with the status change. The subscriber-specific holds can still cascade.
CREATE OR REPLACE FUNCTION axm_snapshot_recent_holds()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    held_count INTEGER;
BEGIN
    -- removed_held_count was added by .23. Read it through the row JSON so this function also
    -- works while an existing database reruns .22 before .23 is replayed.
    SELECT COALESCE((to_jsonb(r)->>'removed_held_count')::INTEGER, 0)
        + (SELECT COUNT(*) FROM axm_campaign_recent_holds h WHERE h.campaign_id = NEW.id)
    INTO held_count FROM axm_campaign_recent_rules r WHERE r.campaign_id = NEW.id;
    IF FOUND THEN
        UPDATE axm_campaign_recent_rules SET finished_held_count = held_count WHERE campaign_id = NEW.id;
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS axm_recent_holds_finished ON campaigns;
CREATE TRIGGER axm_recent_holds_finished AFTER UPDATE OF status ON campaigns
    FOR EACH ROW WHEN (NEW.status = 'finished' AND OLD.status IS DISTINCT FROM 'finished')
    EXECUTE FUNCTION axm_snapshot_recent_holds();

-- AXM-22 AUTOCOMMIT BOUNDARY

-- Initialize all existing hold totals. Active campaigns ignore this column until they finish;
-- because the trigger is already live, a completion after this statement's snapshot overwrites
-- this initial value with the final batch count.
UPDATE axm_campaign_recent_rules r
SET finished_held_count = COALESCE((to_jsonb(r)->>'removed_held_count')::INTEGER, 0)
    + (SELECT COUNT(*) FROM axm_campaign_recent_holds h WHERE h.campaign_id = r.campaign_id)
WHERE r.finished_held_count IS NULL AND (
    COALESCE((to_jsonb(r)->>'removed_held_count')::INTEGER, 0) > 0 OR EXISTS (
        SELECT 1 FROM axm_campaign_recent_holds h WHERE h.campaign_id = r.campaign_id
    )
);
-- End of AXM completed recent-send counts.

-- AXM recent-send counts after subscriber deletion (LST-65). Keep the DDL identical to V6_2_1_axm_23.
-- Take the exclusive holds lock before acquiring any rule-table DDL lock. The campaign scan
-- reads holds before rules, and DROP TRIGGER itself needs AccessExclusive on holds; taking this
-- first keeps scans from holding AccessShare on holds while queued behind the rules DDL.
LOCK TABLE axm_campaign_recent_holds IN ACCESS EXCLUSIVE MODE;

ALTER TABLE axm_campaign_recent_rules ADD COLUMN IF NOT EXISTS removed_held_count INTEGER NOT NULL DEFAULT 0;

-- Keep only the count when subscriber deletion cascades to the holds.
CREATE OR REPLACE FUNCTION axm_count_removed_recent_holds()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    WITH removed AS (
        SELECT campaign_id, COUNT(*) AS n FROM removed_holds GROUP BY campaign_id
    ), locked AS (
        SELECT r.campaign_id, removed.n
        FROM axm_campaign_recent_rules r JOIN removed USING (campaign_id)
        ORDER BY r.campaign_id
        FOR UPDATE OF r
    )
    UPDATE axm_campaign_recent_rules r
    SET removed_held_count = r.removed_held_count + locked.n
    FROM locked WHERE r.campaign_id = locked.campaign_id;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_recent_holds_removed ON axm_campaign_recent_holds;
CREATE TRIGGER axm_recent_holds_removed AFTER DELETE ON axm_campaign_recent_holds
    REFERENCING OLD TABLE AS removed_holds FOR EACH STATEMENT
    EXECUTE FUNCTION axm_count_removed_recent_holds();

CREATE OR REPLACE FUNCTION axm_snapshot_recent_holds()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    held_count INTEGER;
BEGIN
    -- Read both counts from one snapshot, even when a subscriber is being deleted concurrently.
    SELECT r.removed_held_count + (SELECT COUNT(*) FROM axm_campaign_recent_holds h WHERE h.campaign_id = NEW.id)
    INTO held_count FROM axm_campaign_recent_rules r WHERE r.campaign_id = NEW.id;
    IF FOUND THEN
        UPDATE axm_campaign_recent_rules SET finished_held_count = held_count WHERE campaign_id = NEW.id;
    END IF;
    RETURN NEW;
END;
$$;
-- End of AXM recent-send counts after subscriber deletion.

-- AXM recent-send audience on resume (LST-65). Keep this block identical to V6_2_1_axm_24.
-- Losing the ledger table at runtime must not break campaign discovery.
CREATE OR REPLACE FUNCTION axm_recent_campaign_sent_ids(p_campaign INT)
RETURNS TABLE(subscriber_id INT) LANGUAGE plpgsql STABLE AS $$
BEGIN
    RETURN QUERY SELECT s.subscriber_id FROM axm_campaign_sends s WHERE s.campaign_id = p_campaign;
EXCEPTION WHEN undefined_table THEN
    RETURN;
END;
$$;
-- End of AXM recent-send audience on resume.

-- AXM delivered audience after subscriber deletion (LST-65). Keep this block identical to V6_2_1_axm_25.
ALTER TABLE axm_campaign_recent_rules ADD COLUMN IF NOT EXISTS removed_sent_count INTEGER NOT NULL DEFAULT 0;

CREATE OR REPLACE FUNCTION axm_count_removed_recent_sends()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    WITH removed AS (
        -- A subscriber's FK cascade removes the record after the subscriber is gone.
        -- Retention and other ledger-only deletes must not be counted as lost recipients.
        SELECT s.campaign_id, COUNT(*) AS n
        FROM removed_sends s
        JOIN axm_campaign_recent_rules r ON r.campaign_id = s.campaign_id
        WHERE NOT EXISTS (SELECT 1 FROM subscribers WHERE id = s.subscriber_id)
        GROUP BY s.campaign_id
    ), locked AS (
        SELECT r.campaign_id, removed.n
        FROM axm_campaign_recent_rules r JOIN removed USING (campaign_id)
        ORDER BY r.campaign_id
        FOR UPDATE OF r
    )
    UPDATE axm_campaign_recent_rules r
    SET removed_sent_count = r.removed_sent_count + locked.n
    FROM locked WHERE r.campaign_id = locked.campaign_id;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_recent_sends_removed ON axm_campaign_sends;
CREATE TRIGGER axm_recent_sends_removed AFTER DELETE ON axm_campaign_sends
    REFERENCING OLD TABLE AS removed_sends FOR EACH STATEMENT
    EXECUTE FUNCTION axm_count_removed_recent_sends();
-- End of AXM delivered audience after subscriber deletion.

-- AXM dynamic list picks (LST-101). Keep this block identical to V6_2_1_axm_26.
-- The people drawn for a dynamic list with a size limit (filter "pick"). They stay the list's
-- members while they still pass the rule; nobody is added in their place.
CREATE TABLE IF NOT EXISTS axm_dynamic_picks (
    list_id       INTEGER NOT NULL,
    subscriber_id INTEGER NOT NULL,
    PRIMARY KEY (list_id, subscriber_id)
);
CREATE INDEX IF NOT EXISTS idx_axm_dynamic_picks_sub ON axm_dynamic_picks (subscriber_id);

-- The same picks of a list in the trash, until it is restored or purged.
CREATE TABLE IF NOT EXISTS axm_deleted_list_picks (
    list_id       INTEGER NOT NULL,
    subscriber_id INTEGER NOT NULL,
    PRIMARY KEY (list_id, subscriber_id)
);

-- The picks of a list or a subscriber go when it is deleted. These are statement triggers on the
-- deleted rows, not foreign keys: a pick of 400,000 people stored under foreign keys costs about
-- 10 seconds of per-row checks, and a delete of many rows is one statement here.
CREATE OR REPLACE FUNCTION axm_drop_picks_of_lists()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM axm_dynamic_picks WHERE list_id IN (SELECT id FROM removed_lists);
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_drop_list_picks ON lists;
CREATE TRIGGER axm_drop_list_picks AFTER DELETE ON lists
    REFERENCING OLD TABLE AS removed_lists FOR EACH STATEMENT
    EXECUTE FUNCTION axm_drop_picks_of_lists();

CREATE OR REPLACE FUNCTION axm_drop_picks_of_subscribers()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM axm_dynamic_picks WHERE subscriber_id IN (SELECT id FROM removed_subscribers);
    DELETE FROM axm_deleted_list_picks WHERE subscriber_id IN (SELECT id FROM removed_subscribers);
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_drop_subscriber_picks ON subscribers;
CREATE TRIGGER axm_drop_subscriber_picks AFTER DELETE ON subscribers
    REFERENCING OLD TABLE AS removed_subscribers FOR EACH STATEMENT
    EXECUTE FUNCTION axm_drop_picks_of_subscribers();

CREATE OR REPLACE FUNCTION axm_drop_picks_of_trashed_lists()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM axm_deleted_list_picks WHERE list_id IN (SELECT list_id FROM purged_lists);
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_drop_trashed_list_picks ON axm_deleted_lists;
CREATE TRIGGER axm_drop_trashed_list_picks AFTER DELETE ON axm_deleted_lists
    REFERENCING OLD TABLE AS purged_lists FOR EACH STATEMENT
    EXECUTE FUNCTION axm_drop_picks_of_trashed_lists();

-- The drawn people of a dynamic list that are still members: the conditions of
-- axm_filter_members(), read for the picked people only, so the work is the size of the pick.
-- The SET clause keeps the function from being inlined: the table of picks then stays out of the
-- plan that the subscribers query checks against its list of tables a user's query may read.
CREATE OR REPLACE FUNCTION axm_pinned_members(p_list_id INT,
    p_after INT DEFAULT 0, p_upto INT DEFAULT 2147483647, p_limit INT DEFAULT NULL)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE PARALLEL SAFE SET jit = off AS $$
    SELECT s.id FROM lists dl
    JOIN axm_dynamic_picks pk ON pk.list_id = dl.id
    JOIN subscribers s ON s.id = pk.subscriber_id
    WHERE dl.id = p_list_id AND dl.axm_filter IS NOT NULL
        AND s.status != 'blocklisted' AND s.id > p_after AND s.id <= p_upto
        AND CASE
            WHEN dl.axm_filter->>'version' IS DISTINCT FROM '2' THEN axm_filter_match(s.attribs, dl.axm_filter)
            WHEN dl.axm_filter->'conditions' = '[]'::JSONB THEN TRUE
            ELSE axm_filter_match(s.attribs, jsonb_set(dl.axm_filter, '{version}', '1'::JSONB))
        END
        AND EXISTS (
            SELECT 1 FROM subscriber_lists sl JOIN lists l ON l.id = sl.list_id
            WHERE sl.subscriber_id = s.id AND l.axm_filter IS NULL
                AND (dl.axm_filter->'base'->>'type' = 'all' OR
                    (dl.axm_filter->'base'->>'type' = 'lists' AND
                        COALESCE(dl.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                AND CASE WHEN l.optin = 'double' THEN sl.status = 'confirmed'
                    ELSE sl.status != 'unsubscribed' END
        )
        AND (dl.axm_filter->>'version' IS DISTINCT FROM '2' OR NOT EXISTS (
            SELECT 1 FROM subscriber_lists xl WHERE xl.subscriber_id = s.id
                AND COALESCE(dl.axm_filter->'exclude'->'lists', '[]'::JSONB) @> to_jsonb(xl.list_id)
        ))
        AND NOT EXISTS (
            SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = s.id
                AND ex.list_id = dl.id AND ex.status = 'unsubscribed'
        )
    ORDER BY s.id LIMIT p_limit;
$$;

-- Every reader of dynamic list members goes through this function: a list with a pick reads
-- its drawn people, any other list reads its rule exactly as before (the bounded query for
-- batches and samples, the unbounded one for a whole enumeration).
CREATE OR REPLACE FUNCTION axm_dynamic_list_members(p_list_id INT,
    p_after INT DEFAULT 0, p_upto INT DEFAULT 2147483647, p_limit INT DEFAULT NULL)
RETURNS TABLE(subscriber_id INT) LANGUAGE SQL STABLE PARALLEL SAFE AS $$
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_filter_members_unlimited(l.axm_filter, l.id, p_after, p_upto) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL AND l.axm_filter->'pick' IS NULL AND p_limit IS NULL
    UNION ALL
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_filter_members(l.axm_filter, l.id, p_after, p_upto, p_limit) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL AND l.axm_filter->'pick' IS NULL AND p_limit IS NOT NULL
    UNION ALL
    SELECT m.subscriber_id FROM lists l
    CROSS JOIN LATERAL axm_pinned_members(l.id, p_after, p_upto, p_limit) m
    WHERE l.id = p_list_id AND l.axm_filter IS NOT NULL AND l.axm_filter->'pick' IS NOT NULL;
$$;
-- End of AXM dynamic list picks.

-- AXM team SES tenants (LST-108). Keep this block identical to V6_2_1_axm_27.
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
-- End of AXM team SES tenants.
-- AXM blocked subscriber rows (LST-112). Keep this block identical to V6_2_1_axm_28.
-- A blocklisted person gets no new subscription row, whichever way it is added, and a path that
-- adds or confirms a subscription does not change the rows they have. Before this, such a row
-- was forced to 'unsubscribed', and axm_propagate_draw_unsub read that as the person's own
-- unsubscribe and spread it to the source list of a drawn list. What stays as it was:
--   - an 'unsubscribed' row on a dynamic list (the exclusion row of a real unsubscribe),
--   - a row that already exists (the statements that unsubscribe write it with ON CONFLICT),
--   - a status change to 'unsubscribed' (the trigger does not run for it),
--   - a list restored from the trash (the restore sets axm.restore_list to the list's ID):
--     the person's rows come back 'unsubscribed' and nothing is passed on.
-- The status is read with FOR KEY SHARE: a statement that blocks somebody with FOR UPDATE first
-- waits for an add that has written a row and not committed, and then sees that row. A hard
-- bounce only updates the status (no key lock), so it never waits.
CREATE OR REPLACE FUNCTION axm_block_subscription()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    v_status subscriber_status;
BEGIN
    SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id FOR KEY SHARE;
    IF v_status IS DISTINCT FROM 'blocklisted' THEN RETURN NEW; END IF;
    IF TG_OP = 'INSERT' THEN
        IF current_setting('axm.restore_list', true) = NEW.list_id::text THEN
            NEW.status = 'unsubscribed';
            RETURN NEW;
        END IF;
        IF EXISTS (SELECT 1 FROM subscriber_lists WHERE subscriber_id = NEW.subscriber_id AND list_id = NEW.list_id) THEN
            RETURN NEW;
        END IF;
        IF NEW.status = 'unsubscribed' AND EXISTS (SELECT 1 FROM lists WHERE id = NEW.list_id AND axm_filter IS NOT NULL) THEN
            RETURN NEW;
        END IF;
    END IF;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_block_subscription ON subscriber_lists;
DROP TRIGGER IF EXISTS axm_block_subscription_ins ON subscriber_lists;
CREATE TRIGGER axm_block_subscription_ins BEFORE INSERT ON subscriber_lists
    FOR EACH ROW EXECUTE FUNCTION axm_block_subscription();
CREATE TRIGGER axm_block_subscription BEFORE UPDATE ON subscriber_lists
    FOR EACH ROW WHEN (NEW.status != 'unsubscribed') EXECUTE FUNCTION axm_block_subscription();

CREATE OR REPLACE FUNCTION axm_propagate_draw_unsub()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    d RECORD;
BEGIN
    -- A list restored from the trash brings back what it held: no unsubscribe in it is news (LST-112).
    IF current_setting('axm.restore_list', true) = NEW.list_id::text THEN RETURN NULL; END IF;
    IF TG_OP = 'UPDATE' AND OLD.status = 'unsubscribed' THEN RETURN NULL; END IF;
    IF NOT EXISTS (SELECT 1 FROM axm_list_draws) THEN RETURN NULL; END IF;
    UPDATE subscriber_lists dl SET status = 'unsubscribed', updated_at = NOW()
    FROM axm_list_draws dr JOIN lists sl ON sl.id = dr.source_list_id
    WHERE dr.list_id = dl.list_id AND dl.subscriber_id = NEW.subscriber_id
        AND dl.status != 'unsubscribed' AND dr.list_id != NEW.list_id
        AND (
            (sl.axm_filter IS NULL AND sl.id = NEW.list_id)
            OR (sl.axm_filter IS NOT NULL AND NOT (
                EXISTS (SELECT 1 FROM subscribers s WHERE s.id = NEW.subscriber_id AND s.status != 'blocklisted')
                AND EXISTS (
                    SELECT 1 FROM subscriber_lists bl JOIN lists l ON l.id = bl.list_id
                    WHERE bl.subscriber_id = NEW.subscriber_id AND l.axm_filter IS NULL
                        AND NOT EXISTS (SELECT 1 FROM axm_list_draws xd WHERE xd.list_id = l.id)
                        AND (sl.axm_filter->'base'->>'type' = 'all' OR
                            (sl.axm_filter->'base'->>'type' = 'lists' AND
                                COALESCE(sl.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                        AND CASE WHEN l.optin = 'double' THEN bl.status = 'confirmed'
                            ELSE bl.status != 'unsubscribed' END
                )
                AND NOT EXISTS (
                    SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = NEW.subscriber_id
                        AND ex.list_id = sl.id AND ex.status = 'unsubscribed'
                )
            ))
        );
    FOR d IN SELECT dr.source_list_id, sl.axm_filter FROM axm_list_draws dr
        JOIN lists sl ON sl.id = dr.source_list_id WHERE dr.list_id = NEW.list_id
    LOOP
        IF d.axm_filter IS NULL THEN
            UPDATE subscriber_lists SET status = 'unsubscribed', updated_at = NOW()
            WHERE list_id = d.source_list_id AND subscriber_id = NEW.subscriber_id AND status != 'unsubscribed';
        ELSE
            INSERT INTO subscriber_lists (subscriber_id, list_id, status)
            VALUES (NEW.subscriber_id, d.source_list_id, 'unsubscribed')
            ON CONFLICT (subscriber_id, list_id) DO UPDATE SET status = 'unsubscribed', updated_at = NOW()
            WHERE subscriber_lists.status != 'unsubscribed';
            UPDATE subscriber_lists SET status = 'unsubscribed', updated_at = NOW()
            WHERE subscriber_id = NEW.subscriber_id AND status != 'unsubscribed' AND list_id IN (
                SELECT l.id FROM lists l WHERE l.axm_filter IS NULL
                    AND (d.axm_filter->'base'->>'type' = 'all' OR
                        (d.axm_filter->'base'->>'type' = 'lists' AND
                            COALESCE(d.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
            );
        END IF;
    END LOOP;
    RETURN NULL;
END;
$$;
-- End of AXM blocked subscriber rows.
-- AXM block state (LST-117). Keep this block identical to V6_2_1_axm_29.
-- The state of a subscription row that a block ended, kept in both subscriber_lists and
-- axm_deleted_list_subs: axm_inactive_by_block = true means the row is 'unsubscribed' only because
-- the person is blocklisted, and axm_block_prev_status keeps what it was. A real refusal of the
-- person is 'unsubscribed' with the flag false and no previous status. Once a block commits,
-- a blocklisted person has no active row, live or in the trash; unblocking alone brings none back.
--   - axm_block_subscription / axm_block_trash_subscription guard every write of a row,
--   - axm_block_cleanup (deferred, at commit) ends the active rows of somebody who was blocked,
--   - axm_propagate_draw_unsub passes on only a real refusal (the flag is false).
-- A guard locks the person FOR KEY SHARE and reads their status in the NEXT statement: a select
-- that waited on a non-key update returns the old row version.
-- A person who is already blocked: an old row is kept as it is. A real refusal row is not
-- overwritten by an end-by-block. The old trigger axm_unsubscribe_blocked_email is dropped; the
-- cleanup does its job without losing the previous status.
-- No downgrade: the way back is a restore of the backup taken before this migration.
ALTER TABLE subscriber_lists ADD COLUMN IF NOT EXISTS axm_inactive_by_block BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE subscriber_lists ADD COLUMN IF NOT EXISTS axm_block_prev_status subscription_status NULL;
ALTER TABLE axm_deleted_list_subs ADD COLUMN IF NOT EXISTS axm_inactive_by_block BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE axm_deleted_list_subs ADD COLUMN IF NOT EXISTS axm_block_prev_status subscription_status NULL;

-- live guard (replaces .28)
CREATE OR REPLACE FUNCTION axm_block_subscription()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    v_status subscriber_status;
BEGIN
    IF TG_OP = 'INSERT' OR NEW.subscriber_id IS DISTINCT FROM OLD.subscriber_id THEN
        -- lock first, read in a NEW statement: a FOR KEY SHARE select that waited on a non-key
        -- update returns the old row version, so the status must be read after the lock is held
        PERFORM 1 FROM subscribers WHERE id = NEW.subscriber_id FOR KEY SHARE;
        SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id;
    ELSE
        SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id;
    END IF;
    IF v_status IS DISTINCT FROM 'blocklisted' THEN
        IF NEW.status != 'unsubscribed' THEN
            NEW.axm_inactive_by_block = false;
            NEW.axm_block_prev_status = NULL;
        END IF;
        RETURN NEW;
    END IF;
    IF TG_OP = 'INSERT' THEN
        IF current_setting('axm.restore_list', true) = NEW.list_id::text THEN
            IF NEW.status != 'unsubscribed' THEN
                NEW.axm_block_prev_status = NEW.status;
                NEW.axm_inactive_by_block = true;
                NEW.status = 'unsubscribed';
            END IF;
            RETURN NEW;
        END IF;
        IF EXISTS (SELECT 1 FROM subscriber_lists WHERE subscriber_id = NEW.subscriber_id AND list_id = NEW.list_id) THEN
            RETURN NEW;
        END IF;
        IF NEW.status = 'unsubscribed' AND EXISTS (SELECT 1 FROM lists WHERE id = NEW.list_id AND axm_filter IS NOT NULL) THEN
            RETURN NEW;
        END IF;
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.status = 'unsubscribed' THEN
        -- an inactive row follows a changed key of the person (ON UPDATE CASCADE); skipping it would orphan it
        RETURN NEW;
    END IF;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_block_subscription ON subscriber_lists;
DROP TRIGGER IF EXISTS axm_block_subscription_ins ON subscriber_lists;
CREATE TRIGGER axm_block_subscription_ins BEFORE INSERT ON subscriber_lists
    FOR EACH ROW EXECUTE FUNCTION axm_block_subscription();
CREATE TRIGGER axm_block_subscription BEFORE UPDATE ON subscriber_lists
    FOR EACH ROW WHEN (NEW.status != 'unsubscribed' OR NEW.subscriber_id != OLD.subscriber_id) EXECUTE FUNCTION axm_block_subscription();

-- trash guard
CREATE OR REPLACE FUNCTION axm_block_trash_subscription()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    v_status subscriber_status;
BEGIN
    IF TG_OP = 'INSERT' OR NEW.subscriber_id IS DISTINCT FROM OLD.subscriber_id THEN
        -- lock first, read in a NEW statement: a FOR KEY SHARE select that waited on a non-key
        -- update returns the old row version, so the status must be read after the lock is held
        PERFORM 1 FROM subscribers WHERE id = NEW.subscriber_id FOR KEY SHARE;
        SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id;
    ELSE
        SELECT status INTO v_status FROM subscribers WHERE id = NEW.subscriber_id;
    END IF;
    IF NEW.status != 'unsubscribed' AND v_status = 'blocklisted' AND TG_OP = 'UPDATE'
        AND OLD.status = 'unsubscribed' AND NOT OLD.axm_inactive_by_block THEN
        -- a real refusal of a blocked person is not turned into an end-by-block
        RETURN NULL;
    END IF;
    IF NEW.status != 'unsubscribed' THEN
        IF v_status = 'blocklisted' THEN
            NEW.axm_block_prev_status = NEW.status;
            NEW.axm_inactive_by_block = true;
            NEW.status = 'unsubscribed';
        ELSE
            NEW.axm_inactive_by_block = false;
            NEW.axm_block_prev_status = NULL;
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS axm_block_trash_subscription ON axm_deleted_list_subs;
CREATE TRIGGER axm_block_trash_subscription BEFORE INSERT OR UPDATE ON axm_deleted_list_subs
    FOR EACH ROW EXECUTE FUNCTION axm_block_trash_subscription();

-- deferred cleanup
CREATE OR REPLACE FUNCTION axm_block_cleanup()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM 1 FROM subscribers WHERE id = NEW.id FOR UPDATE;
    PERFORM 1 FROM subscriber_lists WHERE subscriber_id = NEW.id ORDER BY list_id FOR UPDATE;
    PERFORM 1 FROM axm_deleted_list_subs WHERE subscriber_id = NEW.id ORDER BY list_id FOR UPDATE;
    UPDATE subscriber_lists SET axm_block_prev_status = status, axm_inactive_by_block = true, status = 'unsubscribed', updated_at = NOW()
        WHERE subscriber_id = NEW.id AND status != 'unsubscribed';
    UPDATE axm_deleted_list_subs SET axm_block_prev_status = status, axm_inactive_by_block = true, status = 'unsubscribed'
        WHERE subscriber_id = NEW.id AND status != 'unsubscribed';
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_unsubscribe_blocked_email ON subscribers;
DROP FUNCTION IF EXISTS axm_unsubscribe_blocked_email();
DROP TRIGGER IF EXISTS axm_block_cleanup_ins ON subscribers;
DROP TRIGGER IF EXISTS axm_block_cleanup_upd ON subscribers;
CREATE CONSTRAINT TRIGGER axm_block_cleanup_ins AFTER INSERT ON subscribers
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.status = 'blocklisted') EXECUTE FUNCTION axm_block_cleanup();
CREATE CONSTRAINT TRIGGER axm_block_cleanup_upd AFTER UPDATE OF status, email ON subscribers
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.status = 'blocklisted' AND OLD.status != 'blocklisted') EXECUTE FUNCTION axm_block_cleanup();

-- propagation
CREATE OR REPLACE FUNCTION axm_propagate_draw_unsub()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    d RECORD;
BEGIN
    IF current_setting('axm.restore_list', true) = NEW.list_id::text THEN RETURN NULL; END IF;
    IF TG_OP = 'UPDATE' AND OLD.status = 'unsubscribed' AND NOT OLD.axm_inactive_by_block THEN RETURN NULL; END IF;
    IF NOT EXISTS (SELECT 1 FROM axm_list_draws) THEN RETURN NULL; END IF;
    UPDATE subscriber_lists dl SET status = 'unsubscribed', axm_inactive_by_block = false, axm_block_prev_status = NULL, updated_at = NOW()
    FROM axm_list_draws dr JOIN lists sl ON sl.id = dr.source_list_id
    WHERE dr.list_id = dl.list_id AND dl.subscriber_id = NEW.subscriber_id
        AND (dl.status != 'unsubscribed' OR dl.axm_inactive_by_block) AND dr.list_id != NEW.list_id
        AND (
            (sl.axm_filter IS NULL AND sl.id = NEW.list_id)
            OR (sl.axm_filter IS NOT NULL AND NOT (
                EXISTS (
                    SELECT 1 FROM subscriber_lists bl JOIN lists l ON l.id = bl.list_id
                    WHERE bl.subscriber_id = NEW.subscriber_id AND l.axm_filter IS NULL
                        AND NOT EXISTS (SELECT 1 FROM axm_list_draws xd WHERE xd.list_id = l.id)
                        AND (sl.axm_filter->'base'->>'type' = 'all' OR
                            (sl.axm_filter->'base'->>'type' = 'lists' AND
                                COALESCE(sl.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
                        AND CASE WHEN l.optin = 'double'
                            THEN (CASE WHEN bl.axm_inactive_by_block THEN bl.axm_block_prev_status ELSE bl.status END) = 'confirmed'
                            ELSE (CASE WHEN bl.axm_inactive_by_block THEN bl.axm_block_prev_status ELSE bl.status END) != 'unsubscribed' END
                )
                AND NOT EXISTS (
                    SELECT 1 FROM subscriber_lists ex WHERE ex.subscriber_id = NEW.subscriber_id
                        AND ex.list_id = sl.id AND ex.status = 'unsubscribed' AND NOT ex.axm_inactive_by_block
                )
            ))
        );
    FOR d IN SELECT dr.source_list_id, sl.axm_filter FROM axm_list_draws dr
        JOIN lists sl ON sl.id = dr.source_list_id WHERE dr.list_id = NEW.list_id
    LOOP
        IF d.axm_filter IS NULL THEN
            UPDATE subscriber_lists SET status = 'unsubscribed', axm_inactive_by_block = false, axm_block_prev_status = NULL, updated_at = NOW()
            WHERE list_id = d.source_list_id AND subscriber_id = NEW.subscriber_id AND (status != 'unsubscribed' OR axm_inactive_by_block);
        ELSE
            INSERT INTO subscriber_lists (subscriber_id, list_id, status)
            VALUES (NEW.subscriber_id, d.source_list_id, 'unsubscribed')
            ON CONFLICT (subscriber_id, list_id) DO UPDATE SET status = 'unsubscribed', axm_inactive_by_block = false, axm_block_prev_status = NULL, updated_at = NOW()
            WHERE subscriber_lists.status != 'unsubscribed' OR subscriber_lists.axm_inactive_by_block;
            UPDATE subscriber_lists SET status = 'unsubscribed', axm_inactive_by_block = false, axm_block_prev_status = NULL, updated_at = NOW()
            WHERE subscriber_id = NEW.subscriber_id AND (status != 'unsubscribed' OR axm_inactive_by_block) AND list_id IN (
                SELECT l.id FROM lists l WHERE l.axm_filter IS NULL
                    AND (d.axm_filter->'base'->>'type' = 'all' OR
                        (d.axm_filter->'base'->>'type' = 'lists' AND
                            COALESCE(d.axm_filter->'base'->'lists', '[]'::JSONB) @> to_jsonb(l.id)))
            );
        END IF;
    END LOOP;
    RETURN NULL;
END;
$$;
DROP TRIGGER IF EXISTS axm_propagate_draw_unsub ON subscriber_lists;
CREATE TRIGGER axm_propagate_draw_unsub AFTER INSERT OR UPDATE OF status, axm_inactive_by_block ON subscriber_lists
    FOR EACH ROW WHEN (NEW.status = 'unsubscribed' AND NOT NEW.axm_inactive_by_block) EXECUTE FUNCTION axm_propagate_draw_unsub();

-- Existing rows of blocked people: end the active ones, keep the status they had.
UPDATE subscriber_lists SET axm_block_prev_status = status, axm_inactive_by_block = true, status = 'unsubscribed', updated_at = NOW()
    WHERE status != 'unsubscribed' AND subscriber_id IN (SELECT id FROM subscribers WHERE status = 'blocklisted');
UPDATE axm_deleted_list_subs SET axm_block_prev_status = status, axm_inactive_by_block = true, status = 'unsubscribed'
    WHERE status != 'unsubscribed' AND subscriber_id IN (SELECT id FROM subscribers WHERE status = 'blocklisted');

ALTER TABLE subscriber_lists DROP CONSTRAINT IF EXISTS axm_inactive_by_block_unsub;
ALTER TABLE subscriber_lists ADD CONSTRAINT axm_inactive_by_block_unsub CHECK (
    (axm_inactive_by_block AND status = 'unsubscribed' AND axm_block_prev_status IS NOT NULL)
    OR (NOT axm_inactive_by_block AND axm_block_prev_status IS NULL)) NOT VALID;
ALTER TABLE axm_deleted_list_subs DROP CONSTRAINT IF EXISTS axm_inactive_by_block_unsub;
ALTER TABLE axm_deleted_list_subs ADD CONSTRAINT axm_inactive_by_block_unsub CHECK (
    (axm_inactive_by_block AND status = 'unsubscribed' AND axm_block_prev_status IS NOT NULL)
    OR (NOT axm_inactive_by_block AND axm_block_prev_status IS NULL)) NOT VALID;
ALTER TABLE subscriber_lists VALIDATE CONSTRAINT axm_inactive_by_block_unsub;
ALTER TABLE axm_deleted_list_subs VALIDATE CONSTRAINT axm_inactive_by_block_unsub;

INSERT INTO settings (key, value) VALUES ('axm.block_state_since', to_jsonb(to_char(NOW() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')))
    ON CONFLICT DO NOTHING;
-- End of AXM block state.
