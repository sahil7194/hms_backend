DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'platform.lead.%');
DELETE FROM permissions WHERE code LIKE 'platform.lead.%';
DROP TABLE IF EXISTS website_leads;
DROP TYPE IF EXISTS website_lead_status;
