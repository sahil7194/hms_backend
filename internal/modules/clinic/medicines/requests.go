package medicines

import "hms_backend/internal/core/httpx"

var forms = []string{"tablet", "capsule", "syrup", "injection", "ointment", "drops", "inhaler", "other"}

// Input is the POST and PUT body (§C7.1).
type Input struct {
	Name                *string `json:"name"`
	GenericName         *string `json:"generic_name"`
	Form                *string `json:"form"`
	Strength            *string `json:"strength"`
	DefaultDosage       *string `json:"default_dosage"`
	DefaultFrequency    *string `json:"default_frequency"`
	DefaultDurationDays *int16  `json:"default_duration_days"`
	IsActive            *bool   `json:"is_active"`
}

func (in *Input) Validate() httpx.Errors {
	errs := httpx.Errors{}
	errs.Required("name", in.Name)
	errs.MaxLen("name", in.Name, 200)
	if errs.Required("form", in.Form) {
		errs.OneOf("form", in.Form, forms...)
	}
	errs.MaxLen("generic_name", in.GenericName, 200)
	errs.MaxLen("strength", in.Strength, 50)
	errs.MaxLen("default_dosage", in.DefaultDosage, 50)
	errs.MaxLen("default_frequency", in.DefaultFrequency, 50)
	if d := in.DefaultDurationDays; d != nil && (*d < 1 || *d > 365) {
		errs.Add("default_duration_days", "default_duration_days must be between 1 and 365")
	}
	return errs
}
