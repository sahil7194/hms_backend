package settings

import (
	"strings"

	"hms_backend/internal/core/httpx"
)

var tokenResetValues = []string{"daily_per_doctor", "daily_clinic"}

// UpdateRequest is the PUT body: the full object.
type UpdateRequest struct {
	PatientCodePrefix  *string `json:"patient_code_prefix"`
	DefaultSlotMinutes *int    `json:"default_slot_minutes"`
	TokenReset         *string `json:"token_reset"`
	AllowOnlineBooking *bool   `json:"allow_online_booking"`
	PrescriptionHeader *string `json:"prescription_header"`
	PrescriptionFooter *string `json:"prescription_footer"`
}

func (r *UpdateRequest) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if r.PatientCodePrefix == nil || strings.TrimSpace(*r.PatientCodePrefix) == "" {
		errs.Add("patient_code_prefix", "patient_code_prefix is required")
	} else if len(*r.PatientCodePrefix) > 10 {
		errs.Add("patient_code_prefix", "patient_code_prefix may not be longer than 10 characters")
	}
	if r.DefaultSlotMinutes == nil {
		errs.Add("default_slot_minutes", "default_slot_minutes is required")
	} else if *r.DefaultSlotMinutes < 5 || *r.DefaultSlotMinutes > 240 {
		errs.Add("default_slot_minutes", "default_slot_minutes must be between 5 and 240")
	}
	if r.TokenReset == nil {
		errs.Add("token_reset", "token_reset is required")
	} else if !oneOf(*r.TokenReset, tokenResetValues) {
		errs.Add("token_reset", "token_reset must be one of: "+strings.Join(tokenResetValues, ", "))
	}
	if r.AllowOnlineBooking == nil {
		errs.Add("allow_online_booking", "allow_online_booking is required")
	}
	return errs
}

func oneOf(v string, list []string) bool {
	for _, s := range list {
		if v == s {
			return true
		}
	}
	return false
}
