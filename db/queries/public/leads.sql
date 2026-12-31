-- name: ListLeads :many
-- Newest first. id picks a single lead. phone is the digits of the search text.
SELECT l.*, c.slug AS campaign_slug, c.name AS campaign_name
FROM website_leads l
LEFT JOIN marketing_campaigns c ON c.id = l.campaign_id
WHERE (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR l.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(l.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('topic') AS TEXT) IS NULL OR l.topic = sqlc.narg('topic'))
  AND (CAST(sqlc.narg('campaign') AS TEXT) IS NULL OR c.slug = sqlc.narg('campaign'))
  AND (NOT CAST(sqlc.arg('no_campaign') AS BOOLEAN) OR l.campaign_id IS NULL)
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL OR LOWER(l.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(l.organisation) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(l.email) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR (CAST(sqlc.narg('phone') AS TEXT) IS NOT NULL AND l.phone LIKE '%' || sqlc.narg('phone') || '%'))
ORDER BY l.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountLeads :one
SELECT COUNT(*)
FROM website_leads l
LEFT JOIN marketing_campaigns c ON c.id = l.campaign_id
WHERE true
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR CAST(l.status AS TEXT) = sqlc.narg('status'))
  AND (CAST(sqlc.narg('topic') AS TEXT) IS NULL OR l.topic = sqlc.narg('topic'))
  AND (CAST(sqlc.narg('campaign') AS TEXT) IS NULL OR c.slug = sqlc.narg('campaign'))
  AND (NOT CAST(sqlc.arg('no_campaign') AS BOOLEAN) OR l.campaign_id IS NULL)
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL OR LOWER(l.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(l.organisation) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR LOWER(l.email) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR (CAST(sqlc.narg('phone') AS TEXT) IS NOT NULL AND l.phone LIKE '%' || sqlc.narg('phone') || '%'));

-- name: SumLeads :one
-- Totals over every lead, for the cards.
SELECT COUNT(CASE WHEN status = 'new' THEN 1 END) AS new,
       COUNT(CASE WHEN status = 'contacted' THEN 1 END) AS contacted,
       COUNT(CASE WHEN status = 'closed' THEN 1 END) AS closed,
       COUNT(CASE WHEN created_at >= sqlc.arg('since') THEN 1 END) AS recent
FROM website_leads;

-- name: CreateLead :one
INSERT INTO website_leads (name, organisation, email, phone, role, topic, message, campaign_id, utm_source,
                           plan, plan_users, metadata, created_at, updated_at)
VALUES (sqlc.arg('name'), sqlc.arg('organisation'), sqlc.arg('email'), sqlc.arg('phone'), sqlc.arg('role'), sqlc.arg('topic'),
        sqlc.arg('message'), sqlc.narg('campaign_id'), sqlc.narg('utm_source'),
        sqlc.narg('plan'), sqlc.narg('plan_users'), sqlc.narg('metadata'), sqlc.arg('now'), sqlc.arg('now'))
RETURNING id;

-- name: SetLeadStatus :execrows
UPDATE website_leads
SET status = sqlc.arg('status'), contacted_at = sqlc.narg('contacted_at'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: SetLeadCampaign :execrows
UPDATE website_leads
SET campaign_id = sqlc.narg('campaign_id'), utm_source = sqlc.narg('utm_source'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');
