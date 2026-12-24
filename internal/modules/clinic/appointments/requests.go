package appointments

import (
	"context"
	"errors"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/modules/clinic/doctors"
	"hms_backend/internal/store/clinicdb"
)

var (
	types    = []string{"new_visit", "follow_up"}
	sources  = []string{"walk_in", "phone", "online"}
	statuses = []string{"booked", "checked_in", "in_consultation", "completed", "cancelled", "no_show"}
)

// Input is the POST and PUT body (§C4.1). Without a start time the patient only gets a token on the day.
type Input struct {
	PatientID *int64  `json:"patient_id"`
	DoctorID  *int64  `json:"doctor_id"`
	Date      *string `json:"appointment_date"`
	StartTime *string `json:"start_time"`
	EndTime   *string `json:"end_time"`
	Type      *string `json:"type"`
	Source    *string `json:"source"`
	Reason    *string `json:"reason"`

	date       time.Time
	start, end *int
}

func (in *Input) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if in.PatientID == nil {
		errs.Add("patient_id", "patient_id is required")
	}
	if in.DoctorID == nil {
		errs.Add("doctor_id", "doctor_id is required")
	}
	if errs.Required("appointment_date", in.Date) {
		var err error
		if in.date, err = format.ParseDate(*in.Date); err != nil {
			errs.Add("appointment_date", "appointment_date must be in DD-MM-YYYY format")
		}
	}
	clock := func(field string, v *string) *int {
		if v == nil {
			return nil
		}
		m, ok := care.ParseClock(*v)
		if !ok {
			errs.Add(field, field+" must be in HH:mm format")
		}
		return &m
	}
	in.start, in.end = clock("start_time", in.StartTime), clock("end_time", in.EndTime)
	if in.start == nil && in.end != nil {
		errs.Add("start_time", "start_time is required with end_time")
	}
	errs.OneOf("type", in.Type, types...)
	errs.OneOf("source", in.Source, sources...)
	errs.MaxLen("reason", in.Reason, 255)
	return errs
}

func (in *Input) kind(def clinicdb.AppointmentType) clinicdb.AppointmentType {
	if in.Type == nil {
		return def
	}
	return clinicdb.AppointmentType(*in.Type)
}

func (in *Input) from(def clinicdb.AppointmentSource) clinicdb.AppointmentSource {
	if in.Source == nil {
		return def
	}
	return clinicdb.AppointmentSource(*in.Source)
}

// check decides whether the booking fits the doctor's day and fills in end_time. old is the
// appointment being changed: when its doctor and time stay the same, only the rest is checked.
// The scope must be locked.
func (in *Input) check(ctx context.Context, s *care.Scope, old *clinicdb.ListAppointmentsRow) error {
	errs := httpx.Errors{}
	patients, err := s.Q.ListPatients(ctx, clinicdb.ListPatientsParams{ID: null.ID(in.PatientID), Limit: 1})
	if err != nil {
		return err
	}
	if len(patients) == 0 {
		errs.Add("patient_id", "patient not found")
	}
	if old != nil && in.sameTime(*old) {
		return care.Invalid(errs)
	}
	d, err := doctors.Find(ctx, s, *in.DoctorID)
	var notFound *httpx.Error
	if errors.As(err, &notFound) || (err == nil && !d.IsActive) {
		errs.Add("doctor_id", "doctor not found or inactive")
	} else if err != nil {
		return err
	}
	if in.date.Before(s.Today) {
		errs.Add("appointment_date", "appointment_date cannot be in the past")
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}

	except := int64(0)
	if old != nil {
		except = old.ID
	}
	day, err := loadDay(ctx, s, *in.DoctorID, in.date, except)
	if err != nil {
		return err
	}
	if day.onLeave {
		return httpx.FieldError("appointment_date", "the doctor is on leave on this date")
	}
	if len(day.sessions) == 0 {
		return httpx.FieldError("appointment_date", "the doctor has no schedule on this day")
	}
	if in.start == nil {
		return nil
	}
	i := day.sessionAt(*in.start)
	if i < 0 {
		return httpx.FieldError("start_time", "this time is outside the doctor's schedule")
	}
	one := day.sessions[i]
	if in.end == nil {
		end := min(*in.start+one.slot, one.end)
		in.end = &end
	}
	at := span{*in.start, *in.end}
	switch {
	case at.end <= at.start:
		return httpx.FieldError("end_time", "end_time must be after start_time")
	case at.end > one.end:
		return httpx.FieldError("end_time", "this time is outside the doctor's schedule")
	case at.start <= day.before:
		return httpx.FieldError("start_time", "this time has already passed")
	case hits(day.leaves, at):
		return httpx.FieldError("start_time", "the doctor is on leave at this time")
	case hits(day.taken, at):
		return httpx.Conflict(httpx.CodeSlotTaken, "this slot was just booked by someone else")
	case one.full():
		return httpx.FieldError("start_time", "this session has reached its patient limit")
	}
	return nil
}

func (in *Input) sameTime(a clinicdb.ListAppointmentsRow) bool {
	if *in.DoctorID != a.DoctorID || !in.date.Equal(a.AppointmentDate) || care.NullDBClock(in.start).Valid != a.StartTime.Valid {
		return false
	}
	if in.start == nil {
		return true
	}
	if in.end == nil && a.EndTime.Valid && *in.start == care.FromDBClock(a.StartTime.String) {
		end := care.FromDBClock(a.EndTime.String)
		in.end = &end
	}
	return in.end != nil && a.EndTime.Valid && *in.start == care.FromDBClock(a.StartTime.String) && *in.end == care.FromDBClock(a.EndTime.String)
}
