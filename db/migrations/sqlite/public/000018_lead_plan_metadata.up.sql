-- SQLite mirror of postgres/public/000018_lead_plan_metadata.up.sql (tests / local dev). Keep names identical.
ALTER TABLE website_leads ADD COLUMN plan VARCHAR(30);
ALTER TABLE website_leads ADD COLUMN plan_users INTEGER;
ALTER TABLE website_leads ADD COLUMN metadata TEXT CHECK (metadata IS NULL OR json_valid(metadata));
