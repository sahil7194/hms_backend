package patients

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/clinic/appointments"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/modules/clinic/consultations"
	"hms_backend/internal/store/clinicdb"
)

type Controller struct {
	db *database.DB
}

// Index GET /patients?search=&phone_number=&gender=&sort=
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	lq, errs := httpx.NewListQuery(r, "-created_at", "full_name", "last_visit_date", "created_at"), httpx.Errors{}
	p := clinicdb.ListPatientsParams{
		PhoneNumber: lq.Text("phone_number"), Gender: care.OneOf(lq, errs, "gender", genders...),
		Search: lq.Search, PhoneDigits: phoneDigits(lq.Search.String), Sort: lq.Sort(), Limit: lq.Limit(), Offset: lq.Offset(),
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.List(w, r, c.db, "patients fetched", lq, func(ctx context.Context, s *care.Scope) ([]Resource, int64, error) {
		rows, err := s.Q.ListPatients(ctx, p)
		if err != nil {
			return nil, 0, err
		}
		out := make([]Resource, len(rows))
		for i, row := range rows {
			out[i] = newResource(row, s)
		}
		total, err := s.Q.CountPatientsMatching(ctx, clinicdb.CountPatientsMatchingParams{
			PhoneNumber: p.PhoneNumber, Gender: p.Gender, Search: p.Search, PhoneDigits: p.PhoneDigits,
		})
		return out, total, err
	})
}

// phoneDigits is the search text as a phone number, when it looks like the start of one.
func phoneDigits(search string) sql.NullString {
	d := strings.NewReplacer(" ", "", "-", "", "+", "").Replace(search)
	if len(d) < 3 || strings.Trim(d, "0123456789") != "" {
		return sql.NullString{}
	}
	return sql.NullString{String: d, Valid: true}
}

func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "patient fetched", func(ctx context.Context, s *care.Scope) (Detail, error) {
		return detail(ctx, s, clinicdb.ListPatientsParams{ID: null.ID(&id)})
	})
}

// ByCode GET /patients/by-code/{patient_code}
func (c *Controller) ByCode(w http.ResponseWriter, r *http.Request) error {
	code := r.PathValue("patient_code")
	return care.OK(w, r, c.db, "patient fetched", func(ctx context.Context, s *care.Scope) (Detail, error) {
		return detail(ctx, s, clinicdb.ListPatientsParams{PatientCode: sql.NullString{String: strings.TrimSpace(code), Valid: true}})
	})
}

// Store POST /patients. A similar patient is no error; meta.possible_duplicates tells reception about it.
func (c *Controller) Store(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	similar := []Duplicate{}
	out, err := care.Do(r, c.db, func(ctx context.Context, s *care.Scope) (Detail, error) {
		if err := in.checkBirth(s.Today); err != nil {
			return Detail{}, err
		}
		code, err := nextCode(ctx, s)
		if err != nil {
			return Detail{}, err
		}
		p := in.params(s)
		id, err := s.Q.CreatePatient(ctx, clinicdb.CreatePatientParams{
			PatientCode: code, FirstName: p.FirstName, LastName: p.LastName, Gender: p.Gender, DateOfBirth: p.DateOfBirth, AgeYears: p.AgeYears,
			PhoneNumber: p.PhoneNumber, Email: p.Email, BloodGroup: p.BloodGroup, Address: p.Address, City: p.City, PinCode: p.PinCode,
			AbhaNumber: p.AbhaNumber, EmergencyContactName: p.EmergencyContactName, EmergencyContactPhone: p.EmergencyContactPhone,
			Allergies: p.Allergies, Notes: p.Notes, Now: p.Now, Actor: p.Actor,
		})
		if err != nil {
			return Detail{}, err
		}
		rows, err := s.Q.ListPossibleDuplicates(ctx, clinicdb.ListPossibleDuplicatesParams{
			ID: id, PhoneNumber: p.PhoneNumber, FirstName: p.FirstName, LastName: p.LastName,
		})
		if err != nil {
			return Detail{}, err
		}
		for _, d := range rows {
			similar = append(similar, Duplicate{ID: d.ID, PatientCode: d.PatientCode, FullName: care.FullName(d.FirstName, d.LastName), PhoneNumber: &d.PhoneNumber.String})
		}
		return detail(ctx, s, clinicdb.ListPatientsParams{ID: null.ID(&id)})
	})
	if err != nil {
		return err
	}
	httpx.WithMeta(w, http.StatusCreated, "patient created", out, map[string]any{"possible_duplicates": similar})
	return nil
}

func (c *Controller) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in Input
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return care.OK(w, r, c.db, "patient updated", func(ctx context.Context, s *care.Scope) (Detail, error) {
		if err := in.checkBirth(s.Today); err != nil {
			return Detail{}, err
		}
		p := in.params(s)
		p.ID = id
		if n, err := s.Q.UpdatePatient(ctx, p); err != nil || n == 0 {
			return Detail{}, notFound(err)
		}
		return detail(ctx, s, clinicdb.ListPatientsParams{ID: null.ID(&id)})
	})
}

// Destroy soft-deletes a patient who was never seen and is not expected.
func (c *Controller) Destroy(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "patient deleted", func(ctx context.Context, s *care.Scope) (any, error) {
		if err := s.Lock(ctx); err != nil {
			return nil, err
		}
		visits, err := s.Q.CountConsultations(ctx, clinicdb.CountConsultationsParams{PatientID: null.ID(&id)})
		if err != nil {
			return nil, err
		}
		if visits > 0 {
			return nil, httpx.Conflict(httpx.CodeConflict, "the patient has consultations and cannot be deleted")
		}
		booked, err := s.Q.CountAppointments(ctx, clinicdb.CountAppointmentsParams{
			PatientID: null.ID(&id), FromDate: null.Time(s.Today), Status: sql.NullString{String: string(clinicdb.AppointmentStatusBooked), Valid: true},
		})
		if err != nil {
			return nil, err
		}
		open, err := s.Q.CountOpenTokens(ctx, clinicdb.CountOpenTokensParams{QueueDate: s.Today, PatientID: null.ID(&id)})
		if err != nil {
			return nil, err
		}
		if booked+open > 0 {
			return nil, httpx.Conflict(httpx.CodeConflict, "the patient has an upcoming appointment or is in today's queue; cancel that first")
		}
		if n, err := s.Q.SoftDeletePatient(ctx, clinicdb.SoftDeletePatientParams{ID: id, Now: null.Time(s.Now), Actor: s.Actor}); err != nil || n == 0 {
			return nil, notFound(err)
		}
		return nil, nil
	})
}

// Consultations GET /patients/{id}/consultations – newest first.
func (c *Controller) Consultations(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	lq := httpx.NewListQuery(r, "")
	return care.List(w, r, c.db, "consultations fetched", lq, func(ctx context.Context, s *care.Scope) ([]consultations.Resource, int64, error) {
		if _, err := find(ctx, s, id); err != nil {
			return nil, 0, err
		}
		return consultations.List(ctx, s, clinicdb.ListConsultationsParams{PatientID: null.ID(&id), Limit: lq.Limit(), Offset: lq.Offset()})
	})
}

// Appointments GET /patients/{id}/appointments?status= – newest first.
func (c *Controller) Appointments(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	lq := httpx.NewListQuery(r, "")
	status := lq.Text("status")
	return care.List(w, r, c.db, "appointments fetched", lq, func(ctx context.Context, s *care.Scope) ([]appointments.Resource, int64, error) {
		if _, err := find(ctx, s, id); err != nil {
			return nil, 0, err
		}
		return appointments.List(ctx, s, clinicdb.ListAppointmentsParams{
			PatientID: null.ID(&id), Status: status, NewestFirst: true, Limit: lq.Limit(), Offset: lq.Offset(),
		})
	})
}

// Vitals GET /patients/{id}/vitals
func (c *Controller) Vitals(w http.ResponseWriter, r *http.Request) error {
	return history(c, w, r, "vitals fetched", consultations.PatientVitals)
}

// Prescriptions GET /patients/{id}/prescriptions
func (c *Controller) Prescriptions(w http.ResponseWriter, r *http.Request) error {
	return history(c, w, r, "prescriptions fetched", consultations.PatientItems)
}

func history[T any](c *Controller, w http.ResponseWriter, r *http.Request, msg string, fn func(ctx context.Context, s *care.Scope, id int64) (T, error)) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, msg, func(ctx context.Context, s *care.Scope) (T, error) {
		if _, err := find(ctx, s, id); err != nil {
			var zero T
			return zero, err
		}
		return fn(ctx, s, id)
	})
}

// ---------- helpers ----------

func find(ctx context.Context, s *care.Scope, id int64) (clinicdb.ListPatientsRow, error) {
	return findOne(ctx, s, clinicdb.ListPatientsParams{ID: null.ID(&id)})
}

func findOne(ctx context.Context, s *care.Scope, p clinicdb.ListPatientsParams) (clinicdb.ListPatientsRow, error) {
	p.Limit = 1
	rows, err := s.Q.ListPatients(ctx, p)
	if err != nil || len(rows) == 0 {
		return clinicdb.ListPatientsRow{}, notFound(err)
	}
	return rows[0], nil
}

// notFound is err, or a 404 when the query worked and found nothing.
func notFound(err error) error {
	if err != nil {
		return err
	}
	return httpx.NotFound("patient not found")
}

func detail(ctx context.Context, s *care.Scope, p clinicdb.ListPatientsParams) (Detail, error) {
	row, err := findOne(ctx, s, p)
	if err != nil {
		return Detail{}, err
	}
	out := Detail{Resource: newResource(row, s)}
	tokens, err := s.Q.ListTokens(ctx, clinicdb.ListTokensParams{
		PatientID: null.ID(&row.ID), FromDate: null.Time(s.Today), ToDate: null.Time(s.Today), Limit: care.All,
	})
	if err != nil {
		return Detail{}, err
	}
	for _, t := range tokens {
		switch t.Status {
		case clinicdb.QueueStatusWaiting, clinicdb.QueueStatusCalled, clinicdb.QueueStatusInConsultation:
			out.OpenQueueToken = &OpenToken{ID: t.ID, TokenNumber: t.TokenNumber, Status: string(t.Status)}
			out.OpenQueueToken.Doctor.ID, out.OpenQueueToken.Doctor.Name = t.DoctorID, t.DoctorName
		}
	}
	out.UpcomingAppointments, _, err = appointments.List(ctx, s, clinicdb.ListAppointmentsParams{
		PatientID: null.ID(&row.ID), FromDate: null.Time(s.Today), Limit: care.All,
		Status: sql.NullString{String: string(clinicdb.AppointmentStatusBooked), Valid: true},
	})
	return out, err
}

// nextCode is the clinic's prefix and the next number. Numbers already used, e.g. by imported records, are skipped.
func nextCode(ctx context.Context, s *care.Scope) (string, error) {
	set, err := s.Q.GetSettings(ctx)
	if err != nil {
		return "", err
	}
	next := `SELECT nextval('patient_code_seq')`
	if s.SQLite {
		next = `INSERT INTO patient_code_seq DEFAULT VALUES RETURNING id`
	}
	for {
		var n int64
		if err := s.Tx.QueryRowContext(ctx, next).Scan(&n); err != nil {
			return "", fmt.Errorf("next patient code: %w", err)
		}
		code := fmt.Sprintf("%s%06d", set.PatientCodePrefix, n)
		used, err := s.Q.CountPatientCodes(ctx, code)
		if err != nil || used == 0 {
			return code, err
		}
	}
}

func (in *Input) params(s *care.Scope) clinicdb.UpdatePatientParams {
	p := clinicdb.UpdatePatientParams{
		FirstName: null.String(in.FirstName).String, LastName: null.String(in.LastName),
		Gender: clinicdb.NullGender{Gender: clinicdb.Gender(*in.Gender), Valid: true}, AgeYears: null.Int16(in.AgeYears),
		PhoneNumber: null.String(in.PhoneNumber), Email: null.String(in.Email), BloodGroup: null.String(in.BloodGroup),
		Address: null.String(in.Address), City: null.String(in.City), PinCode: null.String(in.PinCode), AbhaNumber: null.String(in.AbhaNumber),
		EmergencyContactName: null.String(in.EmergencyContactName), EmergencyContactPhone: null.String(in.EmergencyContactPhone),
		Allergies: null.String(in.Allergies), Notes: null.String(in.Notes), Now: s.Now, Actor: s.Actor,
	}
	if in.dob != nil { // the age follows from it
		p.DateOfBirth, p.AgeYears = null.Time(*in.dob), sql.NullInt16{}
	}
	return p
}
