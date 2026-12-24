package users

import (
	"strings"

	"hms_backend/internal/core/httpx"
)

// Input is POST and PUT /users (§A2.1). password is required on create only;
// clinic_id is read on /platform/users only.
type Input struct {
	Name        *string `json:"name"`
	Email       *string `json:"email"`
	PhoneNumber *string `json:"phone_number"`
	Password    *string `json:"password"`
	IsActive    *bool   `json:"is_active"`
	RoleIDs     []int64 `json:"role_ids"`
	ClinicID    *int64  `json:"clinic_id"`
}

func (r *Input) Validate() httpx.Errors {
	errs := httpx.Errors{}
	for _, p := range []*string{r.Name, r.Email, r.PhoneNumber} {
		if p != nil {
			*p = strings.TrimSpace(*p)
		}
	}
	if errs.Required("name", r.Name) {
		errs.MaxLen("name", r.Name, 150)
	}
	if errs.Required("email", r.Email) {
		errs.Email("email", r.Email)
	}
	errs.Phone("phone_number", r.PhoneNumber)
	if r.Password != nil && *r.Password == "" {
		r.Password = nil
	}
	if r.Password != nil {
		errs.Password("password", r.Password, "", nil)
	}
	if len(r.RoleIDs) == 0 {
		errs.Add("role_ids", "select at least one role")
	}
	return errs
}

type StatusRequest struct {
	IsActive *bool `json:"is_active"`
}

func (r *StatusRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if r.IsActive == nil {
		errs.Add("is_active", "is_active is required")
	}
	return errs
}

type RolesRequest struct {
	RoleIDs []int64 `json:"role_ids"`
}

func (r *RolesRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if len(r.RoleIDs) == 0 {
		errs.Add("role_ids", "select at least one role")
	}
	return errs
}
