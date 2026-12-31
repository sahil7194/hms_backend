-- What the visitor picked on the website's pricing page, and everything their campaign link carried.
ALTER TABLE website_leads ADD COLUMN plan VARCHAR(30);        -- the website's plan: 'clinic'; null = none picked
ALTER TABLE website_leads ADD COLUMN plan_users INTEGER;      -- users picked with it
ALTER TABLE website_leads ADD COLUMN metadata JSONB;          -- {"utm_source": "web", "landing_page": "/pricing"}; null = no campaign link
