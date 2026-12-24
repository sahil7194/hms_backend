package doctors

import (
	"context"
	"encoding/json"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/money"
	"hms_backend/internal/core/null"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

// Input is the POST and PUT body (§C2.1).
type Input struct {
	Name               *string      `json:"name"`
	PhoneNumber        *string      `json:"phone_number"`
	Email              *string      `json:"email"`
	Specialization     *string      `json:"specialization"`
	Qualification      *string      `json:"qualification"`
	RegistrationNumber *string      `json:"registration_number"`
	ConsultationFee    *json.Number `json:"consultation_fee"`
	FollowUpFee        *json.Number `json:"follow_up_fee"`
	FollowUpDays       *int16       `json:"follow_up_days"`
	IsActive           *bool        `json:"is_active"`
	UserID             *int64       `json:"user_id"`

	fee, followUpFee money.Amount
}

func (in *Input) Validate() httpx.Errors {
	errs := httpx.Errors{}
	errs.Required("name", in.Name)
	errs.MaxLen("name", in.Name, 150)
	errs.Required("specialization", in.Specialization)
	errs.MaxLen("specialization", in.Specialization, 150)
	errs.Required("qualification", in.Qualification)
	errs.MaxLen("qualification", in.Qualification, 255)
	errs.Required("registration_number", in.RegistrationNumber)
	errs.MaxLen("registration_number", in.RegistrationNumber, 50)
	if errs.Required("phone_number", in.PhoneNumber) {
		errs.Phone("phone_number", in.PhoneNumber)
	}
	errs.Email("email", in.Email)
	in.fee = amount(errs, "consultation_fee", in.ConsultationFee)
	in.followUpFee = amount(errs, "follow_up_fee", in.FollowUpFee)
	if in.FollowUpDays == nil {
		errs.Add("follow_up_days", "follow_up_days is required")
	} else if *in.FollowUpDays < 0 || *in.FollowUpDays > 365 {
		errs.Add("follow_up_days", "follow_up_days must be between 0 and 365")
	}
	return errs
}

func amount(errs httpx.Errors, field string, n *json.Number) money.Amount {
	if n == nil {
		errs.Add(field, field+" is required")
		return 0
	}
	a, err := money.Parse(n.String())
	if err != nil || a < 0 || a > money.Max {
		errs.Add(field, field+" must be an amount of 0 or more with at most 2 decimals")
	}
	return a
}

// check holds the rules that need the database. id is the doctor being saved, 0 for a new one.
func (in *Input) check(ctx context.Context, s *care.Scope, id int64) error {
	errs := httpx.Errors{}
	n, err := s.Q.CountDoctorsWithRegistration(ctx, clinicdb.CountDoctorsWithRegistrationParams{
		ExceptID: id, RegistrationNumber: null.String(in.RegistrationNumber).String,
	})
	if err != nil {
		return err
	}
	if n > 0 {
		errs.Add("registration_number", "registration number is already used by another doctor")
	}
	if in.UserID != nil {
		n, err := s.Q.CountClinicLogins(ctx, clinicdb.CountClinicLoginsParams{UserID: *in.UserID, ClinicID: null.ID(&s.ClinicID)})
		if err != nil {
			return err
		}
		if n == 0 {
			errs.Add("user_id", "selected login does not exist in this clinic")
		}
		n, err = s.Q.CountDoctorsWithUser(ctx, clinicdb.CountDoctorsWithUserParams{UserID: null.ID(in.UserID), ExceptID: id})
		if err != nil {
			return err
		}
		if n > 0 {
			errs.Add("user_id", "this login is already linked to another doctor")
		}
	}
	return care.Invalid(errs)
}
