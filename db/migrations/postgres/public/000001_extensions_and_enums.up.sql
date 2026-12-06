-- Extensions are database-wide; created once here, used by public and clinic schemas.
CREATE EXTENSION IF NOT EXISTS btree_gist; -- clinic_subscriptions: one active plan per clinic (EXCLUDE)
CREATE EXTENSION IF NOT EXISTS pg_trgm;    -- clinic.patients: name search (trigram index)

-- Enums live in public: one definition shared by every clinic schema.
CREATE TYPE permission_scope    AS ENUM ('platform', 'clinic');
CREATE TYPE org_type            AS ENUM ('clinic', 'small_hospital');
CREATE TYPE clinic_status       AS ENUM ('provisioning', 'active', 'suspended', 'closed');
CREATE TYPE subscription_status AS ENUM ('trial', 'active', 'expired', 'cancelled');
CREATE TYPE invoice_status      AS ENUM ('draft', 'issued', 'partially_paid', 'paid', 'void');
CREATE TYPE payment_mode        AS ENUM ('cash', 'upi', 'card', 'net_banking', 'cheque', 'bank_transfer');
CREATE TYPE payment_status      AS ENUM ('pending', 'success', 'failed', 'refunded');

-- Used by clinic schema tables.
CREATE TYPE gender              AS ENUM ('male', 'female', 'other');
CREATE TYPE appointment_type    AS ENUM ('new_visit', 'follow_up');
CREATE TYPE appointment_source  AS ENUM ('walk_in', 'phone', 'online');
CREATE TYPE appointment_status  AS ENUM ('booked', 'checked_in', 'in_consultation', 'completed', 'cancelled', 'no_show');
CREATE TYPE queue_status        AS ENUM ('waiting', 'called', 'in_consultation', 'completed', 'skipped', 'cancelled');
CREATE TYPE consultation_status AS ENUM ('draft', 'completed', 'cancelled');
