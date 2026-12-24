package patients

import (
	"regexp"
	"strings"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
)

const maxAge = 130

var (
	genders     = []string{"male", "female", "other"}
	bloodGroups = []string{"A+", "A-", "B+", "B-", "AB+", "AB-", "O+", "O-"}
	pinPattern  = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	abhaPattern = regexp.MustCompile(`^[0-9]{14}$`)
)

// Input is the POST and PUT body (§C3.1).
type Input struct {
	FirstName             *string `json:"first_name"`
	LastName              *string `json:"last_name"`
	Gender                *string `json:"gender"`
	DateOfBirth           *string `json:"date_of_birth"`
	AgeYears              *int16  `json:"age_years"`
	PhoneNumber           *string `json:"phone_number"`
	Email                 *string `json:"email"`
	BloodGroup            *string `json:"blood_group"`
	Address               *string `json:"address"`
	City                  *string `json:"city"`
	PinCode               *string `json:"pin_code"`
	AbhaNumber            *string `json:"abha_number"`
	EmergencyContactName  *string `json:"emergency_contact_name"`
	EmergencyContactPhone *string `json:"emergency_contact_phone"`
	Allergies             *string `json:"allergies"`
	Notes                 *string `json:"notes"`

	dob *time.Time
}

func (in *Input) Validate() httpx.Errors {
	errs := httpx.Errors{}
	for _, v := range []**string{&in.DateOfBirth, &in.Email, &in.BloodGroup, &in.PinCode, &in.AbhaNumber, &in.EmergencyContactPhone} {
		if *v != nil && strings.TrimSpace(**v) == "" { // an empty box in the form
			*v = nil
		}
	}
	errs.Required("first_name", in.FirstName)
	errs.MaxLen("first_name", in.FirstName, 100)
	errs.MaxLen("last_name", in.LastName, 100)
	if errs.Required("gender", in.Gender) {
		errs.OneOf("gender", in.Gender, genders...)
	}
	switch {
	case in.DateOfBirth != nil:
		if d, err := format.ParseDate(*in.DateOfBirth); err != nil {
			errs.Add("date_of_birth", "date_of_birth must be in DD-MM-YYYY format")
		} else {
			in.dob = &d
		}
	case in.AgeYears == nil:
		errs.Add("date_of_birth", "one of date_of_birth or age_years is required")
	case *in.AgeYears < 0 || *in.AgeYears > maxAge:
		errs.Add("age_years", "age_years must be between 0 and 130")
	}
	if errs.Required("phone_number", in.PhoneNumber) {
		errs.Phone("phone_number", in.PhoneNumber)
	}
	errs.Email("email", in.Email)
	errs.OneOf("blood_group", in.BloodGroup, bloodGroups...)
	errs.MaxLen("address", in.Address, 1000)
	errs.MaxLen("city", in.City, 100)
	if in.PinCode != nil && !pinPattern.MatchString(*in.PinCode) {
		errs.Add("pin_code", "pin_code must be 6 digits")
	}
	if in.AbhaNumber != nil && (len(*in.AbhaNumber) > 20 || !abhaPattern.MatchString(strings.NewReplacer("-", "", " ", "").Replace(*in.AbhaNumber))) {
		errs.Add("abha_number", "abha_number must have 14 digits")
	}
	errs.MaxLen("emergency_contact_name", in.EmergencyContactName, 150)
	errs.Phone("emergency_contact_phone", in.EmergencyContactPhone)
	return errs
}

// checkBirth needs the clinic's date.
func (in *Input) checkBirth(today time.Time) error {
	if in.dob == nil {
		return nil
	}
	if in.dob.After(today) {
		return httpx.FieldError("date_of_birth", "date_of_birth cannot be in the future")
	}
	if in.dob.Before(today.AddDate(-maxAge-1, 0, 0)) {
		return httpx.FieldError("date_of_birth", "date_of_birth is too far in the past")
	}
	return nil
}
