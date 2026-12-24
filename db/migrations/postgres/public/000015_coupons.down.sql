DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code LIKE 'platform.coupon.%');
DELETE FROM permissions WHERE code LIKE 'platform.coupon.%';
DROP TABLE IF EXISTS coupon_redemptions;
ALTER TABLE invoices DROP COLUMN coupon_detail;
ALTER TABLE invoices DROP COLUMN coupon_code;
ALTER TABLE invoices DROP COLUMN discount_amount;
DROP TABLE IF EXISTS coupon_plans;
DROP TABLE IF EXISTS coupons;
DROP TYPE IF EXISTS coupon_discount_type;
