DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'platform.campaign.%');
DELETE FROM permissions WHERE code LIKE 'platform.campaign.%';
DROP TABLE IF EXISTS marketing_campaigns;
