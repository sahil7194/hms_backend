-- SQLite mirror of postgres/public/000017_website_leads.up.sql (tests / local dev). Keep names identical.
-- Messages sent from the website's Contact us page.
CREATE TABLE website_leads (
    id           INTEGER PRIMARY KEY,
    name         VARCHAR(150) NOT NULL,
    organisation VARCHAR(200) NOT NULL,
    email        VARCHAR(255) NOT NULL,
    phone        VARCHAR(20)  NOT NULL,  -- E.164
    role         VARCHAR(60)  NOT NULL,  -- as shown on the form: 'Doctor'
    topic        VARCHAR(60)  NOT NULL,  -- as shown on the form: 'Pricing'
    message      TEXT         NOT NULL,
    status       TEXT         NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'contacted', 'closed')),
    campaign_id  INTEGER REFERENCES marketing_campaigns (id),  -- null = came without a campaign link
    utm_source   VARCHAR(60),
    contacted_at TIMESTAMP,
    created_at   TIMESTAMP  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP  NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX website_leads_created_at_idx ON website_leads (created_at);
CREATE INDEX website_leads_campaign_id_idx ON website_leads (campaign_id);

-- Databases seeded before leads existed: whoever may do something with platform users may do the
-- same with leads (the roles cmd/seed gives them to). On a new database cmd/seed does it all.
INSERT INTO permissions (code, module, scope, description)
SELECT REPLACE(code, 'platform.user.', 'platform.lead.'), 'lead', scope, REPLACE(description, 'users', 'leads')
FROM permissions WHERE code IN ('platform.user.view', 'platform.user.update')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, n.id
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id AND p.code IN ('platform.user.view', 'platform.user.update')
JOIN permissions n ON n.code = REPLACE(p.code, 'platform.user.', 'platform.lead.')
WHERE true
ON CONFLICT (role_id, permission_id) DO NOTHING;
