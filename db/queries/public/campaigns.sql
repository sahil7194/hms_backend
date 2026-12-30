-- name: ListCampaigns :many
-- Newest first. status is worked out from the dates, the pause switch and today. id and slug pick a single campaign.
WITH c AS (
    SELECT mc.*, COALESCE(l.leads, 0) AS leads,
           CAST(CASE
             WHEN mc.ends_on < sqlc.arg('today') THEN 'ended'
             WHEN mc.is_paused THEN 'paused'
             WHEN mc.starts_on > sqlc.arg('today') THEN 'scheduled'
             ELSE 'active'
           END AS TEXT) AS status
    FROM marketing_campaigns mc
    LEFT JOIN (SELECT campaign_id, COUNT(*) AS leads FROM website_leads GROUP BY campaign_id) l ON l.campaign_id = mc.id
)
SELECT * FROM c
WHERE (CAST(sqlc.narg('id') AS BIGINT) IS NULL OR c.id = sqlc.narg('id'))
  AND (CAST(sqlc.narg('slug') AS TEXT) IS NULL OR c.slug = sqlc.narg('slug'))
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR c.status = sqlc.narg('status'))
  AND (CAST(sqlc.narg('utm_source') AS TEXT) IS NULL OR c.utm_source = sqlc.narg('utm_source'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL OR LOWER(c.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR c.slug LIKE '%' || LOWER(sqlc.narg('search')) || '%')
ORDER BY c.id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountCampaigns :one
WITH c AS (
    SELECT mc.*, COALESCE(l.leads, 0) AS leads,
           CAST(CASE
             WHEN mc.ends_on < sqlc.arg('today') THEN 'ended'
             WHEN mc.is_paused THEN 'paused'
             WHEN mc.starts_on > sqlc.arg('today') THEN 'scheduled'
             ELSE 'active'
           END AS TEXT) AS status
    FROM marketing_campaigns mc
    LEFT JOIN (SELECT campaign_id, COUNT(*) AS leads FROM website_leads GROUP BY campaign_id) l ON l.campaign_id = mc.id
)
SELECT COUNT(*) FROM c
WHERE true
  AND (CAST(sqlc.narg('status') AS TEXT) IS NULL OR c.status = sqlc.narg('status'))
  AND (CAST(sqlc.narg('utm_source') AS TEXT) IS NULL OR c.utm_source = sqlc.narg('utm_source'))
  AND (CAST(sqlc.narg('search') AS TEXT) IS NULL OR LOWER(c.name) LIKE '%' || LOWER(sqlc.narg('search')) || '%'
       OR c.slug LIKE '%' || LOWER(sqlc.narg('search')) || '%');

-- name: SumCampaigns :one
-- Totals over every campaign. active: running today and not paused.
SELECT COUNT(CASE WHEN NOT is_paused AND starts_on <= sqlc.arg('today') AND (ends_on IS NULL OR ends_on >= sqlc.arg('today')) THEN 1 END) AS active,
       CAST(COALESCE(SUM(visits), 0) AS BIGINT) AS visits,
       (SELECT COUNT(*) FROM website_leads WHERE campaign_id IS NOT NULL) AS leads
FROM marketing_campaigns;

-- name: ListCampaignSources :many
SELECT DISTINCT utm_source FROM marketing_campaigns ORDER BY utm_source;

-- name: ListCampaignOptions :many
-- Every campaign, for the pickers on the leads pages.
SELECT id, slug, name FROM marketing_campaigns ORDER BY id DESC;

-- name: CreateCampaign :one
INSERT INTO marketing_campaigns (name, slug, landing_path, utm_source, utm_medium, utm_campaign, utm_term, utm_content,
                                 starts_on, ends_on, created_at, updated_at)
VALUES (sqlc.arg('name'), sqlc.arg('slug'), sqlc.arg('landing_path'), sqlc.arg('utm_source'), sqlc.arg('utm_medium'),
        sqlc.narg('utm_campaign'), sqlc.narg('utm_term'), sqlc.narg('utm_content'), sqlc.arg('starts_on'), sqlc.narg('ends_on'),
        sqlc.arg('now'), sqlc.arg('now'))
RETURNING id;

-- name: UpdateCampaign :exec
UPDATE marketing_campaigns
SET name = sqlc.arg('name'), landing_path = sqlc.arg('landing_path'), utm_source = sqlc.arg('utm_source'),
    utm_medium = sqlc.arg('utm_medium'), utm_campaign = sqlc.narg('utm_campaign'), utm_term = sqlc.narg('utm_term'),
    utm_content = sqlc.narg('utm_content'), starts_on = sqlc.arg('starts_on'), ends_on = sqlc.narg('ends_on'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: SetCampaignPaused :execrows
UPDATE marketing_campaigns SET is_paused = sqlc.arg('is_paused'), updated_at = sqlc.arg('now')
WHERE id = sqlc.arg('id');

-- name: CountCampaignVisit :exec
UPDATE marketing_campaigns SET visits = visits + 1 WHERE id = sqlc.arg('id');

-- name: FindCampaignBySlug :one
SELECT id FROM marketing_campaigns WHERE slug = sqlc.arg('slug');

-- name: FindCampaignByTags :one
-- The campaign a full link belongs to: its tags are all we get. The newest wins when two share them.
SELECT id FROM marketing_campaigns
WHERE utm_source = sqlc.arg('utm_source') AND COALESCE(utm_campaign, slug) = CAST(sqlc.arg('utm_campaign') AS TEXT)
  AND (CAST(sqlc.narg('utm_medium') AS TEXT) IS NULL OR utm_medium = sqlc.narg('utm_medium'))
  AND NOT is_paused
ORDER BY id DESC
LIMIT 1;
