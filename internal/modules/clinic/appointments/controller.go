package appointments

import (
	"context"
	"net/http"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/modules/clinic/doctors"
	"hms_backend/internal/modules/clinic/queue"
	"hms_backend/internal/store/clinicdb"
)

type Controller struct {
	db *database.DB
}

// Slots GET /doctors/{id}/slots?date= – today when no date is given.
func (c *Controller) Slots(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	lq := httpx.NewListQuery(r, "")
	date := lq.Date("date")
	if err := lq.Err(); err != nil {
		return err
	}
	return care.OK(w, r, c.db, "slots fetched", func(ctx context.Context, s *care.Scope) (DaySlots, error) {
		if _, err := doctors.Find(ctx, s, id); err != nil {
			return DaySlots{}, err
		}
		if !date.Valid {
			date = null.Time(s.Today)
		}
		d, err := loadDay(ctx, s, id, date.Time, 0)
		return DaySlots{Date: format.Date(date.Time), OnLeave: d.onLeave, Slots: d.slots()}, err
	})
}

// Index GET /appointments?date=&from=&to=&doctor_id=&patient_id=&status=&source=
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	lq, errs := httpx.NewListQuery(r, ""), httpx.Errors{}
	from, to := care.Dates(lq)
	p := clinicdb.ListAppointmentsParams{
		DoctorID: lq.ID("doctor_id"), PatientID: lq.ID("patient_id"), FromDate: from, ToDate: to,
		Status: care.OneOf(lq, errs, "status", statuses...), Source: care.OneOf(lq, errs, "source", sources...),
		Limit: lq.Limit(), Offset: lq.Offset(),
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.List(w, r, c.db, "appointments fetched", lq, func(ctx context.Context, s *care.Scope) ([]Resource, int64, error) {
		return List(ctx, s, p)
	})
}

// List returns one page and the total. Patient screens use it too.
func List(ctx context.Context, s *care.Scope, p clinicdb.ListAppointmentsParams) ([]Resource, int64, error) {
	rows, err := s.Q.ListAppointments(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Resource, len(rows))
	for i, a := range rows {
		out[i] = newResource(a, s.TZ)
	}
	total, err := s.Q.CountAppointments(ctx, clinicdb.CountAppointmentsParams{
		DoctorID: p.DoctorID, PatientID: p.PatientID, FromDate: p.FromDate, ToDate: p.ToDate, Status: p.Status, Source: p.Source,
	})
	return out, total, err
}

// Calendar GET /appointments/calendar?from=&to=&doctor_id= – how many of each status per day.
func (c *Controller) Calendar(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	from, to := care.Dates(lq)
	doctorID := lq.ID("doctor_id")
	if err := lq.Err(); err != nil {
		return err
	}
	return care.OK(w, r, c.db, "calendar fetched", func(ctx context.Context, s *care.Scope) ([]map[string]any, error) {
		rows, err := s.Q.CountAppointmentsByDay(ctx, clinicdb.CountAppointmentsByDayParams{DoctorID: doctorID, FromDate: from, ToDate: to})
		out := []map[string]any{}
		for _, row := range rows {
			date := format.Date(row.AppointmentDate)
			if len(out) == 0 || out[len(out)-1]["date"] != date {
				day := map[string]any{"date": date}
				for _, st := range statuses {
					day[st] = int64(0)
				}
				out = append(out, day)
			}
			out[len(out)-1][string(row.Status)] = row.Total
		}
		return out, err
	})
}

func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "appointment fetched", func(ctx context.Context, s *care.Scope) (Resource, error) { return get(ctx, s, id) })
}

func (c *Controller) Store(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return care.Created(w, r, c.db, "appointment created", func(ctx context.Context, s *care.Scope) (Resource, error) {
		if err := s.Lock(ctx); err != nil {
			return Resource{}, err
		}
		if err := in.check(ctx, s, nil); err != nil {
			return Resource{}, err
		}
		id, err := s.Q.CreateAppointment(ctx, clinicdb.CreateAppointmentParams{
			PatientID: *in.PatientID, DoctorID: *in.DoctorID, AppointmentDate: in.date, StartTime: care.NullDBClock(in.start), EndTime: care.NullDBClock(in.end),
			Type: in.kind(clinicdb.AppointmentTypeNewVisit), Source: in.from(clinicdb.AppointmentSourcePhone), Reason: null.String(in.Reason), Now: s.Now, Actor: s.Actor,
		})
		if err != nil {
			return Resource{}, err
		}
		return get(ctx, s, id)
	})
}

// Update PUT /appointments/{id} – reschedule or correct a booked appointment.
func (c *Controller) Update(w http.ResponseWriter, r *http.Request) error {
	var in Input
	return c.change(w, r, "appointment updated", &in, func(ctx context.Context, s *care.Scope, a clinicdb.ListAppointmentsRow) error {
		if a.Status != clinicdb.AppointmentStatusBooked {
			return httpx.FieldError("status", "only booked appointments can be changed")
		}
		if err := in.check(ctx, s, &a); err != nil {
			return err
		}
		return s.Q.UpdateAppointment(ctx, clinicdb.UpdateAppointmentParams{
			ID: a.ID, PatientID: *in.PatientID, DoctorID: *in.DoctorID, AppointmentDate: in.date, StartTime: care.NullDBClock(in.start), EndTime: care.NullDBClock(in.end),
			Type: in.kind(a.Type), Source: in.from(a.Source), Reason: null.String(in.Reason), Now: s.Now, Actor: s.Actor,
		})
	})
}

// Cancel POST /appointments/{id}/cancel – also cancels its token while the patient has not been called.
func (c *Controller) Cancel(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		CancelReason *string `json:"cancel_reason"`
	}
	return c.change(w, r, "appointment cancelled", &in, func(ctx context.Context, s *care.Scope, a clinicdb.ListAppointmentsRow) error {
		errs := httpx.Errors{}
		errs.Required("cancel_reason", in.CancelReason)
		errs.MaxLen("cancel_reason", in.CancelReason, 255)
		if errs.Any() {
			return httpx.Validation(errs)
		}
		if a.Status != clinicdb.AppointmentStatusBooked && a.Status != clinicdb.AppointmentStatusCheckedIn {
			return httpx.FieldError("status", "only booked or checked-in appointments can be cancelled")
		}
		reason := null.String(in.CancelReason)
		if a.TokenID.Valid {
			t, err := queue.Find(ctx, s, a.TokenID.Int64)
			if err != nil {
				return err
			}
			switch t.Status {
			case clinicdb.QueueStatusWaiting, clinicdb.QueueStatusSkipped:
				return queue.SetStatus(ctx, s, t, clinicdb.QueueStatusCancelled, reason) // takes the appointment along
			case clinicdb.QueueStatusCalled:
				return httpx.Conflict(httpx.CodeConflict, "the patient has already been called; skip the token first")
			}
		}
		return s.Q.SetAppointmentStatus(ctx, clinicdb.SetAppointmentStatusParams{
			ID: a.ID, Status: clinicdb.AppointmentStatusCancelled, CancelReason: reason, Now: s.Now, Actor: s.Actor,
		})
	})
}

// NoShow POST /appointments/{id}/no-show
func (c *Controller) NoShow(w http.ResponseWriter, r *http.Request) error {
	return c.change(w, r, "appointment marked no-show", nil, func(ctx context.Context, s *care.Scope, a clinicdb.ListAppointmentsRow) error {
		if a.Status != clinicdb.AppointmentStatusBooked {
			return httpx.FieldError("status", "only booked appointments can be marked no-show")
		}
		return s.Q.SetAppointmentStatus(ctx, clinicdb.SetAppointmentStatusParams{ID: a.ID, Status: clinicdb.AppointmentStatusNoShow, Now: s.Now, Actor: s.Actor})
	})
}

// CheckIn POST /appointments/{id}/check-in – answers with the queue token.
func (c *Controller) CheckIn(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Priority int16 `json:"priority"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	errs := httpx.Errors{}
	if queue.CheckPriority(errs, in.Priority); errs.Any() {
		return httpx.Validation(errs)
	}
	return care.Created(w, r, c.db, "checked in", func(ctx context.Context, s *care.Scope) (queue.Resource, error) {
		if err := s.Lock(ctx); err != nil {
			return queue.Resource{}, err
		}
		a, err := find(ctx, s, id)
		if err != nil {
			return queue.Resource{}, err
		}
		if a.Status != clinicdb.AppointmentStatusBooked {
			return queue.Resource{}, httpx.FieldError("status", "only booked appointments can be checked in")
		}
		if !a.AppointmentDate.Equal(s.Today) {
			return queue.Resource{}, httpx.FieldError("appointment_date", "only today's appointments can be checked in")
		}
		t, err := queue.CheckIn(ctx, s, a.PatientID, a.DoctorID, in.Priority, &a.ID)
		if err != nil {
			return queue.Resource{}, err
		}
		return t, s.Q.SetAppointmentStatus(ctx, clinicdb.SetAppointmentStatusParams{ID: a.ID, Status: clinicdb.AppointmentStatusCheckedIn, Now: s.Now, Actor: s.Actor})
	})
}

// Destroy removes a wrong entry; anything that reached the queue stays.
func (c *Controller) Destroy(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "appointment deleted", func(ctx context.Context, s *care.Scope) (any, error) {
		if err := s.Lock(ctx); err != nil {
			return nil, err
		}
		a, err := find(ctx, s, id)
		if err != nil {
			return nil, err
		}
		if (a.Status != clinicdb.AppointmentStatusBooked && a.Status != clinicdb.AppointmentStatusCancelled) || a.TokenID.Valid {
			return nil, httpx.Conflict(httpx.CodeConflict, "only booked or cancelled appointments without a queue token can be deleted")
		}
		return nil, s.Q.SoftDeleteAppointment(ctx, clinicdb.SoftDeleteAppointmentParams{ID: id, Now: null.Time(s.Now), Actor: s.Actor})
	})
}

// change decodes the body (when there is one), then runs fn on the locked appointment and answers with the result.
func (c *Controller) change(w http.ResponseWriter, r *http.Request, msg string, body any,
	fn func(ctx context.Context, s *care.Scope, a clinicdb.ListAppointmentsRow) error,
) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if body != nil {
		if err := httpx.Decode(w, r, body); err != nil {
			return err
		}
	}
	return care.OK(w, r, c.db, msg, func(ctx context.Context, s *care.Scope) (Resource, error) {
		if err := s.Lock(ctx); err != nil {
			return Resource{}, err
		}
		a, err := find(ctx, s, id)
		if err != nil {
			return Resource{}, err
		}
		if err := fn(ctx, s, a); err != nil {
			return Resource{}, err
		}
		return get(ctx, s, id)
	})
}

func find(ctx context.Context, s *care.Scope, id int64) (clinicdb.ListAppointmentsRow, error) {
	rows, err := s.Q.ListAppointments(ctx, clinicdb.ListAppointmentsParams{ID: null.ID(&id), Limit: 1})
	if err == nil && len(rows) == 0 {
		err = httpx.NotFound("appointment not found")
	}
	if err != nil {
		return clinicdb.ListAppointmentsRow{}, err
	}
	return rows[0], nil
}

func get(ctx context.Context, s *care.Scope, id int64) (Resource, error) {
	a, err := find(ctx, s, id)
	return newResource(a, s.TZ), err
}
