package queue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/modules/clinic/doctors"
	"hms_backend/internal/store/clinicdb"
)

// allowed is the §C5.4 table. completed and cancelled are final.
var allowed = map[clinicdb.QueueStatus][]clinicdb.QueueStatus{
	clinicdb.QueueStatusWaiting:        {clinicdb.QueueStatusCalled, clinicdb.QueueStatusSkipped, clinicdb.QueueStatusCancelled},
	clinicdb.QueueStatusCalled:         {clinicdb.QueueStatusInConsultation, clinicdb.QueueStatusSkipped, clinicdb.QueueStatusWaiting},
	clinicdb.QueueStatusSkipped:        {clinicdb.QueueStatusWaiting},
	clinicdb.QueueStatusInConsultation: {clinicdb.QueueStatusCompleted},
}

// Find returns one token. Lock the scope first when it is about to change.
func Find(ctx context.Context, s *care.Scope, id int64) (clinicdb.ListTokensRow, error) {
	rows, err := s.Q.ListTokens(ctx, clinicdb.ListTokensParams{ID: null.ID(&id), Limit: 1})
	if err == nil && len(rows) == 0 {
		err = httpx.NotFound("token not found")
	}
	if err != nil {
		return clinicdb.ListTokensRow{}, err
	}
	return rows[0], nil
}

// CheckIn gives a patient today's next token for a doctor. The scope must be locked.
func CheckIn(ctx context.Context, s *care.Scope, patientID, doctorID int64, priority int16, appointmentID *int64) (Resource, error) {
	errs := httpx.Errors{}
	patients, err := s.Q.ListPatients(ctx, clinicdb.ListPatientsParams{ID: null.ID(&patientID), Limit: 1})
	if err != nil {
		return Resource{}, err
	}
	if len(patients) == 0 {
		errs.Add("patient_id", "patient not found")
	}
	if err := activeDoctor(ctx, s, doctorID, errs); err != nil {
		return Resource{}, err
	}
	if errs.Any() {
		return Resource{}, httpx.Validation(errs)
	}
	if err := noOpenToken(ctx, s, clinicdb.CountOpenTokensParams{QueueDate: s.Today, DoctorID: null.ID(&doctorID), PatientID: null.ID(&patientID)}); err != nil {
		return Resource{}, err
	}
	number, err := nextNumber(ctx, s, doctorID, s.Today)
	if err != nil {
		return Resource{}, err
	}
	id, err := s.Q.CreateToken(ctx, clinicdb.CreateTokenParams{
		QueueDate: s.Today, DoctorID: doctorID, PatientID: patientID, AppointmentID: null.ID(appointmentID),
		TokenNumber: number, Priority: priority, Now: s.Now, Actor: s.Actor,
	})
	if err != nil {
		return Resource{}, err
	}
	return get(ctx, s, id)
}

// SetStatus moves a token, stamps its times and carries the linked appointment along (§C5.4).
// It does not check the transition table; reason is stored on an appointment that gets cancelled.
func SetStatus(ctx context.Context, s *care.Scope, t clinicdb.ListTokensRow, to clinicdb.QueueStatus, reason sql.NullString) error {
	p := clinicdb.SetTokenStatusParams{
		ID: t.ID, Status: to, CalledAt: t.CalledAt, StartedAt: t.StartedAt, CompletedAt: t.CompletedAt, Now: s.Now, Actor: s.Actor,
	}
	appointment := clinicdb.AppointmentStatus("")
	switch to {
	case clinicdb.QueueStatusWaiting:
		p.CalledAt = sql.NullTime{}
	case clinicdb.QueueStatusCalled:
		p.CalledAt = null.Time(s.Now)
	case clinicdb.QueueStatusInConsultation:
		if !p.CalledAt.Valid {
			p.CalledAt = null.Time(s.Now)
		}
		if !p.StartedAt.Valid {
			p.StartedAt = null.Time(s.Now)
		}
		appointment = clinicdb.AppointmentStatusInConsultation
	case clinicdb.QueueStatusCompleted:
		p.CompletedAt = null.Time(s.Now)
		appointment = clinicdb.AppointmentStatusCompleted
	case clinicdb.QueueStatusCancelled:
		appointment = clinicdb.AppointmentStatusCancelled
	}
	if err := s.Q.SetTokenStatus(ctx, p); err != nil {
		return err
	}
	if appointment == "" || !t.AppointmentID.Valid {
		return nil
	}
	return s.Q.SetAppointmentStatus(ctx, clinicdb.SetAppointmentStatusParams{
		ID: t.AppointmentID.Int64, Status: appointment, CancelReason: reason, Now: s.Now, Actor: s.Actor,
	})
}

// nextNumber takes the doctor's next number for a day. With token_reset = daily_clinic all
// doctors share one run, so it continues from the highest number given out that day.
func nextNumber(ctx context.Context, s *care.Scope, doctorID int64, date time.Time) (int32, error) {
	set, err := s.Q.GetSettings(ctx)
	if err != nil {
		return 0, err
	}
	rows, err := s.Q.ListQueueCounters(ctx, date)
	if err != nil {
		return 0, err
	}
	next := lastNumber(rows, doctorID, set.TokenReset == sharedCounter) + 1
	return next, s.Q.SetQueueCounter(ctx, clinicdb.SetQueueCounterParams{DoctorID: doctorID, QueueDate: date, LastToken: next})
}

const sharedCounter = "daily_clinic"

func lastNumber(rows []clinicdb.ListQueueCountersRow, doctorID int64, shared bool) int32 {
	last := int32(0)
	for _, r := range rows {
		if shared || r.DoctorID == doctorID {
			last = max(last, r.LastToken)
		}
	}
	return last
}

func activeDoctor(ctx context.Context, s *care.Scope, id int64, errs httpx.Errors) error {
	d, err := doctors.Find(ctx, s, id)
	var e *httpx.Error
	if errors.As(err, &e) || (err == nil && !d.IsActive) {
		errs.Add("doctor_id", "doctor not found or inactive")
		return nil
	}
	return err
}

func noOpenToken(ctx context.Context, s *care.Scope, p clinicdb.CountOpenTokensParams) error {
	n, err := s.Q.CountOpenTokens(ctx, p)
	if err == nil && n > 0 {
		return httpx.Conflict(httpx.CodeConflict, "patient already has an open token with this doctor today")
	}
	return err
}

func changeStatus(ctx context.Context, s *care.Scope, id int64, to clinicdb.QueueStatus) (Resource, error) {
	if err := s.Lock(ctx); err != nil {
		return Resource{}, err
	}
	t, err := Find(ctx, s, id)
	if err != nil {
		return Resource{}, err
	}
	if !slices.Contains(allowed[t.Status], to) {
		return Resource{}, httpx.FieldError("status", fmt.Sprintf("cannot move a token from %s to %s", t.Status, to))
	}
	if err := SetStatus(ctx, s, t, to, sql.NullString{}); err != nil {
		return Resource{}, err
	}
	return get(ctx, s, id)
}

func callNext(ctx context.Context, s *care.Scope, doctorID int64) (*Resource, error) {
	if err := s.Lock(ctx); err != nil {
		return nil, err
	}
	rows, err := s.Q.ListTokens(ctx, clinicdb.ListTokensParams{
		DoctorID: null.ID(&doctorID), FromDate: null.Time(s.Today), ToDate: null.Time(s.Today),
		Status: sql.NullString{String: string(clinicdb.QueueStatusWaiting), Valid: true}, Limit: 1,
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	if err := SetStatus(ctx, s, rows[0], clinicdb.QueueStatusCalled, sql.NullString{}); err != nil {
		return nil, err
	}
	t, err := get(ctx, s, rows[0].ID)
	return &t, err
}

// moveDoctor sends a waiting patient to another doctor, at the end of that doctor's numbers.
func moveDoctor(ctx context.Context, s *care.Scope, id, doctorID int64) (Resource, error) {
	if err := s.Lock(ctx); err != nil {
		return Resource{}, err
	}
	t, err := Find(ctx, s, id)
	if err != nil {
		return Resource{}, err
	}
	errs := httpx.Errors{}
	switch {
	case t.Status != clinicdb.QueueStatusWaiting:
		errs.Add("doctor_id", "only a waiting token can move to another doctor")
	case t.DoctorID == doctorID:
		errs.Add("doctor_id", "the token is already with this doctor")
	default:
		if err := activeDoctor(ctx, s, doctorID, errs); err != nil {
			return Resource{}, err
		}
	}
	if errs.Any() {
		return Resource{}, httpx.Validation(errs)
	}
	if err := noOpenToken(ctx, s, clinicdb.CountOpenTokensParams{QueueDate: t.QueueDate, DoctorID: null.ID(&doctorID), PatientID: null.ID(&t.PatientID)}); err != nil {
		return Resource{}, err
	}
	number, err := nextNumber(ctx, s, doctorID, t.QueueDate)
	if err != nil {
		return Resource{}, err
	}
	if err := s.Q.MoveToken(ctx, clinicdb.MoveTokenParams{ID: id, DoctorID: doctorID, TokenNumber: number, Now: s.Now, Actor: s.Actor}); err != nil {
		return Resource{}, err
	}
	return get(ctx, s, id)
}

func get(ctx context.Context, s *care.Scope, id int64) (Resource, error) {
	t, err := Find(ctx, s, id)
	return newResource(t, s), err
}
