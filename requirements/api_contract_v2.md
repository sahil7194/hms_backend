# Clinic SaaS – API Contract v2

Built on `schema_v2.dbml`. Request/response shapes follow the existing login / user contract
(snake_case, `{success, message, data}` envelope, `DD-MM-YYYY` dates, nested `{id, name}` for references).

The document is split the same way as the schema:

| Part | Schema | Modules | Used by |
|---|---|---|---|
| **A. Auth & access** | `public` (shared) | A1 Auth · A2 Users · A3 Roles & permissions | platform (SSS) **and** clinic users |
| **B. Public / platform** | `public` | B1 Clinics · B2 Subscription plans · B3 Clinic subscriptions · B4 Invoices · B5 Payments | SSS users (+ a few read-only `/clinic/*` views for clinic users) |
| **C. Clinic (per tenant)** | `clinic_<id>` | C1 Settings · C2 Doctors · C3 Patients · C4 Appointments · C5 Queue · C6 Consultations · C7 Medicines | clinic users only |
| **D. Appendix** | – | D1 Enums · D2 Permission codes · D3 Table → API coverage · D4 Changes vs old contract | |

---

## 0. Conventions

### 0.1 Base URL & scoping

Base URL: `/api/v1`

| Part | Path prefix | Who may call | DB `search_path` |
|---|---|---|---|
| A. Auth & access | `/auth/*` | anyone (login) / any logged-in user | `public` |
| A. Auth & access | `/users`, `/roles`, `/permissions` | clinic users – rows filtered by token `clinic_id` | `public` |
| A. Auth & access | `/platform/users`, `/platform/roles` | SSS users (`clinic_id = null`) | `public` |
| B. Public / platform | `/platform/*` | SSS users only | `public` |
| B. Public / platform | `/clinic/profile`, `/clinic/subscription(s)`, `/clinic/invoices*`, `/subscription-plans` | clinic users – own clinic's public rows | `public` |
| C. Clinic | everything else (`/clinic/settings`, `/doctors`, `/patients`, `/appointments`, `/queue`, `/consultations`, `/medicines`, `/doctor-leaves`) | clinic users only | `<clinics.schema_name>, public` |
| – | `/webhooks/*` | payment gateway (signature, no JWT) | `public` |

The clinic is **never** sent by the client. It comes from `clinic_id` inside the JWT; the server maps it
to `schema_name`. An SSS user calling a Part C endpoint, or a clinic user calling `/platform/*`, gets `403`.
For Part C a clinic whose `status != active` gets `403 CLINIC_SUSPENDED`; one with no valid subscription
gets `402 SUBSCRIPTION_EXPIRED`.

Header on every call except login / forgot / reset / refresh / webhooks:

```
Authorization: Bearer <access_token>
```

### 0.2 Response envelope

Success:

```json
{
  "success": true,
  "message": "patient created",
  "data": { }
}
```

List (paginated):

```json
{
  "success": true,
  "message": "patients fetched",
  "data": [ ],
  "meta": { "page": 1, "per_page": 20, "total": 134, "total_pages": 7 }
}
```

Error:

```json
{
  "success": false,
  "message": "validation failed",
  "error_code": "VALIDATION_ERROR",
  "errors": {
    "email": ["email already exists"],
    "date_of_birth": ["must be in DD-MM-YYYY format"]
  }
}
```

| HTTP | error_code | When |
|---|---|---|
| 400 | `BAD_REQUEST` | malformed JSON |
| 401 | `UNAUTHENTICATED` / `TOKEN_EXPIRED` / `INVALID_CREDENTIALS` | no / bad / expired token, wrong login |
| 402 | `SUBSCRIPTION_EXPIRED` | clinic has no active plan |
| 403 | `FORBIDDEN` / `CLINIC_SUSPENDED` | missing permission / clinic not active |
| 404 | `NOT_FOUND` | record missing or soft-deleted |
| 409 | `CONFLICT` / `SLOT_TAKEN` / `PLAN_LIMIT_REACHED` | unique clash, slot clash, max doctors/users |
| 422 | `VALIDATION_ERROR` | field validation |
| 500 | `SERVER_ERROR` | |

### 0.3 Formats

| Type | Format | Example |
|---|---|---|
| date | `DD-MM-YYYY` | `"30-08-1999"` |
| time | `HH:mm` (24h) | `"09:30"` |
| timestamp | `YYYY-MM-DDTHH:mm:ss` in clinic timezone (platform: `Asia/Kolkata`) | `"2026-12-05T19:24:31"` |
| money | number, 2 decimals, INR | `500.00` |
| phone | string, E.164 | `"+919812345678"` |
| id | integer | `123` |
| enum | lower snake_case string – see §D1 | `"in_consultation"` |

### 0.4 List query params (all list endpoints)

| Param | Default | Notes |
|---|---|---|
| `page` | 1 | |
| `per_page` | 20 | max 100 |
| `search` | – | endpoint-specific fields |
| `sort` | `-created_at` | field name, `-` prefix = desc |
| `is_active` | – | `true` / `false` where the table has it |

### 0.5 CRUD pattern

| Action | Method | Path | Body |
|---|---|---|---|
| list | GET | `/resource` | – |
| detail | GET | `/resource/{id}` | – |
| create | POST | `/resource` | full object |
| update | PUT | `/resource/{id}` | same body as create (password optional) |
| delete | DELETE | `/resource/{id}` | – (soft delete, sets `deleted_at`) |

Read-only fields never accepted in a body: `id`, `created_at`, `updated_at`, `deleted_at`,
`created_by`, `updated_by`. Audit columns are filled from the token.

Each endpoint lists the permission it needs (`perm:`). Codes are listed in §D2.

---

# Part A — Auth & access (public schema, shared)

Tables: `users`, `user_sessions`, `password_resets`, `permissions`, `roles`, `role_permissions`, `user_roles`.
All live in `public` and serve **both** SSS and clinic users. The same request/response shapes are used on
the clinic paths (`/users`, `/roles`) and the platform paths (`/platform/users`, `/platform/roles`);
only the scope differs (token `clinic_id` vs `null`).

---

## A1. Auth – `/api/v1/auth`

### A1.1 Login – `POST /auth/login`

Login with email **or** phone.

```json
{
  "login": "admin@example.com",
  "password": "test@123"
}
```

`login` accepts an email (case-insensitive) or a phone number in E.164.

Response `200`:

```json
{
  "success": true,
  "message": "login successful",
  "data": {
    "access_token": "eyJhbGciOiJk...",
    "refresh_token": "d2f1c9e0b7...",
    "token_type": "Bearer",
    "expires_in": 28800,
    "user": {
      "id": 1,
      "name": "Admin User",
      "email": "admin@example.com",
      "phone_number": "+919000000001",
      "is_active": true,
      "last_login_at": "2026-12-06T10:12:44",
      "created_at": "2026-12-05T19:24:31",
      "updated_at": "2026-12-05T19:24:31",
      "clinic": {
        "id": 3,
        "name": "Sunrise Clinic",
        "slug": "sunrise",
        "timezone": "Asia/Kolkata",
        "status": "active"
      },
      "roles": [
        { "id": 11, "code": "clinic_admin", "name": "Clinic Admin" },
        { "id": 12, "code": "doctor", "name": "Doctor" }
      ],
      "permissions": ["patient.create", "patient.view", "queue.call_next"],
      "doctor_id": 4
    }
  }
}
```

- `clinic` is `null` for SSS platform users.
- `doctor_id` is the `clinic.doctors.id` linked to this user, `null` if not a doctor.
- Errors: `401 INVALID_CREDENTIALS`, `403 USER_INACTIVE`, `403 CLINIC_SUSPENDED`.
- Side effects: creates a `user_sessions` row, sets `users.last_login_at`.

### A1.2 Refresh token – `POST /auth/refresh`

```json
{ "refresh_token": "d2f1c9e0b7..." }
```

Response `200`: same `data` as login minus `user` (new `access_token` + rotated `refresh_token`).
Old refresh token is revoked. Refused (`401`) if the session is revoked/expired or the user's
roles changed after the token was issued.

### A1.3 Logout – `POST /auth/logout`

```json
{ "refresh_token": "d2f1c9e0b7..." }
```

Response `200`: `{ "success": true, "message": "logged out", "data": null }`
(sets `user_sessions.revoked_at`).

### A1.4 Current user – `GET /auth/me`

Response `200`: `data` = the `user` object from login.

### A1.5 Forgot password – `POST /auth/forgot-password`

```json
{ "email": "test@user.com" }
```

Response `200` always (does not reveal whether the email exists):
`{ "success": true, "message": "if the email exists, a reset link has been sent", "data": null }`

### A1.6 Reset password – `POST /auth/reset-password`

```json
{
  "token": "fnejrje2323bujbf",
  "password": "test@123",
  "confirm_password": "test@123"
}
```

Response `200`: `{ "success": true, "message": "password reset successful", "data": null }`
Errors: `422` token invalid / expired / used, passwords don't match. Revokes all sessions of the user.

### A1.7 Change password – `POST /auth/change-password`

```json
{
  "current_password": "old@123",
  "password": "new@123",
  "confirm_password": "new@123"
}
```

### A1.8 My sessions (devices) – `GET /auth/sessions`

Table: `user_sessions`. Active (not revoked, not expired) sessions of the caller.

```json
{
  "success": true,
  "message": "sessions fetched",
  "data": [
    {
      "id": 55,
      "user_agent": "Mozilla/5.0 (Windows NT 10.0) Chrome/131",
      "ip_address": "103.21.44.10",
      "is_current": true,
      "created_at": "2026-12-06T09:00:12",
      "expires_at": "2026-12-13T09:00:12",
      "revoked_at": null
    }
  ]
}
```

### A1.9 Revoke a session – `DELETE /auth/sessions/{id}`

Logs out that device (sets `revoked_at`). Only the caller's own sessions.

### A1.10 Logout everywhere – `POST /auth/logout-all`

Revokes every session of the caller except the current one.

### A1.11 Validate reset token – `GET /auth/reset-password/{token}`

Table: `password_resets`. Lets the reset page check the link before showing the form.

```json
{ "success": true, "message": "token valid", "data": { "email": "te***@user.com", "expires_at": "2026-12-06T11:00:00" } }
```

`422` if the token is unknown, expired (`expires_at`) or already used (`used_at`).
Reset tokens expire after 30 minutes; only the hash is stored.

---

## A2. Users – `/api/v1/users` (clinic) and `/api/v1/platform/users` (SSS)

Same shapes on both paths. On `/users` the `clinic_id` is forced to the caller's clinic;
on `/platform/users` the SSS user may pass `clinic_id` (null = platform user).

perm: `user.view`, `user.create`, `user.update`, `user.delete` (platform: `platform.user.*`)

### A2.1 Create / update user – `POST /users`, `PUT /users/{id}`

```json
{
  "name": "Test User",
  "email": "test@user.com",
  "phone_number": "+911234567890",
  "password": "test@123",
  "is_active": true,
  "role_ids": [12, 13],
  "clinic_id": 3
}
```

| Field | Rules |
|---|---|
| `name` | required, max 150 |
| `email` | required, valid, unique (case-insensitive, ignoring deleted) |
| `phone_number` | optional, E.164, unique |
| `password` | required on create, optional on update, min 8 |
| `is_active` | optional, default `true` |
| `role_ids` | required, min 1; roles must belong to the same clinic (or platform roles for platform users) |
| `clinic_id` | `/platform/users` only |

Errors: `409 PLAN_LIMIT_REACHED` when the clinic is at `max_users`.

### A2.2 User object (list / detail)

`GET /users?search=&is_active=&role_id=`  (search: name, email, phone_number)

```json
{
  "id": 123,
  "name": "Test User",
  "email": "test@user.com",
  "phone_number": "+911234567890",
  "is_active": true,
  "last_login_at": "2026-12-06T09:00:12",
  "created_at": "2026-11-02T09:17:24",
  "updated_at": "2026-11-02T09:17:24",
  "clinic": { "id": 3, "name": "Sunrise Clinic" },
  "roles": [
    { "id": 12, "code": "doctor", "name": "Doctor" }
  ]
}
```

### A2.3 Activate / deactivate – `PATCH /users/{id}/status`

```json
{ "is_active": false }
```

Deactivating also revokes the user's sessions.

### A2.4 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/users` | `user.view` | list (§A2.2) |
| GET | `/users/{id}` | `user.view` | detail |
| POST | `/users` | `user.create` | §A2.1 |
| PUT | `/users/{id}` | `user.update` | §A2.1 |
| PATCH | `/users/{id}/status` | `user.update` | §A2.3 |
| DELETE | `/users/{id}` | `user.delete` | soft delete; also revokes sessions. A user cannot delete themself. If linked to a doctor, `doctors.user_id` is cleared |
| GET | `/users/{id}/roles` | `user.view` | §A2.5 |
| PUT | `/users/{id}/roles` | `user.update` | §A2.5 |
| GET | `/users/{id}/sessions` | `user.update` | §A2.6 |
| DELETE | `/users/{id}/sessions` | `user.update` | revoke all sessions (force logout) |
| POST | `/users/{id}/send-reset-link` | `user.update` | §A2.7 |

All of the above also exist under `/platform/users` with `platform.user.*` permissions.

### A2.5 User roles – `GET` / `PUT /users/{id}/roles`

Table: `user_roles`. `PUT` replaces the full set.

```json
{ "role_ids": [11, 12] }
```

Response:

```json
{
  "success": true,
  "message": "roles updated",
  "data": {
    "user_id": 123,
    "roles": [
      { "id": 11, "code": "clinic_admin", "name": "Clinic Admin", "assigned_at": "2026-12-06T10:00:00", "assigned_by": { "id": 1, "name": "Admin User" } },
      { "id": 12, "code": "doctor", "name": "Doctor", "assigned_at": "2026-12-06T10:00:00", "assigned_by": { "id": 1, "name": "Admin User" } }
    ]
  }
}
```

- `422` if a role belongs to another clinic (clinic user ↔ clinic roles, platform user ↔ platform roles).
- `422` if it would leave the clinic with no active `clinic_admin`.
- The user's existing tokens are refused at next refresh.

### A2.6 User sessions (admin) – `GET /users/{id}/sessions`

Same objects as §A1.8 (without `is_current`).

### A2.7 Send reset link (admin) – `POST /users/{id}/send-reset-link`

No body. Creates a `password_resets` row and emails the link.
`{ "success": true, "message": "reset link sent", "data": null }`

---

## A3. Roles & permissions

### A3.1 Permissions (read-only) – `GET /permissions`

Returns permissions for the caller's scope (`clinic` for clinic users, `platform` for SSS). Not paginated.

```json
{
  "success": true,
  "message": "permissions fetched",
  "data": [
    {
      "module": "patient",
      "permissions": [
        { "id": 1, "code": "patient.view",   "description": "View patients" },
        { "id": 2, "code": "patient.create", "description": "Register patients" }
      ]
    }
  ]
}
```

### A3.2 Roles – `/roles` (clinic), `/platform/roles` (SSS)

perm: `role.view`, `role.create`, `role.update`, `role.delete`

Create / update:

```json
{
  "code": "senior_nurse",
  "name": "Senior Nurse",
  "description": "Vitals + queue",
  "permission_ids": [1, 5, 9]
}
```

Response object:

```json
{
  "id": 21,
  "code": "senior_nurse",
  "name": "Senior Nurse",
  "description": "Vitals + queue",
  "is_system": false,
  "users_count": 2,
  "permissions": [
    { "id": 1, "code": "patient.view" }
  ],
  "created_at": "2026-12-01T10:00:00",
  "updated_at": "2026-12-01T10:00:00"
}
```

- `is_system = true` roles: `code` and `name` cannot change, cannot be deleted (`403`); permissions may be edited.
- Deleting a role assigned to users → `409 CONFLICT`.
- Editing a role invalidates tokens of its users at next refresh.

### A3.3 Role permissions – `GET` / `PUT /roles/{id}/permissions`

Table: `role_permissions`. `PUT` replaces the full set.

```json
{ "permission_ids": [1, 2, 5, 9] }
```

Response:

```json
{
  "success": true,
  "message": "role permissions updated",
  "data": {
    "role": { "id": 21, "code": "senior_nurse", "name": "Senior Nurse" },
    "permissions": [
      { "id": 1, "code": "patient.view", "module": "patient", "granted_at": "2026-12-06T10:00:00" }
    ]
  }
}
```

`422` if a permission's `scope` does not match the role (platform permission on a clinic role, or the reverse).

### A3.4 Role endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/permissions` | `role.view` | §A3.1 (table `permissions`, read-only, seeded from code) |
| GET | `/roles?search=&is_system=` | `role.view` | list, each with `users_count` |
| GET | `/roles/{id}` | `role.view` | detail with `permissions` |
| POST | `/roles` | `role.create` | §A3.2 |
| PUT | `/roles/{id}` | `role.update` | §A3.2 |
| DELETE | `/roles/{id}` | `role.delete` | soft delete; `403` if `is_system`, `409` if assigned |
| GET | `/roles/{id}/permissions` | `role.view` | §A3.3 |
| PUT | `/roles/{id}/permissions` | `role.update` | §A3.3 |
| GET | `/roles/{id}/users` | `role.view` | users holding this role (user objects §A2.2) |

Same set under `/platform/roles` with `platform.role.*`.

---

# Part B — Public schema (platform / SSS)

Tables: `clinics`, `subscription_plans`, `clinic_subscriptions`, `invoices`, `payments`.
Managed by SSS under `/platform/*`. Rows marked *clinic-facing* let a clinic user read (or edit, for the
profile) **their own** clinic's public data; the server filters by token `clinic_id`.

---

## B1. Clinics – `/api/v1/platform/clinics`

### B1.1 Create clinic (onboarding) – `POST /platform/clinics`

```json
{
  "name": "Sunrise Clinic",
  "slug": "sunrise",
  "org_type": "clinic",
  "timezone": "Asia/Kolkata",
  "email": "contact@sunrise.in",
  "phone_number": "+919812345678",
  "address": "12, MG Road",
  "city": "Pune",
  "state": "Maharashtra",
  "pin_code": "411001",
  "gstin": "27ABCDE1234F1Z5",
  "subscription_plan_id": 2,
  "coupon_code": "WELCOME20",
  "admin_user": {
    "name": "Dr. Mehta",
    "email": "mehta@sunrise.in",
    "phone_number": "+919800000001",
    "password": "test@123"
  }
}
```

Response `201`: clinic object with `status: "provisioning"`. Server creates the schema, seeds
default roles, settings and the first subscription, creates `admin_user` with role `clinic_admin`,
then sets `status: "active"`. `slug` and `schema_name` are never editable afterwards.

### B1.2 Update clinic – `PUT /platform/clinics/{id}`

Same body as create without `slug`, `subscription_plan_id`, `admin_user`.
Clinic admins can update their own profile via `GET /clinic/profile`, `PUT /clinic/profile`
(same body; perm `settings.update`).

### B1.3 Clinic object

`GET /platform/clinics?search=&status=&org_type=`

```json
{
  "id": 3,
  "name": "Sunrise Clinic",
  "slug": "sunrise",
  "org_type": "clinic",
  "status": "active",
  "timezone": "Asia/Kolkata",
  "email": "contact@sunrise.in",
  "phone_number": "+919812345678",
  "address": "12, MG Road",
  "city": "Pune",
  "state": "Maharashtra",
  "pin_code": "411001",
  "gstin": "27ABCDE1234F1Z5",
  "current_subscription": {
    "id": 9,
    "plan": { "id": 2, "code": "pro", "name": "Pro" },
    "status": "active",
    "valid_from": "01-12-2026",
    "valid_till": "30-11-2027"
  },
  "created_at": "2026-12-01T10:00:00",
  "updated_at": "2026-12-01T10:00:00"
}
```

`schema_name` is not exposed.

### B1.4 Change status – `PATCH /platform/clinics/{id}/status`

```json
{ "status": "suspended", "reason": "invoice overdue" }
```

Allowed: `active ↔ suspended`, any → `closed`.

### B1.5 Clinic endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/platform/clinics` | `platform.clinic.view` | list (§B1.3) |
| GET | `/platform/clinics/{id}` | `platform.clinic.view` | detail + `stats: { users, doctors, patients }` |
| POST | `/platform/clinics` | `platform.clinic.create` | §B1.1 |
| PUT | `/platform/clinics/{id}` | `platform.clinic.update` | §B1.2 |
| PATCH | `/platform/clinics/{id}/status` | `platform.clinic.update` | §B1.4 |
| POST | `/platform/clinics/{id}/retry-provisioning` | `platform.clinic.create` | only when `status = provisioning` and setup failed half-way; re-runs schema creation (idempotent) |
| DELETE | `/platform/clinics/{id}` | `platform.clinic.delete` | soft delete; clinic must be `closed` first. Schema is kept (not dropped) |
| GET | `/platform/clinics/{id}/users` | `platform.user.view` | staff of the clinic (§A2.2) |
| GET | `/clinic/profile` | `settings.view` | caller's own clinic (§B1.3) |
| PUT | `/clinic/profile` | `settings.update` | §B1.2 body; cannot change `status`, `slug`, `org_type` |

---

## B2. Subscription plans – `/api/v1/platform/subscription-plans`

### B2.1 Plan object / create / update

perm: `platform.plan.*`. `GET /subscription-plans` (active plans only) is also open to clinic admins.

```json
{
  "code": "pro",
  "name": "Pro",
  "description": "Up to 5 doctors",
  "price": 11999.00,
  "validity_months": 12,
  "max_doctors": 5,
  "max_users": 15,
  "features": { "online_booking": true, "sms_reminders": false },
  "is_active": true
}
```

Response adds `id`, `created_at`, `updated_at`. `code` cannot change after create.
`max_doctors` / `max_users`: `null` = unlimited.

### B2.2 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/platform/subscription-plans?is_active=` | `platform.plan.view` | list |
| GET | `/platform/subscription-plans/{id}` | `platform.plan.view` | detail + `clinics_count` |
| POST | `/platform/subscription-plans` | `platform.plan.create` | |
| PUT | `/platform/subscription-plans/{id}` | `platform.plan.update` | `code` immutable; price changes do not touch existing subscriptions (snapshot) |
| DELETE | `/platform/subscription-plans/{id}` | `platform.plan.delete` | soft delete; `409` if any clinic is on it – set `is_active: false` instead |
| GET | `/subscription-plans` | `billing.view` | *clinic-facing*: active plans only |

---

## B2a. Coupons – `/api/v1/platform/coupons`

SSS staff enter a code when they assign or renew a plan (§B3.1) or onboard a clinic (§B1.1). A clinic can enter one at checkout, on its own unpaid invoice (§B4.4).

### B2a.1 Coupon object / create / update

```json
{
  "code": "WELCOME20",
  "description": "First year for new clinics",
  "discount_type": "percent",
  "discount_value": 20,
  "max_discount": 3000.00,
  "valid_from": "01-12-2026",
  "valid_till": "31-03-2027",
  "max_uses": 100,
  "max_uses_per_clinic": 1,
  "plan_ids": [1, 2],
  "is_active": true
}
```

- `code`: 3–30 letters and digits, stored in upper case; cannot change after create.
- `discount_type`: `percent` (`discount_value` up to 100) or `flat` (rupees). `max_discount` only with `percent`.
- `null` = no maximum / no end date / no limit. `plan_ids: []` = every plan. PUT replaces the whole object (`is_active` is kept when left out).
- Response adds `id`, `plans: [{ id, code, name }]` (instead of `plan_ids`), `used_count`, `status`, `created_at`, `updated_at`.
- `status` (first that applies): `inactive`, `expired`, `used_up`, `scheduled`, `active`.

### B2a.2 Rules

- Plan prices include GST: the discount comes off the plan price and GST is worked out on the rest. The total never goes below 0; an invoice for 0 is `paid` at once.
- One coupon per invoice. The subscription keeps the plan price.
- A code that cannot be used is a `422` on `coupon_code` with the reason. It is checked again, under a lock, when the subscription is saved.
- Voiding the invoice gives the use back; cancelling the subscription does not. Changing a coupon never changes an invoice.

### B2a.3 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/platform/coupons?status=&search=` | `platform.coupon.view` | newest first; search in code and description |
| GET | `/platform/coupons/counts?search=` | `platform.coupon.view` | `{ "all": 9, "active": 4, "scheduled": 1, "used_up": 1, "expired": 1, "inactive": 2 }` |
| GET | `/platform/coupons/{id}` | `platform.coupon.view` | |
| POST | `/platform/coupons` | `platform.coupon.create` | |
| PUT | `/platform/coupons/{id}` | `platform.coupon.update` | |
| DELETE | `/platform/coupons/{id}` | `platform.coupon.delete` | `409` once it has been used – set `is_active: false` instead |
| POST | `/platform/coupons/preview` | `platform.subscription.manage` or `platform.clinic.create` | body `{ "coupon_code", "subscription_plan_id", "clinic_id" }` (`clinic_id` optional); returns `code`, `detail`, `plan_price`, `discount_amount`, `subtotal`, `tax_amount`, `total_amount`; saves nothing |

---

## B3. Clinic subscriptions – `/api/v1/platform/subscriptions`

### B3.1 Subscription object / assign / renew / cancel

`GET /platform/clinics/{clinic_id}/subscriptions` — history
`GET /clinic/subscription` — clinic's own current plan (perm `billing.view`)

Assign / renew – `POST /platform/clinics/{clinic_id}/subscriptions`:

```json
{
  "subscription_plan_id": 2,
  "status": "active",
  "valid_from": "01-12-2026",
  "auto_renew": false,
  "coupon_code": "WELCOME20"
}
```

`coupon_code` is optional (§B2a). It discounts the invoice, not `price`.

`valid_till` is computed from `validity_months`. `price`, `max_doctors`, `max_users` are snapshotted
from the plan. An invoice is created automatically. Overlap with another `trial`/`active` subscription → `409`.

Cancel – `POST /platform/subscriptions/{id}/cancel` → `status: "cancelled"`, `cancelled_at` set.

Object:

```json
{
  "id": 9,
  "clinic": { "id": 3, "name": "Sunrise Clinic" },
  "plan": { "id": 2, "code": "pro", "name": "Pro" },
  "status": "active",
  "price": 11999.00,
  "max_doctors": 5,
  "max_users": 15,
  "valid_from": "01-12-2026",
  "valid_till": "30-11-2027",
  "auto_renew": false,
  "cancelled_at": null,
  "is_current": true,
  "created_at": "2026-12-01T10:00:00",
  "updated_at": "2026-12-01T10:00:00"
}
```

### B3.2 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/platform/subscriptions?clinic_id=&status=&plan_id=&expiring_in_days=` | `platform.subscription.manage` | all clinics |
| GET | `/platform/subscriptions/{id}` | `platform.subscription.manage` | detail with `invoices` |
| GET | `/platform/clinics/{clinic_id}/subscriptions` | `platform.subscription.manage` | history of one clinic |
| POST | `/platform/clinics/{clinic_id}/subscriptions` | `platform.subscription.manage` | assign / renew (§B3.1); creates an invoice; updates `clinics.current_subscription_id` |
| PATCH | `/platform/subscriptions/{id}` | `platform.subscription.manage` | `{ "auto_renew": true }` or `{ "valid_till": "31-12-2027" }` (extend) |
| POST | `/platform/subscriptions/{id}/cancel` | `platform.subscription.manage` | |
| GET | `/clinic/subscription` | `billing.view` | *clinic-facing*: current plan |
| GET | `/clinic/subscriptions` | `billing.view` | *clinic-facing*: history |

A nightly job moves `trial`/`active` rows past `valid_till` to `expired` and refreshes `current_subscription_id`.

---

## B4. Invoices – `/api/v1/platform/invoices`

### B4.1 Invoice object

`GET /platform/invoices?clinic_id=&status=&from=&to=` (SSS)
`GET /clinic/invoices` (clinic's own, perm `billing.view`)
`GET /platform/invoices/{id}`, `GET /clinic/invoices/{id}`
`POST /platform/invoices/{id}/void`
`GET /.../invoices/{id}/pdf` → `application/pdf`

```json
{
  "id": 41,
  "invoice_number": "INV-2026-000041",
  "clinic": { "id": 3, "name": "Sunrise Clinic" },
  "clinic_subscription_id": 9,
  "billing_name": "Sunrise Clinic",
  "billing_gstin": "27ABCDE1234F1Z5",
  "subtotal": 10168.64,
  "tax_amount": 1830.36,
  "total_amount": 11999.00,
  "discount_amount": 0.00,
  "coupon_code": null,
  "amount_paid": 5000.00,
  "balance": 6999.00,
  "currency": "INR",
  "status": "partially_paid",
  "issued_at": "2026-12-01T10:00:00",
  "due_date": "15-12-2026",
  "paid_at": null,
  "payments": [ ],
  "created_at": "2026-12-01T10:00:00",
  "updated_at": "2026-12-03T12:30:00"
}
```

With a coupon (§B2a) `discount_amount` is what it took off, GST included; `total_amount` is already reduced.
`line_items` then hold the plan price and the discount (negative), both including GST, and add up to `total_amount`.

### B4.2 Manual invoice – `POST /platform/invoices`

Normally created by §B3.1. Use this for a manual / corrected invoice.

```json
{
  "clinic_subscription_id": 9,
  "subtotal": 10168.64,
  "tax_amount": 1830.36,
  "due_date": "15-12-2026",
  "status": "draft"
}
```

`clinic_id`, `billing_name`, `billing_gstin` are copied from the clinic; `total_amount = subtotal + tax_amount`;
`invoice_number` is generated. `PUT /platform/invoices/{id}` (same body) only while `draft`.
`POST /platform/invoices/{id}/issue` → `status: "issued"`, sets `issued_at`.

### B4.3 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/platform/invoices?clinic_id=&status=&from=&to=` | `platform.invoice.view` | |
| GET | `/platform/invoices/{id}` | `platform.invoice.view` | with `payments` |
| POST | `/platform/invoices` | `platform.invoice.manage` | §B4.2 |
| PUT | `/platform/invoices/{id}` | `platform.invoice.manage` | `draft` only |
| POST | `/platform/invoices/{id}/issue` | `platform.invoice.manage` | `draft → issued` |
| POST | `/platform/invoices/{id}/void` | `platform.invoice.manage` | not if any successful payment |
| GET | `/platform/invoices/{id}/pdf` | `platform.invoice.view` | `application/pdf` |
| GET | `/clinic/invoices` | `billing.view` | *clinic-facing* |
| GET | `/clinic/invoices/{id}` | `billing.view` | *clinic-facing* |
| GET | `/clinic/invoices/{id}/pdf` | `billing.view` | *clinic-facing* |
| POST | `/clinic/invoices/{id}/coupon/preview` | `billing.view` | *clinic-facing*, §B4.4; saves nothing |
| POST | `/clinic/invoices/{id}/coupon` | `billing.view` | *clinic-facing*, §B4.4; returns the invoice |

Invoices are never deleted – use `void`.

### B4.4 Coupon at checkout – `POST /clinic/invoices/{id}/coupon`

Body `{ "coupon_code": "WELCOME20" }`. Only the clinic's own `issued` or `partially_paid` invoice without a coupon; anything else is `409`.
A code that cannot be used is a `422` on `coupon_code` (§B2a.2).

- The discount is worked out on the invoice total, but never takes off more than what is left after payments that succeeded or are `pending`.
- When nothing is left to pay the invoice becomes `paid` at once, with no payment row (a payment cannot be 0). While a payment is still `pending` it stays open until that payment succeeds.
- The coupon stays on the invoice; only voiding the invoice gives the use back.
- `/preview` returns `code`, `detail`, `discount_amount`, `subtotal`, `tax_amount`, `total_amount`, `to_pay`.

---

## B5. Payments – `/api/v1/platform/payments`

### B5.1 Payment object / record payment / webhook

Record manual payment – `POST /platform/invoices/{id}/payments`:

```json
{
  "amount": 5000.00,
  "payment_mode": "upi",
  "gateway_ref": "UTR123456789",
  "paid_at": "2026-12-03T12:30:00"
}
```

Gateway webhook – `POST /api/v1/webhooks/payments/{gateway}` (no JWT, signature-verified).
Same `(gateway, gateway_ref)` received twice → `200` with the existing payment, no duplicate.

Payment object:

```json
{
  "id": 77,
  "invoice_id": 41,
  "amount": 5000.00,
  "payment_mode": "upi",
  "payment_status": "success",
  "gateway": "manual",
  "gateway_ref": "UTR123456789",
  "paid_at": "2026-12-03T12:30:00",
  "created_at": "2026-12-03T12:30:00"
}
```

On success the server updates `invoices.amount_paid` and `status` (`partially_paid` / `paid`).

### B5.2 Payment status / refund – `PATCH /platform/payments/{id}/status`

```json
{ "payment_status": "refunded", "reason": "duplicate payment" }
```

Allowed: `pending → success | failed`, `success → refunded`. Invoice `amount_paid` / `status` are recalculated.

### B5.3 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/platform/payments?invoice_id=&clinic_id=&payment_status=&payment_mode=&from=&to=` | `platform.invoice.view` | |
| GET | `/platform/payments/{id}` | `platform.invoice.view` | includes `gateway_payload` |
| POST | `/platform/invoices/{id}/payments` | `platform.invoice.manage` | manual payment (§B5.1) |
| PATCH | `/platform/payments/{id}/status` | `platform.invoice.manage` | §B5.2 |
| POST | `/webhooks/payments/{gateway}` | gateway signature | idempotent on `(gateway, gateway_ref)` |
| GET | `/clinic/invoices/{id}/payments` | `billing.view` | *clinic-facing*, without `gateway_payload` |

Payments are never deleted – use `failed` / `refunded`.

---

## B6. Website leads – `/api/v1/platform/leads`

Messages from the website's Contact us page.

### B6.1 Lead object

```json
{
  "id": 41,
  "name": "Meera Joshi",
  "organisation": "Joshi Skin Clinic",
  "email": "meera@example.com",
  "phone": "+919876511223",
  "role": "Doctor",
  "topic": "Booking a demo",
  "message": "We have two doctors.",
  "status": "new",
  "campaign": { "id": 3, "slug": "nyr", "name": "New year offer" },
  "utm_source": "whatsapp",
  "plan": "clinic",
  "plan_users": 3,
  "metadata": { "campaign_slug": "nyr", "utm_source": "whatsapp", "utm_medium": "message", "utm_campaign": "nyr", "landing_page": "/pricing" },
  "contacted_at": null,
  "created_at": "2026-12-30T19:55:29",
  "updated_at": "2026-12-30T19:55:29"
}
```

- `role` and `topic` are the words shown on the form.
- `campaign` and `utm_source` come from the link the visitor used; `null` = came without one. SSS staff can change both.
- `plan` and `plan_users` are what the visitor picked on the website's pricing page (`starter`, `clinic` or `hospital`; not a `subscription_plans` code); `null` = nothing picked.
- `metadata` is what the link carried: `campaign_slug`, `utm_source`, `utm_medium`, `utm_campaign`, `utm_term`, `utm_content`, `landing_page`. Only the ones it had; `null` = came without a link. Never changes.

### B6.2 Status and campaign

- `PATCH /platform/leads/{id}/status` – `{ "status": "contacted" }`. `contacted_at` keeps the first time; going back to `new` clears it.
- `PUT /platform/leads/{id}/campaign` – `{ "campaign_slug": "nyr", "utm_source": "whatsapp" }`. `null` = none. An unknown slug is a `422` on `campaign_slug`.

### B6.3 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/platform/leads?status=&topic=&campaign=&no_campaign=&search=` | `platform.lead.view` | newest first; `campaign` is a slug; search in name, organisation, email, phone |
| GET | `/platform/leads/summary` | `platform.lead.view` | `{ "new", "contacted", "closed", "last_7_days", "campaigns": [{ id, slug, name }] }` |
| GET | `/platform/leads/{id}` | `platform.lead.view` | |
| PATCH | `/platform/leads/{id}/status` | `platform.lead.update` | §B6.2 |
| PUT | `/platform/leads/{id}/campaign` | `platform.lead.update` | §B6.2 |
| POST | `/website/leads` | `X-Website-Key` | §B6.4 |
| POST | `/website/subscribers` | `X-Website-Key` | §B6.5 |

### B6.4 From the website – `POST /website/leads`

Called by the website's server, never by a browser. `X-Website-Key` must equal `WEBSITE_API_KEY`; with no key set every call is a `401`.

Body: `name`, `organisation`, `email`, `phone` (E.164), `role`, `topic`, `message` (required), and `campaign_slug`, `utm_source`,
`utm_medium`, `utm_campaign` from the link. Optional: `plan`, `plan_users` and `metadata` (§B6.1). The campaign is found by its slug, else by the tags. Tags, plans and metadata values that are malformed or match nothing are dropped and never refuse the lead.

Waitlist sign-ups are leads too: `topic` is `Waitlist`, and `message` holds the team size, city and WhatsApp choice.

### B6.5 Newsletter – `POST /website/subscribers`

Body: `email` (required), stored in lower case. An address already on the list also returns `201` and is not added again.

---

## B7. Campaigns – `/api/v1/platform/campaigns`

A campaign gives a short link, `<website>/c/<slug>`, that opens a page of the website with utm tags.

### B7.1 Campaign object / create / update

```json
{
  "name": "New year offer",
  "slug": "nyr",
  "landing_path": "/pricing",
  "utm_source": "whatsapp",
  "utm_medium": "message",
  "utm_campaign": null,
  "utm_term": null,
  "utm_content": null,
  "starts_on": "01-12-2026",
  "ends_on": null
}
```

- `slug`: 2–4 letters and digits, stored in lower case; unique; cannot change after create.
- `landing_path`: a path on the website, not a full address.
- `utm_*`: stored in lower case with spaces as `_`; letters, digits, `.`, `-`, `_`. `utm_campaign: null` = the slug.
- Response adds `id`, `status`, `visits`, `leads`, `created_at`, `updated_at`.
- `status` (first that applies): `ended`, `paused`, `scheduled`, `active`.
- `visits` counts openings of the short link while active, without known robots. Campaigns are never deleted – pause them.

### B7.2 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/platform/campaigns?status=&utm_source=&search=` | `platform.campaign.view` | newest first; search in name and slug |
| GET | `/platform/campaigns/summary` | `platform.campaign.view` | `{ "active", "visits", "leads", "sources": ["whatsapp"] }` |
| GET | `/platform/campaigns/{id}` | `platform.campaign.view` | |
| POST | `/platform/campaigns` | `platform.campaign.create` | |
| PUT | `/platform/campaigns/{id}` | `platform.campaign.update` | |
| PATCH | `/platform/campaigns/{id}/status` | `platform.campaign.update` | `{ "status": "paused" }` or `"active"` |
| POST | `/website/campaigns/{slug}/open?count=` | `X-Website-Key` | returns `path`, `slug` and the utm tags, and counts the visit unless `count=false`. Not active: only `path` is set and nothing is counted |

---

# Part C — Clinic schema (per tenant)

Tables: `settings`, `doctors`, `doctor_schedules`, `doctor_leaves`, `patients`, `appointments`,
`queue_counters`, `queue_tokens`, `consultations`, `vitals`, `medicines`, `prescription_items`.
Every call runs with `search_path = <clinics.schema_name>, public`, taken from the token. Clinic users only.
`created_by` / `updated_by` / `recorded_by` hold `public.users.id` and are returned as `{ id, name }`.

---

## C1. Clinic settings – `/api/v1/clinic/settings`

### C1.1 Settings object

perm: `settings.view` (or `consultation.view`, `GET` only – printing needs the header and footer), `settings.update`.
Single row; `GET` and `PUT` only.

```json
{
  "patient_code_prefix": "P-",
  "default_slot_minutes": 15,
  "token_reset": "daily_per_doctor",
  "allow_online_booking": false,
  "prescription_header": "Sunrise Clinic\n12, MG Road, Pune",
  "prescription_footer": "Valid for 30 days"
}
```

Response adds `updated_at`, `updated_by: { "id": 1, "name": "Admin User" }`.
`token_reset`: `daily_per_doctor` | `daily_clinic`.

### C1.2 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/clinic/settings` | `settings.view` | single row |
| PUT | `/clinic/settings` | `settings.update` | full object; created at onboarding, never deleted |

---

## C2. Doctors, schedules & leaves – `/api/v1/doctors`

perm: `doctor.view`, `doctor.create`, `doctor.update`, `doctor.delete`

### C2.1 Create / update

```json
{
  "name": "Dr. Anil Mehta",
  "phone_number": "+919800000001",
  "email": "mehta@sunrise.in",
  "specialization": "General Physician",
  "qualification": "MBBS, MD",
  "registration_number": "MMC-123456",
  "consultation_fee": 500.00,
  "follow_up_fee": 200.00,
  "follow_up_days": 7,
  "is_active": true,
  "user_id": 123
}
```

- `user_id`: optional – links an existing login of this clinic. One user ↔ one doctor.
- Required: `name`, `specialization`, `qualification`, `registration_number`, `phone_number`, `consultation_fee`,
  `follow_up_fee`, `follow_up_days`.
- `409 PLAN_LIMIT_REACHED` when at `max_doctors` (active doctors).

### C2.2 Doctor object

`GET /doctors?search=&is_active=&specialization=` (search: name, phone, registration_number)

```json
{
  "id": 4,
  "name": "Dr. Anil Mehta",
  "phone_number": "+919800000001",
  "email": "mehta@sunrise.in",
  "specialization": "General Physician",
  "qualification": "MBBS, MD",
  "registration_number": "MMC-123456",
  "consultation_fee": 500.00,
  "follow_up_fee": 200.00,
  "follow_up_days": 7,
  "is_active": true,
  "user": { "id": 123, "name": "Anil Mehta", "email": "mehta@sunrise.in" },
  "created_at": "2026-12-01T10:00:00",
  "updated_at": "2026-12-01T10:00:00"
}
```

Detail (`GET /doctors/{id}`) also includes `schedules` (§C2.3).

### C2.3 Weekly schedule – `/doctors/{doctor_id}/schedules`

`GET` returns all rows. `PUT` replaces the full week:

```json
{
  "schedules": [
    { "day_of_week": 1, "start_time": "09:00", "end_time": "13:00", "slot_minutes": 15, "max_patients": 20, "is_active": true },
    { "day_of_week": 1, "start_time": "17:00", "end_time": "20:00", "slot_minutes": null, "max_patients": null, "is_active": true }
  ]
}
```

`day_of_week`: 0 = Sunday … 6 = Saturday. `slot_minutes: null` = settings default.
Response rows add `id`. `422` if `end_time <= start_time` or rows on the same day overlap.
`slot_minutes` is 5–240. `max_patients` caps the bookings in that session: once full, its slots are unavailable.

### C2.4 Single schedule row

Besides the full-week `PUT` (§C2.3), single rows can be managed:

`POST /doctors/{doctor_id}/schedules` · `PUT /doctors/{doctor_id}/schedules/{id}` · `DELETE /doctors/{doctor_id}/schedules/{id}`

```json
{ "day_of_week": 3, "start_time": "17:00", "end_time": "20:00", "slot_minutes": 20, "max_patients": 15, "is_active": true }
```

Response:

```json
{ "id": 31, "doctor_id": 4, "day_of_week": 3, "day_name": "Wednesday", "start_time": "17:00", "end_time": "20:00", "slot_minutes": 20, "effective_slot_minutes": 20, "max_patients": 15, "is_active": true, "created_at": "2026-12-06T10:00:00", "updated_at": "2026-12-06T10:00:00" }
```

### C2.5 Leaves – `/doctors/{doctor_id}/leaves`

`GET ?from=&to=`, `POST`, `DELETE /doctors/{doctor_id}/leaves/{id}`

```json
{
  "leave_date": "24-12-2026",
  "start_time": null,
  "end_time": null,
  "reason": "Conference"
}
```

`start_time`/`end_time` null = full day. Response adds `id`, `created_at`, `created_by: {id, name}`.
Response `meta.affected_appointments` = count of booked appointments in that window (not auto-cancelled).

Update a leave – `PUT /doctors/{doctor_id}/leaves/{id}` (same body). Only future leaves can be changed,
and a leave cannot be added in the past.

### C2.6 Available slots – `GET /doctors/{doctor_id}/slots?date=24-12-2026`

```json
{
  "success": true,
  "message": "slots fetched",
  "data": {
    "date": "24-12-2026",
    "on_leave": false,
    "slots": [
      { "start_time": "09:00", "end_time": "09:15", "available": true },
      { "start_time": "09:15", "end_time": "09:30", "available": false }
    ]
  }
}
```

### C2.7 Doctor endpoints

| Method | Path | perm | Table |
|---|---|---|---|
| GET | `/doctors` | any of `doctor.view`, `appointment.view`, `queue.view` | `doctors` |
| GET | `/doctors/{id}` | `doctor.view` | |
| POST | `/doctors` | `doctor.create` | |
| PUT | `/doctors/{id}` | `doctor.update` | |
| PATCH | `/doctors/{id}/status` | `doctor.update` | `{ "is_active": false }` |
| DELETE | `/doctors/{id}` | `doctor.delete` | soft delete; `409` if upcoming booked appointments or open tokens exist |
| GET | `/doctors/{id}/schedules` | `doctor.view` | `doctor_schedules` |
| PUT | `/doctors/{id}/schedules` | `doctor.schedule` | replace week (§C2.3) |
| POST | `/doctors/{id}/schedules` | `doctor.schedule` | §C2.4 |
| PUT | `/doctors/{id}/schedules/{schedule_id}` | `doctor.schedule` | |
| DELETE | `/doctors/{id}/schedules/{schedule_id}` | `doctor.schedule` | hard delete |
| GET | `/doctors/{id}/leaves?from=&to=` | `doctor.view` | `doctor_leaves` |
| GET | `/doctor-leaves?date=&from=&to=` | `doctor.view` or `appointment.view` | all doctors (calendar) |
| POST | `/doctors/{id}/leaves` | `doctor.leave` | §C2.5 |
| PUT | `/doctors/{id}/leaves/{leave_id}` | `doctor.leave` | |
| DELETE | `/doctors/{id}/leaves/{leave_id}` | `doctor.leave` | hard delete |
| GET | `/doctors/{id}/slots?date=` | `appointment.view` or `queue.manage` | §C2.6 |

---

## C3. Patients – `/api/v1/patients`

perm: `patient.view`, `patient.create`, `patient.update`, `patient.delete`

### C3.1 Create / update

```json
{
  "first_name": "Ravi",
  "last_name": "Kumar",
  "gender": "male",
  "date_of_birth": "30-08-1999",
  "age_years": null,
  "phone_number": "+919812345678",
  "email": "ravi@example.com",
  "blood_group": "B+",
  "address": "Flat 4, Shivaji Nagar",
  "city": "Pune",
  "pin_code": "411005",
  "abha_number": "12-3456-7890-1234",
  "emergency_contact_name": "Sita Kumar",
  "emergency_contact_phone": "+919812345679",
  "allergies": "Penicillin",
  "notes": null
}
```

- Required: `first_name`, `gender`, `phone_number`, and one of `date_of_birth` / `age_years`.
- `patient_code` is generated by the server (`settings.patient_code_prefix` + sequence), never sent.
- `phone_number` is not unique (families share a phone).

### C3.2 Patient object

`GET /patients?search=&phone_number=&gender=`
`search` = fuzzy on full name, exact on `patient_code`, prefix on `phone_number`.

```json
{
  "id": 501,
  "patient_code": "P-000501",
  "first_name": "Ravi",
  "last_name": "Kumar",
  "full_name": "Ravi Kumar",
  "gender": "male",
  "date_of_birth": "30-08-1999",
  "age_years": 27,
  "phone_number": "+919812345678",
  "email": "ravi@example.com",
  "blood_group": "B+",
  "address": "Flat 4, Shivaji Nagar",
  "city": "Pune",
  "pin_code": "411005",
  "abha_number": "12-3456-7890-1234",
  "emergency_contact_name": "Sita Kumar",
  "emergency_contact_phone": "+919812345679",
  "allergies": "Penicillin",
  "notes": null,
  "last_visit_date": "02-12-2026",
  "created_at": "2026-11-02T09:17:24",
  "updated_at": "2026-11-02T09:17:24",
  "created_by": { "id": 7, "name": "Reception One" }
}
```

`age_years` in the response is computed from `date_of_birth` when present.

### C3.3 Patient history – `GET /patients/{id}/consultations`

Paginated list of consultation summaries (§C6.3, without `prescription_items`), newest first.
perm: `consultation.view`

### C3.4 Patient appointments – `GET /patients/{id}/appointments`

Paginated list of appointment objects (§C4.2).

### C3.5 Patient endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/patients` | `patient.view` | §C3.2 |
| GET | `/patients/{id}` | `patient.view` | detail + `open_queue_token` (today) + `upcoming_appointments` |
| GET | `/patients/by-code/{patient_code}` | `patient.view` | lookup by UHID / card scan |
| POST | `/patients` | `patient.create` | §C3.1; response `meta.possible_duplicates` = patients with the same phone + similar name |
| PUT | `/patients/{id}` | `patient.update` | |
| DELETE | `/patients/{id}` | `patient.delete` | soft delete; `409` if the patient has consultations, an upcoming appointment or an open token |
| GET | `/patients/{id}/consultations` | `consultation.view` | §C3.3 |
| GET | `/patients/{id}/appointments` | `appointment.view` | §C3.4 |
| GET | `/patients/{id}/vitals` | `consultation.view` | vitals across visits, for trend charts |
| GET | `/patients/{id}/prescriptions` | `consultation.view` | prescription items across visits |

---

## C4. Appointments – `/api/v1/appointments`

perm: `appointment.view`, `appointment.create`, `appointment.update`, `appointment.cancel`

### C4.1 Create / update

```json
{
  "patient_id": 501,
  "doctor_id": 4,
  "appointment_date": "24-12-2026",
  "start_time": "09:15",
  "end_time": "09:30",
  "type": "new_visit",
  "source": "phone",
  "reason": "Fever since 3 days"
}
```

- `start_time`/`end_time` null = token-only (no fixed slot).
- `end_time` defaults to `start_time + slot_minutes` when omitted.
- Errors: `409 SLOT_TAKEN`, `422` doctor on leave / outside schedule / past date.
- Only `booked` appointments can be updated.

### C4.2 Appointment object

`GET /appointments?date=&from=&to=&doctor_id=&patient_id=&status=&source=`

```json
{
  "id": 900,
  "appointment_date": "24-12-2026",
  "start_time": "09:15",
  "end_time": "09:30",
  "type": "new_visit",
  "source": "phone",
  "status": "booked",
  "reason": "Fever since 3 days",
  "cancel_reason": null,
  "patient": { "id": 501, "patient_code": "P-000501", "full_name": "Ravi Kumar", "phone_number": "+919812345678" },
  "doctor": { "id": 4, "name": "Dr. Anil Mehta" },
  "queue_token": null,
  "created_at": "2026-12-06T11:00:00",
  "updated_at": "2026-12-06T11:00:00",
  "created_by": { "id": 7, "name": "Reception One" }
}
```

`queue_token` = `{ "id", "token_number", "status" }` once checked in.

### C4.3 Cancel – `POST /appointments/{id}/cancel`

```json
{ "cancel_reason": "Patient requested" }
```

→ `status: "cancelled"`. Also cancels the linked queue token if it is `waiting` or `skipped`;
`409` once the patient has been called.

### C4.4 No-show – `POST /appointments/{id}/no-show`

→ `status: "no_show"`.

### C4.5 Check-in – `POST /appointments/{id}/check-in`

```json
{ "priority": 0 }
```

Creates a queue token (§C5.1 object) for `appointment_date` (must be today in clinic timezone),
sets appointment `status: "checked_in"`. Response `data` = the queue token.

### C4.6 Appointment endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/appointments` | `appointment.view` | §C4.2 |
| GET | `/appointments/{id}` | `appointment.view` | |
| POST | `/appointments` | `appointment.create` | §C4.1 |
| PUT | `/appointments/{id}` | `appointment.update` | reschedule; `booked` only |
| POST | `/appointments/{id}/cancel` | `appointment.cancel` | §C4.3 |
| POST | `/appointments/{id}/no-show` | `appointment.update` | §C4.4 |
| POST | `/appointments/{id}/check-in` | `queue.manage` | §C4.5 |
| DELETE | `/appointments/{id}` | `appointment.cancel` | soft delete; only `booked` / `cancelled` with no queue token (wrong entry) |
| GET | `/appointments/calendar?from=&to=&doctor_id=` | `appointment.view` | per-day counts: `[{ "date": "24-12-2026", "booked": 12, "cancelled": 1 }]` |

---

## C5. Queue – `/api/v1/queue`

perm: `queue.view`, `queue.manage`, `queue.call_next`

### C5.1 Walk-in check-in – `POST /queue/tokens`

```json
{
  "patient_id": 501,
  "doctor_id": 4,
  "priority": 0
}
```

Creates a token for today without an appointment. Token number is taken race-free from
`queue_counters`. Response `201`:

```json
{
  "id": 3001,
  "queue_date": "06-12-2026",
  "token_number": 12,
  "priority": 0,
  "status": "waiting",
  "patient": { "id": 501, "patient_code": "P-000501", "full_name": "Ravi Kumar", "age_years": 27, "gender": "male" },
  "doctor": { "id": 4, "name": "Dr. Anil Mehta" },
  "appointment_id": null,
  "consultation_id": null,
  "checked_in_at": "2026-12-06T10:05:00",
  "called_at": null,
  "started_at": null,
  "completed_at": null,
  "wait_minutes": 0,
  "created_at": "2026-12-06T10:05:00",
  "updated_at": "2026-12-06T10:05:00"
}
```

Errors: `409` patient already has an open token (`waiting`/`called`/`in_consultation`) with this doctor today.

### C5.2 Live queue – `GET /queue?doctor_id=4&date=06-12-2026&status=`

Not paginated. Ordered by `priority desc, token_number asc`. `date` defaults to today.

```json
{
  "success": true,
  "message": "queue fetched",
  "data": {
    "doctor": { "id": 4, "name": "Dr. Anil Mehta" },
    "queue_date": "06-12-2026",
    "summary": { "waiting": 6, "called": 1, "in_consultation": 1, "completed": 9, "skipped": 1, "cancelled": 0 },
    "current": { },
    "tokens": [ ]
  }
}
```

`current` = token in `called` / `in_consultation`, or `null`. `tokens` = token objects (§C5.1).

### C5.3 Call next – `POST /queue/call-next`

```json
{ "doctor_id": 4 }
```

Picks the top `waiting` token → `status: "called"`, sets `called_at`. Response `data` = token, or
`null` with message `"queue empty"`.

### C5.4 Change token status – `PATCH /queue/tokens/{id}/status`

```json
{ "status": "skipped" }
```

| From | Allowed to |
|---|---|
| `waiting` | `called`, `skipped`, `cancelled` |
| `called` | `in_consultation`, `skipped`, `waiting` (recall later) |
| `skipped` | `waiting` |
| `in_consultation` | `completed` (normally via consultation complete) |

Timestamps (`called_at`, `started_at`, `completed_at`) are set by the server. Linked appointment status
follows (`in_consultation`, `completed`, `cancelled`).

### C5.5 Change priority – `PATCH /queue/tokens/{id}/priority`

```json
{ "priority": 10 }
```

0–100; higher goes first.

### C5.6 Token detail / history

`GET /queue/tokens/{id}` → token object (§C5.1).
`GET /queue/tokens?from=&to=&doctor_id=&patient_id=&status=` → paginated history of past tokens.

### C5.7 Queue counters – `GET /queue/counters?date=06-12-2026`

Table: `queue_counters`. Read-only; counters are written only by the server inside check-in
(`INSERT … ON CONFLICT … RETURNING`). Clients never send a token number.

```json
{
  "success": true,
  "message": "counters fetched",
  "data": [
    { "doctor": { "id": 4, "name": "Dr. Anil Mehta" }, "queue_date": "06-12-2026", "last_token": 18, "next_token": 19 }
  ]
}
```

With `settings.token_reset = daily_clinic`, one shared counter is used (`doctor` is `null`).

### C5.8 Queue endpoints

| Method | Path | perm | Table |
|---|---|---|---|
| GET | `/queue?doctor_id=&date=` | `queue.view` | `queue_tokens` (§C5.2) |
| GET | `/queue/display?date=` | `queue.view` | all doctors, current + next 3 tokens each, for the waiting-room TV |
| GET | `/queue/tokens` | `queue.view` | history (§C5.6) |
| GET | `/queue/tokens/{id}` | `queue.view` | |
| POST | `/queue/tokens` | `queue.manage` | walk-in (§C5.1) |
| POST | `/appointments/{id}/check-in` | `queue.manage` | §C4.5 |
| POST | `/queue/call-next` | `queue.call_next` | §C5.3 |
| PATCH | `/queue/tokens/{id}/status` | `queue.manage` or `queue.call_next` | §C5.4 |
| PATCH | `/queue/tokens/{id}/priority` | `queue.manage` | §C5.5 |
| PATCH | `/queue/tokens/{id}/doctor` | `queue.manage` | `{ "doctor_id": 5 }` move a `waiting` token to another doctor; gets a new token number |
| GET | `/queue/counters?date=` | `queue.view` | `queue_counters` (§C5.7) |

Queue tokens are never deleted – use `cancelled`.

---

## C6. Consultations, vitals & prescriptions – `/api/v1/consultations`

perm: `consultation.view`, `consultation.create`, `consultation.update`, `consultation.cancel`,
`vitals.record` (nurse)

### C6.1 Start consultation – `POST /consultations`

```json
{ "queue_token_id": 3001 }
```

Creates a `draft` consultation; `patient_id`, `doctor_id`, `visit_date` copied from the token,
`fee` = `follow_up_fee` if the patient saw this doctor within `follow_up_days`, else `consultation_fee`.
Token → `in_consultation`. One consultation per token (`409` if it exists; use `GET`).

### C6.2 Update consultation – `PUT /consultations/{id}`

Only while `status = draft`. All fields optional; send the full set (autosave-friendly).

```json
{
  "chief_complaint": "Fever, body ache",
  "history": "3 days, no travel",
  "examination": "Throat congested",
  "diagnosis": "Viral fever",
  "advice": "Plenty of fluids, rest",
  "follow_up_date": "13-12-2026",
  "fee": 500.00,
  "vitals": {
    "height_cm": 172.0,
    "weight_kg": 68.5,
    "temperature_c": 38.4,
    "pulse_bpm": 92,
    "bp_systolic": 122,
    "bp_diastolic": 80,
    "spo2_percent": 97,
    "respiratory_rate": 18
  },
  "prescription_items": [
    {
      "medicine_id": 15,
      "medicine_name": "Paracetamol 650 mg",
      "dosage": "650 mg",
      "frequency": "1-1-1",
      "duration_days": 3,
      "timing": "after food",
      "instructions": "SOS if fever > 100 F",
      "sort_order": 1
    }
  ]
}
```

- `vitals`: upsert (one row per consultation). Can also be saved alone: `PUT /consultations/{id}/vitals`
  (perm `vitals.record`, allowed before the doctor starts writing).
- `prescription_items`: **replaces** the full list. `medicine_id` null = free text; `medicine_name` is always
  required (snapshot).

### C6.3 Consultation object – `GET /consultations/{id}`

`GET /consultations?doctor_id=&patient_id=&date=&from=&to=&status=&follow_up_date=`

```json
{
  "id": 7001,
  "visit_date": "06-12-2026",
  "status": "draft",
  "chief_complaint": "Fever, body ache",
  "history": "3 days, no travel",
  "examination": "Throat congested",
  "diagnosis": "Viral fever",
  "advice": "Plenty of fluids, rest",
  "follow_up_date": "13-12-2026",
  "fee": 500.00,
  "completed_at": null,
  "cancel_reason": null,
  "patient": { "id": 501, "patient_code": "P-000501", "full_name": "Ravi Kumar", "age_years": 27, "gender": "male", "allergies": "Penicillin" },
  "doctor": { "id": 4, "name": "Dr. Anil Mehta", "qualification": "MBBS, MD", "registration_number": "MMC-123456" },
  "queue_token": { "id": 3001, "token_number": 12, "queue_date": "06-12-2026" },
  "appointment": { "id": 900, "type": "new_visit" },
  "vitals": {
    "height_cm": 172.0,
    "weight_kg": 68.5,
    "bmi": 23.2,
    "temperature_c": 38.4,
    "pulse_bpm": 92,
    "bp_systolic": 122,
    "bp_diastolic": 80,
    "spo2_percent": 97,
    "respiratory_rate": 18,
    "recorded_by": { "id": 8, "name": "Nurse One" },
    "recorded_at": "2026-12-06T10:15:00"
  },
  "prescription_items": [
    {
      "id": 1,
      "medicine_id": 15,
      "medicine_name": "Paracetamol 650 mg",
      "dosage": "650 mg",
      "frequency": "1-1-1",
      "duration_days": 3,
      "timing": "after food",
      "instructions": "SOS if fever > 100 F",
      "sort_order": 1
    }
  ],
  "created_at": "2026-12-06T10:20:00",
  "updated_at": "2026-12-06T10:31:00",
  "created_by": { "id": 123, "name": "Anil Mehta" }
}
```

`appointment` is `null` for walk-ins. `bmi` is computed, not stored.

### C6.4 Vitals – `/consultations/{id}/vitals`

Table: `vitals` (one row per consultation).

`GET` → vitals object (§C6.3 `vitals`), or `null`.
`PUT` → create or replace (perm `vitals.record`, allowed while `draft`):

```json
{
  "height_cm": 172.0,
  "weight_kg": 68.5,
  "temperature_c": 38.4,
  "pulse_bpm": 92,
  "bp_systolic": 122,
  "bp_diastolic": 80,
  "spo2_percent": 97,
  "respiratory_rate": 18
}
```

All fields optional; `recorded_by` / `recorded_at` set by the server. `422` if `spo2_percent` not 0–100,
`bp_diastolic >= bp_systolic`, or values outside sane ranges.

### C6.5 Prescription items – `/consultations/{id}/prescription-items`

Table: `prescription_items`. Allowed only while the consultation is `draft`.

| Method | Path | Notes |
|---|---|---|
| GET | `/consultations/{id}/prescription-items` | ordered by `sort_order` |
| PUT | `/consultations/{id}/prescription-items` | replace all: `{ "items": [ … ] }` |
| POST | `/consultations/{id}/prescription-items` | add one |
| PUT | `/consultations/{id}/prescription-items/{item_id}` | update one |
| DELETE | `/consultations/{id}/prescription-items/{item_id}` | hard delete (draft only) |
| PATCH | `/consultations/{id}/prescription-items/order` | `{ "item_ids": [3, 1, 2] }` |

Item body:

```json
{
  "medicine_id": 15,
  "medicine_name": "Paracetamol 650 mg",
  "dosage": "650 mg",
  "frequency": "1-1-1",
  "duration_days": 3,
  "timing": "after food",
  "instructions": "SOS if fever > 100 F",
  "sort_order": 1
}
```

If `medicine_id` is sent and `medicine_name` is omitted, the server copies the name (+ strength) from
`medicines`. Response item adds `id`, `created_at`.

`POST /consultations/{id}/copy-prescription` `{ "from_consultation_id": 6900 }` copies the items of a past
visit of the same patient (repeat Rx).

### C6.6 Complete – `POST /consultations/{id}/complete`

No body. → `status: "completed"`, `completed_at` set, token + appointment → `completed`.
Locked afterwards (`PUT` returns `409`). `422` if `diagnosis` is empty.

### C6.7 Cancel – `POST /consultations/{id}/cancel`

```json
{ "reason": "Created for wrong patient" }
```

`reason` is required and returned as `cancel_reason`. → `status: "cancelled"`, draft only; the token and
appointment are cancelled too. Consultations are never deleted (no `DELETE` endpoint).

### C6.8 Print prescription – `GET /consultations/{id}/prescription.pdf`

`application/pdf`, uses `settings.prescription_header` / `prescription_footer`.

### C6.9 Endpoints

| Method | Path | perm | Table |
|---|---|---|---|
| GET | `/consultations?doctor_id=&patient_id=&date=&from=&to=&status=` | `consultation.view` | `consultations` |
| GET | `/consultations/{id}` | `consultation.view` | |
| GET | `/queue/tokens/{id}/consultation` | `consultation.view` | by token |
| POST | `/consultations` | `consultation.create` | §C6.1 |
| PUT | `/consultations/{id}` | `consultation.update` | §C6.2 |
| POST | `/consultations/{id}/complete` | `consultation.update` | §C6.6 |
| POST | `/consultations/{id}/cancel` | `consultation.cancel` | §C6.7 |
| GET | `/consultations/{id}/prescription.pdf` | `consultation.view` | §C6.8 |
| GET | `/consultations/follow-ups?from=&to=&doctor_id=` | `consultation.view` | completed visits with `follow_up_date` in range; default today to +7 days |
| GET | `/consultations/{id}/vitals` | `consultation.view` | `vitals` (§C6.4) |
| PUT | `/consultations/{id}/vitals` | `vitals.record` | |
| GET | `/consultations/{id}/prescription-items` | `consultation.view` | `prescription_items` (§C6.5) |
| PUT | `/consultations/{id}/prescription-items` | `consultation.update` | replace all |
| POST | `/consultations/{id}/prescription-items` | `consultation.update` | add one |
| PUT | `/consultations/{id}/prescription-items/{item_id}` | `consultation.update` | |
| DELETE | `/consultations/{id}/prescription-items/{item_id}` | `consultation.update` | draft only |
| PATCH | `/consultations/{id}/prescription-items/order` | `consultation.update` | |
| POST | `/consultations/{id}/copy-prescription` | `consultation.update` | repeat Rx |

No `DELETE` for consultations or vitals (medical record).

---

## C7. Medicines – `/api/v1/medicines`

### C7.1 Medicine object / search

perm: `medicine.view`, `medicine.create`, `medicine.update`

`GET /medicines?search=para&is_active=true` — autocomplete (name, generic_name), `per_page` default 10.

```json
{
  "name": "Paracetamol 650 mg",
  "generic_name": "Paracetamol",
  "form": "tablet",
  "strength": "650 mg",
  "default_dosage": "650 mg",
  "default_frequency": "1-1-1",
  "default_duration_days": 3,
  "is_active": true
}
```

Response adds `id`, `created_at`, `updated_at`. `name` is unique (case-insensitive).
No hard delete – set `is_active: false` (`DELETE` does that).

### C7.2 Endpoints

| Method | Path | perm | Notes |
|---|---|---|---|
| GET | `/medicines?search=&is_active=&form=` | `medicine.view` | autocomplete |
| GET | `/medicines/{id}` | `medicine.view` | |
| POST | `/medicines` | `medicine.create` | |
| PUT | `/medicines/{id}` | `medicine.update` | edits do not change past prescriptions (name snapshot) |
| DELETE | `/medicines/{id}` | `medicine.update` | sets `is_active: false` |

---

# Part D — Appendix

## D1. Enum values

| Enum | Values |
|---|---|
| `gender` | `male`, `female`, `other` |
| `org_type` | `clinic`, `small_hospital` |
| `clinic_status` | `provisioning`, `active`, `suspended`, `closed` |
| `subscription_status` | `trial`, `active`, `expired`, `cancelled` |
| `invoice_status` | `draft`, `issued`, `partially_paid`, `paid`, `void` |
| `payment_mode` | `cash`, `upi`, `card`, `net_banking`, `cheque`, `bank_transfer` |
| `payment_status` | `pending`, `success`, `failed`, `refunded` |
| `appointment_type` | `new_visit`, `follow_up` |
| `appointment_source` | `walk_in`, `phone`, `online` |
| `appointment_status` | `booked`, `checked_in`, `in_consultation`, `completed`, `cancelled`, `no_show` |
| `queue_status` | `waiting`, `called`, `in_consultation`, `completed`, `skipped`, `cancelled` |
| `consultation_status` | `draft`, `completed`, `cancelled` |
| `website_lead_status` | `new`, `contacted`, `closed` |
| `permission_scope` | `platform`, `clinic` |

`GET /api/v1/meta/enums` returns this table as JSON for dropdowns.

---

## D2. Permission codes (seed list)

**clinic scope**

| Module | Codes |
|---|---|
| user | `user.view`, `user.create`, `user.update`, `user.delete` |
| role | `role.view`, `role.create`, `role.update`, `role.delete` |
| settings | `settings.view`, `settings.update` |
| billing | `billing.view` |
| doctor | `doctor.view`, `doctor.create`, `doctor.update`, `doctor.delete`, `doctor.schedule`, `doctor.leave` |
| patient | `patient.view`, `patient.create`, `patient.update`, `patient.delete` |
| appointment | `appointment.view`, `appointment.create`, `appointment.update`, `appointment.cancel` |
| queue | `queue.view`, `queue.manage`, `queue.call_next` |
| consultation | `consultation.view`, `consultation.create`, `consultation.update`, `consultation.cancel`, `vitals.record` |
| medicine | `medicine.view`, `medicine.create`, `medicine.update` |

**platform scope**

`platform.clinic.view`, `platform.clinic.create`, `platform.clinic.update`, `platform.clinic.delete`,
`platform.plan.view`, `platform.plan.create`, `platform.plan.update`, `platform.plan.delete`,
`platform.coupon.view`, `platform.coupon.create`, `platform.coupon.update`, `platform.coupon.delete`,
`platform.lead.view`, `platform.lead.update`,
`platform.campaign.view`, `platform.campaign.create`, `platform.campaign.update`,
`platform.role.view`, `platform.role.create`, `platform.role.update`, `platform.role.delete`,
`platform.subscription.manage`, `platform.invoice.view`, `platform.invoice.manage`,
`platform.user.view`, `platform.user.create`, `platform.user.update`, `platform.user.delete`

**Default clinic roles (seeded at onboarding, `is_system = true`)**

| Role | Permissions |
|---|---|
| `clinic_admin` | all clinic scope |
| `doctor` | `patient.view`, `appointment.view`, `queue.view`, `queue.call_next`, `consultation.*`, `vitals.record`, `medicine.view`, `medicine.create` |
| `receptionist` | `patient.view/create/update`, `appointment.*`, `queue.view`, `queue.manage`, `doctor.view` |
| `nurse` | `patient.view`, `queue.view`, `vitals.record`, `consultation.view` |

---

## D3. Table → API coverage

Every table in `schema_v2.dbml` and where it is served.

**Part A – Auth & access (`public`, shared)**

| Table | Endpoints | Section |
|---|---|---|
| `users` | `/auth/login`, `/auth/me`, `/users`, `/platform/users` | §A1.1, §A1.4, §A2 |
| `user_sessions` | `/auth/login`, `/auth/refresh`, `/auth/logout`, `/auth/logout-all`, `/auth/sessions`, `/users/{id}/sessions` | §A1.2–A1.3, §A1.8–A1.10, §A2.6 |
| `password_resets` | `/auth/forgot-password`, `/auth/reset-password`, `/auth/reset-password/{token}`, `/users/{id}/send-reset-link` | §A1.5–A1.6, §A1.11, §A2.7 |
| `permissions` | `/permissions` (read-only) | §A3.1 |
| `roles` | `/roles`, `/platform/roles` | §A3.2 |
| `role_permissions` | `/roles/{id}/permissions`, `permission_ids` in role body | §A3.3 |
| `user_roles` | `/users/{id}/roles`, `role_ids` in user body | §A2.5 |

**Part B – Public / platform (`public`)**

| Table | Endpoints | Section |
|---|---|---|
| `clinics` | `/platform/clinics`, `/clinic/profile` | §B1 |
| `subscription_plans` | `/platform/subscription-plans`, `/subscription-plans` | §B2 |
| `clinic_subscriptions` | `/platform/subscriptions`, `/platform/clinics/{id}/subscriptions`, `/clinic/subscription(s)` | §B3 |
| `coupons`, `coupon_plans`, `coupon_redemptions` | `/platform/coupons` | §B2a |
| `invoices` | `/platform/invoices`, `/clinic/invoices` | §B4 |
| `payments` | `/platform/payments`, `/platform/invoices/{id}/payments`, `/webhooks/payments/{gateway}` | §B5 |
| `website_leads` | `/platform/leads`, `/website/leads` | §B6 |
| `newsletter_subscribers` | `/website/subscribers` | §B6.5 |
| `marketing_campaigns` | `/platform/campaigns`, `/website/campaigns/{slug}/open` | §B7 |

**Part C – Clinic (`clinic_<id>`)**

| Table | Endpoints | Section |
|---|---|---|
| `settings` | `/clinic/settings` | §C1 |
| `doctors` | `/doctors` | §C2.1–C2.2 |
| `doctor_schedules` | `/doctors/{id}/schedules` | §C2.3–C2.4 |
| `doctor_leaves` | `/doctors/{id}/leaves`, `/doctor-leaves` | §C2.5 |
| `patients` | `/patients` | §C3 |
| `appointments` | `/appointments` | §C4 |
| `queue_counters` | `/queue/counters` (read-only; written by check-in) | §C5.7 |
| `queue_tokens` | `/queue`, `/queue/tokens`, `/appointments/{id}/check-in` | §C5 |
| `consultations` | `/consultations` | §C6 |
| `vitals` | `/consultations/{id}/vitals`, `/patients/{id}/vitals` | §C6.4 |
| `medicines` | `/medicines` | §C7 |
| `prescription_items` | `/consultations/{id}/prescription-items` | §C6.5 |

---

## D4. Changes vs the old contract

| Old | v2 | Why |
|---|---|---|
| user `first_name`, `last_name` | `name` | `public.users.name` – staff name only; patients keep first/last |
| user `gender`, `date_of_birth` | removed | not in `public.users` (patients have them) |
| user `mobile` (number) | `phone_number` (string, E.164) | leading `+`/zeros are lost in a number |
| user `team_id`, `level_id`, `team`, `level` | `role_ids`, `roles[]` | teams/levels are replaced by RBAC roles |
| `teams` master table | removed | no table in v2; use roles |
| login `email` | `login` (email or phone) | both are unique in v2 |
| reset `confomr_password` | `confirm_password` | typo |
| login `data` | + `refresh_token`, `user.clinic`, `user.roles`, `user.permissions`, `user.doctor_id` | `user_sessions`, `clinic_id`, RBAC |
| bare array for lists | envelope + `meta` | pagination |
