package doctors

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

type Controller struct {
	db *database.DB
}

// Index GET /doctors?search=&is_active=&specialization=
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	active, spec := lq.Bool("is_active"), lq.Text("specialization")
	return care.List(w, r, c.db, "doctors fetched", lq, func(ctx context.Context, s *care.Scope) ([]Resource, int64, error) {
		rows, err := s.Q.ListDoctors(ctx, clinicdb.ListDoctorsParams{
			IsActive: active, Specialization: spec, Search: lq.Search, Limit: lq.Limit(), Offset: lq.Offset(),
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]Resource, len(rows))
		for i, d := range rows {
			out[i] = newResource(d, s.TZ)
		}
		total, err := s.Q.CountDoctorsMatching(ctx, clinicdb.CountDoctorsMatchingParams{IsActive: active, Specialization: spec, Search: lq.Search})
		return out, total, err
	})
}

func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "doctor fetched", func(ctx context.Context, s *care.Scope) (Detail, error) {
		return detail(ctx, s, id)
	})
}

func (c *Controller) Store(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return care.Created(w, r, c.db, "doctor created", func(ctx context.Context, s *care.Scope) (Detail, error) {
		if err := s.Lock(ctx); err != nil {
			return Detail{}, err
		}
		if err := in.check(ctx, s, 0); err != nil {
			return Detail{}, err
		}
		active := in.IsActive == nil || *in.IsActive
		if active {
			if err := checkLimit(ctx, s); err != nil {
				return Detail{}, err
			}
		}
		id, err := s.Q.CreateDoctor(ctx, clinicdb.CreateDoctorParams{
			UserID: null.ID(in.UserID), Name: null.String(in.Name).String, PhoneNumber: null.String(in.PhoneNumber), Email: null.String(in.Email),
			Specialization: null.String(in.Specialization), Qualification: null.String(in.Qualification),
			RegistrationNumber: null.String(in.RegistrationNumber), ConsultationFee: in.fee.String(), FollowUpFee: in.followUpFee.String(),
			FollowUpDays: *in.FollowUpDays, IsActive: active, Now: s.Now, Actor: s.Actor,
		})
		if err != nil {
			return Detail{}, err
		}
		return detail(ctx, s, id)
	})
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
	return care.OK(w, r, c.db, "doctor updated", func(ctx context.Context, s *care.Scope) (Detail, error) {
		d, err := lockAndFind(ctx, s, id)
		if err != nil {
			return Detail{}, err
		}
		if err := in.check(ctx, s, id); err != nil {
			return Detail{}, err
		}
		active := d.IsActive
		if in.IsActive != nil {
			active = *in.IsActive
		}
		if active && !d.IsActive {
			if err := checkLimit(ctx, s); err != nil {
				return Detail{}, err
			}
		}
		err = s.Q.UpdateDoctor(ctx, clinicdb.UpdateDoctorParams{
			ID: id, UserID: null.ID(in.UserID), Name: null.String(in.Name).String, PhoneNumber: null.String(in.PhoneNumber), Email: null.String(in.Email),
			Specialization: null.String(in.Specialization), Qualification: null.String(in.Qualification),
			RegistrationNumber: null.String(in.RegistrationNumber), ConsultationFee: in.fee.String(), FollowUpFee: in.followUpFee.String(),
			FollowUpDays: *in.FollowUpDays, IsActive: active, Now: s.Now, Actor: s.Actor,
		})
		if err != nil {
			return Detail{}, err
		}
		return detail(ctx, s, id)
	})
}

// SetStatus PATCH /doctors/{id}/status
func (c *Controller) SetStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		IsActive *bool `json:"is_active"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.IsActive == nil {
		return httpx.FieldError("is_active", "is_active is required")
	}
	msg := "doctor deactivated"
	if *in.IsActive {
		msg = "doctor activated"
	}
	return care.OK(w, r, c.db, msg, func(ctx context.Context, s *care.Scope) (Resource, error) {
		d, err := lockAndFind(ctx, s, id)
		if err != nil {
			return Resource{}, err
		}
		if *in.IsActive && !d.IsActive {
			if err := checkLimit(ctx, s); err != nil {
				return Resource{}, err
			}
		}
		err = s.Q.SetDoctorActive(ctx, clinicdb.SetDoctorActiveParams{ID: id, IsActive: *in.IsActive, Now: s.Now, Actor: s.Actor})
		if err != nil {
			return Resource{}, err
		}
		d, err = Find(ctx, s, id)
		return newResource(d, s.TZ), err
	})
}

// Destroy soft-deletes a doctor nobody is booked with or waiting for.
func (c *Controller) Destroy(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "doctor deleted", func(ctx context.Context, s *care.Scope) (any, error) {
		if _, err := lockAndFind(ctx, s, id); err != nil {
			return nil, err
		}
		n, err := s.Q.CountAppointments(ctx, clinicdb.CountAppointmentsParams{
			DoctorID: null.ID(&id), FromDate: null.Time(s.Today), Status: sql.NullString{String: "booked", Valid: true},
		})
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, httpx.Conflict(httpx.CodeConflict, fmt.Sprintf("the doctor has %d upcoming booked appointment(s); cancel or move them first", n))
		}
		n, err = s.Q.CountOpenTokens(ctx, clinicdb.CountOpenTokensParams{QueueDate: s.Today, DoctorID: null.ID(&id)})
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, httpx.Conflict(httpx.CodeConflict, "the doctor still has patients in today's queue")
		}
		return nil, s.Q.SoftDeleteDoctor(ctx, clinicdb.SoftDeleteDoctorParams{ID: id, Now: null.Time(s.Now), Actor: s.Actor})
	})
}

// ---------- helpers ----------

// Find returns a doctor that is not deleted.
func Find(ctx context.Context, s *care.Scope, id int64) (clinicdb.ListDoctorsRow, error) {
	rows, err := s.Q.ListDoctors(ctx, clinicdb.ListDoctorsParams{ID: null.ID(&id), Limit: 1})
	if err != nil {
		return clinicdb.ListDoctorsRow{}, err
	}
	if len(rows) == 0 {
		return clinicdb.ListDoctorsRow{}, httpx.NotFound("doctor not found")
	}
	return rows[0], nil
}

func lockAndFind(ctx context.Context, s *care.Scope, id int64) (clinicdb.ListDoctorsRow, error) {
	if err := s.Lock(ctx); err != nil {
		return clinicdb.ListDoctorsRow{}, err
	}
	return Find(ctx, s, id)
}

func detail(ctx context.Context, s *care.Scope, id int64) (Detail, error) {
	d, err := Find(ctx, s, id)
	if err != nil {
		return Detail{}, err
	}
	rows, err := schedules(ctx, s, id)
	return Detail{Resource: newResource(d, s.TZ), Schedules: rows}, err
}

// checkLimit refuses one more active doctor than the plan allows.
func checkLimit(ctx context.Context, s *care.Scope) error {
	limit, err := s.Q.GetDoctorLimit(ctx, s.ClinicID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if !limit.Valid {
		return nil
	}
	n, err := s.Q.CountActiveDoctors(ctx)
	if err != nil {
		return err
	}
	if n >= int64(limit.Int32) {
		return httpx.Conflict(httpx.CodePlanLimitReached, fmt.Sprintf("the plan allows %d active doctor(s)", limit.Int32))
	}
	return nil
}
