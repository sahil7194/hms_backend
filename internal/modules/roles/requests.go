package roles

import (
	"regexp"

	"hms_backend/internal/core/httpx"
)

var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,49}$`)

// Input is POST and PUT /roles (§A3.2). On PUT, leaving permission_ids out keeps them as they are.
// code and name are checked in the service: a system role may be sent without them.
type Input struct {
	Code          *string  `json:"code"`
	Name          *string  `json:"name"`
	Description   *string  `json:"description"`
	PermissionIDs *[]int64 `json:"permission_ids"`
}

func (r *Input) Validate() httpx.Errors {
	errs := httpx.Errors{}
	errs.MaxLen("name", r.Name, 100)
	errs.MaxLen("description", r.Description, 255)
	return errs
}

func (r *Input) validateIdentity() httpx.Errors {
	errs := httpx.Errors{}
	errs.Required("name", r.Name)
	if errs.Required("code", r.Code) && !codePattern.MatchString(*r.Code) {
		errs.Add("code", "code must be lower snake_case, 2–50 characters")
	}
	return errs
}

type PermissionsRequest struct {
	PermissionIDs *[]int64 `json:"permission_ids"`
}

func (r *PermissionsRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if r.PermissionIDs == nil {
		errs.Add("permission_ids", "permission_ids is required")
	}
	return errs
}
