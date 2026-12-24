package doctors

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

// LeaveInput is the POST and PUT body (§C2.5). No times is the full day.
type LeaveInput struct {
	LeaveDate *string `json:"leave_date"`
	StartTime *string `json:"start_time"`
	EndTime   *string `json:"end_time"`
	Reason    *string `json:"reason"`

	date       time.Time
	start, end *int
}

func (in *LeaveInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("leave_date", in.LeaveDate) {
		var err error
		if in.date, err = format.ParseDate(*in.LeaveDate); err != nil {
			errs.Add("leave_date", "leave_date must be in DD-MM-YYYY format")
		}
	}
	switch {
	case in.StartTime == nil && in.EndTime == nil:
	case in.StartTime == nil:
		errs.Add("start_time", "give both a start and an end time, or neither for a full day")
	case in.EndTime == nil:
		errs.Add("end_time", "give both a start and an end time, or neither for a full day")
	default:
		start, end := window(errs, "", in.StartTime, in.EndTime)
		in.start, in.end = &start, &end
	}
	errs.MaxLen("reason", in.Reason, 255)
	return errs
}

// Leaves GET /doctors/{id}/leaves?from=&to=
func (c *Controller) Leaves(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return c.leaves(w, r, &id)
}

// AllLeaves GET /doctor-leaves?date=&from=&to= – every doctor, for the calendar.
func (c *Controller) AllLeaves(w http.ResponseWriter, r *http.Request) error {
	return c.leaves(w, r, nil)
}

func (c *Controller) leaves(w http.ResponseWriter, r *http.Request, doctorID *int64) error {
	lq := httpx.NewListQuery(r, "")
	from, to := care.Dates(lq)
	if err := lq.Err(); err != nil {
		return err
	}
	return care.OK(w, r, c.db, "leaves fetched", func(ctx context.Context, s *care.Scope) ([]LeaveResource, error) {
		if doctorID != nil {
			if _, err := Find(ctx, s, *doctorID); err != nil {
				return nil, err
			}
		}
		rows, err := s.Q.ListDoctorLeaves(ctx, clinicdb.ListDoctorLeavesParams{DoctorID: null.ID(doctorID), FromDate: from, ToDate: to})
		out := make([]LeaveResource, len(rows))
		for i, l := range rows {
			out[i] = newLeave(l, s.TZ)
		}
		return out, err
	})
}

// AddLeave POST /doctors/{id}/leaves. Booked appointments stay; meta says how many are affected.
func (c *Controller) AddLeave(w http.ResponseWriter, r *http.Request) error {
	return c.saveLeave(w, r, http.StatusCreated, "leave added", func(ctx context.Context, s *care.Scope, doctorID int64, in LeaveInput) (int64, error) {
		if _, err := lockAndFind(ctx, s, doctorID); err != nil {
			return 0, err
		}
		if in.date.Before(s.Today) {
			return 0, httpx.FieldError("leave_date", "leave_date cannot be in the past")
		}
		return s.Q.CreateDoctorLeave(ctx, clinicdb.CreateDoctorLeaveParams{
			DoctorID: doctorID, LeaveDate: in.date, StartTime: care.NullDBClock(in.start), EndTime: care.NullDBClock(in.end),
			Reason: null.String(in.Reason), Now: s.Now, Actor: s.Actor,
		})
	})
}

// UpdateLeave PUT /doctors/{id}/leaves/{leave_id} – not once its day has passed.
func (c *Controller) UpdateLeave(w http.ResponseWriter, r *http.Request) error {
	leaveID, err := httpx.PathID(r, "leave_id")
	if err != nil {
		return err
	}
	return c.saveLeave(w, r, http.StatusOK, "leave updated", func(ctx context.Context, s *care.Scope, doctorID int64, in LeaveInput) (int64, error) {
		l, err := findLeave(ctx, s, doctorID, leaveID)
		if err != nil {
			return 0, err
		}
		if l.LeaveDate.Before(s.Today) {
			return 0, httpx.Conflict(httpx.CodeConflict, "past leaves cannot be changed")
		}
		if in.date.Before(s.Today) {
			return 0, httpx.FieldError("leave_date", "leave_date cannot be in the past")
		}
		return leaveID, s.Q.UpdateDoctorLeave(ctx, clinicdb.UpdateDoctorLeaveParams{
			ID: leaveID, LeaveDate: in.date, StartTime: care.NullDBClock(in.start), EndTime: care.NullDBClock(in.end), Reason: null.String(in.Reason),
		})
	})
}

func (c *Controller) saveLeave(w http.ResponseWriter, r *http.Request, status int, msg string,
	save func(ctx context.Context, s *care.Scope, doctorID int64, in LeaveInput) (int64, error),
) error {
	doctorID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in LeaveInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	affected := 0
	leave, err := care.Do(r, c.db, func(ctx context.Context, s *care.Scope) (LeaveResource, error) {
		id, err := save(ctx, s, doctorID, in)
		if err != nil {
			return LeaveResource{}, err
		}
		if affected, err = affectedBy(ctx, s, doctorID, in); err != nil {
			return LeaveResource{}, err
		}
		l, err := findLeave(ctx, s, doctorID, id)
		return newLeave(l, s.TZ), err
	})
	if err != nil {
		return err
	}
	httpx.WithMeta(w, status, msg, leave, map[string]any{"affected_appointments": affected})
	return nil
}

func (c *Controller) DeleteLeave(w http.ResponseWriter, r *http.Request) error {
	doctorID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	leaveID, err := httpx.PathID(r, "leave_id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "leave deleted", func(ctx context.Context, s *care.Scope) (any, error) {
		n, err := s.Q.DeleteDoctorLeave(ctx, clinicdb.DeleteDoctorLeaveParams{ID: leaveID, DoctorID: doctorID})
		if err == nil && n == 0 {
			err = httpx.NotFound("leave not found")
		}
		return nil, err
	})
}

func findLeave(ctx context.Context, s *care.Scope, doctorID, id int64) (clinicdb.ListDoctorLeavesRow, error) {
	rows, err := s.Q.ListDoctorLeaves(ctx, clinicdb.ListDoctorLeavesParams{ID: null.ID(&id), DoctorID: null.ID(&doctorID)})
	if err == nil && len(rows) == 0 {
		err = httpx.NotFound("leave not found")
	}
	if err != nil {
		return clinicdb.ListDoctorLeavesRow{}, err
	}
	return rows[0], nil
}

// affectedBy counts booked appointments inside the leave. Token-only bookings have no time, so any leave that day counts.
func affectedBy(ctx context.Context, s *care.Scope, doctorID int64, in LeaveInput) (int, error) {
	rows, err := s.Q.ListTakenTimes(ctx, clinicdb.ListTakenTimesParams{DoctorID: doctorID, AppointmentDate: in.date})
	n := 0
	for _, a := range rows {
		if a.Status != clinicdb.AppointmentStatusBooked {
			continue
		}
		if in.start == nil || !a.StartTime.Valid || (care.FromDBClock(a.StartTime.String) < *in.end && endOf(a.StartTime, a.EndTime) > *in.start) {
			n++
		}
	}
	return n, err
}

func endOf(start, end sql.NullString) int {
	if end.Valid {
		return care.FromDBClock(end.String)
	}
	return care.FromDBClock(start.String) + 1
}
