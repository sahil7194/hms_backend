-- SQLite mirror of postgres/public/000016_marketing_campaigns.up.sql (tests / local dev). Keep names identical.
-- Marketing links SSS staff share. <website>/c/<slug> opens landing_path with the utm tags added.
CREATE TABLE marketing_campaigns (
    id           INTEGER PRIMARY KEY,
    name         VARCHAR(100) NOT NULL,
    slug         VARCHAR(4)   NOT NULL,  -- lower case, 2-4 letters or digits; cannot change after create
    landing_path VARCHAR(100) NOT NULL,  -- page of the website: '/', '/pricing'
    utm_source   VARCHAR(60)  NOT NULL,
    utm_medium   VARCHAR(60)  NOT NULL,
    utm_campaign VARCHAR(60),            -- null = the slug
    utm_term     VARCHAR(60),
    utm_content  VARCHAR(60),
    starts_on    DATE         NOT NULL,
    ends_on      DATE,                   -- null = no end date
    is_paused    BOOLEAN      NOT NULL DEFAULT 0,
    visits       INTEGER       NOT NULL DEFAULT 0,  -- times the short link was opened while active
    created_at   TIMESTAMP  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT marketing_campaigns_slug_key UNIQUE (slug),
    CONSTRAINT marketing_campaigns_slug_check CHECK (LENGTH(slug) >= 2 AND slug = LOWER(slug)),
    CONSTRAINT marketing_campaigns_ends_on_check CHECK (ends_on IS NULL OR ends_on >= starts_on)
);

-- Databases seeded before campaigns existed: whoever may do something with platform users may do the
-- same with campaigns (the roles cmd/seed gives them to). On a new database cmd/seed does it all.
INSERT INTO permissions (code, module, scope, description)
SELECT REPLACE(code, 'platform.user.', 'platform.campaign.'), 'campaign', scope, REPLACE(description, 'users', 'campaigns')
FROM permissions WHERE code IN ('platform.user.view', 'platform.user.create', 'platform.user.update')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, n.id
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id AND p.code IN ('platform.user.view', 'platform.user.create', 'platform.user.update')
JOIN permissions n ON n.code = REPLACE(p.code, 'platform.user.', 'platform.campaign.')
WHERE true
ON CONFLICT (role_id, permission_id) DO NOTHING;
