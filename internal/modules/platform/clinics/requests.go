package clinics

import (
	"regexp"
	"strings"
	"time"

	"hms_backend/internal/core/httpx"
)

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	pinPattern   = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	gstinPattern = regexp.MustCompile(`^[0-9]{2}[A-Z0-9]{13}$`)
	orgTypes     = []string{"clinic", "small_hospital"}
)

// ProfileFields is the editable clinic profile (§B1.2), shared by create and update.
type ProfileFields struct {
	Name        *string `json:"name"`
	OrgType     *string `json:"org_type"`
	Timezone    *string `json:"timezone"`
	Email       *string `json:"email"`
	PhoneNumber *string `json:"phone_number"`
	Address     *string `json:"address"`
	City        *string `json:"city"`
	State       *string `json:"state"`
	PinCode     *string `json:"pin_code"`
	Gstin       *string `json:"gstin"`
}

func (f *ProfileFields) validate(errs httpx.Errors, needOrgType bool) {
	trim(f.Name, f.Email, f.PhoneNumber, f.Address, f.City, f.State, f.PinCode, f.Gstin, f.Timezone)
	if errs.Required("name", f.Name) {
		errs.MaxLen("name", f.Name, 200)
	}
	if needOrgType {
		if f.OrgType == nil {
			def := "clinic"
			f.OrgType = &def
		}
		errs.OneOf("org_type", f.OrgType, orgTypes...)
	}
	if f.Timezone == nil || *f.Timezone == "" {
		def := "Asia/Kolkata"
		f.Timezone = &def
	} else if _, err := time.LoadLocation(*f.Timezone); err != nil || *f.Timezone == "Local" {
		errs.Add("timezone", "timezone must be an IANA name, e.g. Asia/Kolkata")
	}
	errs.Email("email", f.Email)
	errs.Phone("phone_number", f.PhoneNumber)
	errs.MaxLen("city", f.City, 100)
	errs.MaxLen("state", f.State, 100)
	if f.PinCode != nil && *f.PinCode != "" && !pinPattern.MatchString(*f.PinCode) {
		errs.Add("pin_code", "pin_code must be 6 digits")
	}
	if f.Gstin != nil && *f.Gstin != "" {
		*f.Gstin = strings.ToUpper(*f.Gstin)
		if !gstinPattern.MatchString(*f.Gstin) {
			errs.Add("gstin", "gstin must be 15 characters, e.g. 27ABCDE1234F1Z5")
		}
	}
}

type AdminUserRequest struct {
	Name        *string `json:"name"`
	Email       *string `json:"email"`
	PhoneNumber *string `json:"phone_number"`
	Password    *string `json:"password"`
}

// CreateRequest is POST /platform/clinics (§B1.1).
type CreateRequest struct {
	ProfileFields
	Slug               *string           `json:"slug"`
	SubscriptionPlanID *int64            `json:"subscription_plan_id"`
	CouponCode         *string           `json:"coupon_code"`
	AdminUser          *AdminUserRequest `json:"admin_user"`
}

func (r *CreateRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	r.ProfileFields.validate(errs, true)
	if r.Slug != nil {
		*r.Slug = strings.ToLower(strings.TrimSpace(*r.Slug))
	}
	if errs.Required("slug", r.Slug) {
		errs.MaxLen("slug", r.Slug, 100)
		if !slugPattern.MatchString(*r.Slug) {
			errs.Add("slug", "slug may contain lower-case letters, digits and single dashes")
		}
	}
	if r.SubscriptionPlanID == nil || *r.SubscriptionPlanID <= 0 {
		errs.Add("subscription_plan_id", "subscription_plan_id is required")
	}
	if r.AdminUser == nil {
		errs.Add("admin_user", "admin_user is required")
		return errs
	}
	a := r.AdminUser
	trim(a.Name, a.Email, a.PhoneNumber)
	if errs.Required("admin_user.name", a.Name) {
		errs.MaxLen("admin_user.name", a.Name, 150)
	}
	if errs.Required("admin_user.email", a.Email) {
		errs.Email("admin_user.email", a.Email)
	}
	errs.Phone("admin_user.phone_number", a.PhoneNumber)
	errs.Password("admin_user.password", a.Password, "", nil)
	return errs
}

// UpdateRequest is PUT /platform/clinics/{id} (§B1.2).
type UpdateRequest struct {
	ProfileFields
}

func (r *UpdateRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	r.ProfileFields.validate(errs, true)
	return errs
}

// ProfileRequest is PUT /clinic/profile: org_type, slug and status are not editable there.
type ProfileRequest struct {
	ProfileFields
}

func (r *ProfileRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	r.ProfileFields.validate(errs, false)
	return errs
}

// StatusRequest is PATCH /platform/clinics/{id}/status (§B1.4).
type StatusRequest struct {
	Status *string `json:"status"`
	Reason *string `json:"reason"`
}

func (r *StatusRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("status", r.Status) {
		errs.OneOf("status", r.Status, "active", "suspended", "closed")
	}
	errs.MaxLen("reason", r.Reason, 255)
	return errs
}

func trim(ps ...*string) {
	for _, p := range ps {
		if p != nil {
			*p = strings.TrimSpace(*p)
		}
	}
}
