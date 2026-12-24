package doctors

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

// ScheduleInput is one weekly OPD session (§C2.4).
type ScheduleInput struct {
	DayOfWeek   *int16  `json:"day_of_week"`
	StartTime   *string `json:"start_time"`
	EndTime     *string `json:"end_time"`
	SlotMinutes *int16  `json:"slot_minutes"`
	MaxPatients *int16  `json:"max_patients"`
	IsActive    *bool   `json:"is_active"`

	start, end int
}

func (in *ScheduleInput) validate(errs httpx.Errors, prefix string) {
	if in.DayOfWeek == nil || *in.DayOfWeek < 0 || *in.DayOfWeek > 6 {
		errs.Add(prefix+"day_of_week", "day_of_week must be 0 (Sunday) to 6 (Saturday)")
	}
	in.start, in.end = window(errs, prefix, in.StartTime, in.EndTime)
	if n := in.SlotMinutes; n != nil && (*n < 5 || *n > 240) {
		errs.Add(prefix+"slot_minutes", "slot_minutes must be between 5 and 240")
	}
	if n := in.MaxPatients; n != nil && *n < 1 {
		errs.Add(prefix+"max_patients", "max_patients must be at least 1")
	}
}

func (in *ScheduleInput) active() bool { return in.IsActive == nil || *in.IsActive }

// window reads two "HH:mm" values and checks their order.
func window(errs httpx.Errors, prefix string, from, to *string) (start, end int) {
	read := func(field string, v *string) (int, bool) {
		if v == nil {
			errs.Add(prefix+field, field+" is required")
			return 0, false
		}
		m, ok := care.ParseClock(*v)
		if !ok {
			errs.Add(prefix+field, field+" must be in HH:mm format")
		}
		return m, ok
	}
	start, ok1 := read("start_time", from)
	end, ok2 := read("end_time", to)
	if ok1 && ok2 && end <= start {
		errs.Add(prefix+"end_time", "end_time must be after start_time")
	}
	return start, end
}

func overlap(day int16, start, end, otherStart, otherEnd int) (string, bool) {
	if start >= otherEnd || end <= otherStart {
		return "", false
	}
	return fmt.Sprintf("sessions on %s overlap (%s–%s)", time.Weekday(day), care.Clock(max(start, otherStart)), care.Clock(min(end, otherEnd))), true
}

// Schedules GET /doctors/{id}/schedules
func (c *Controller) Schedules(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "schedules fetched", func(ctx context.Context, s *care.Scope) ([]ScheduleResource, error) {
		if _, err := Find(ctx, s, id); err != nil {
			return nil, err
		}
		return schedules(ctx, s, id)
	})
}

// ReplaceSchedules PUT /doctors/{id}/schedules – the full week.
func (c *Controller) ReplaceSchedules(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Schedules *[]ScheduleInput `json:"schedules"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.Schedules == nil {
		return httpx.FieldError("schedules", "schedules is required")
	}
	rows := *in.Schedules
	if len(rows) > 70 {
		return httpx.FieldError("schedules", "a week may not have more than 70 sessions")
	}
	errs := httpx.Errors{}
	for i := range rows {
		rows[i].validate(errs, fmt.Sprintf("schedules.%d.", i))
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	for i, a := range rows {
		for _, b := range rows[:i] {
			if *a.DayOfWeek != *b.DayOfWeek {
				continue
			}
			if msg, bad := overlap(*a.DayOfWeek, a.start, a.end, b.start, b.end); bad {
				errs.Add(fmt.Sprintf("schedules.%d.start_time", i), msg)
				break
			}
		}
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.OK(w, r, c.db, "schedule saved", func(ctx context.Context, s *care.Scope) ([]ScheduleResource, error) {
		if _, err := lockAndFind(ctx, s, id); err != nil {
			return nil, err
		}
		if err := s.Q.ClearDoctorSchedules(ctx, id); err != nil {
			return nil, err
		}
		for _, row := range rows {
			if _, err := s.Q.CreateDoctorSchedule(ctx, row.params(id, s.Now)); err != nil {
				return nil, err
			}
		}
		return schedules(ctx, s, id)
	})
}

// AddSchedule POST /doctors/{id}/schedules
func (c *Controller) AddSchedule(w http.ResponseWriter, r *http.Request) error {
	id, in, err := c.decodeSchedule(w, r)
	if err != nil {
		return err
	}
	return care.Created(w, r, c.db, "schedule created", func(ctx context.Context, s *care.Scope) (ScheduleResource, error) {
		if err := checkRow(ctx, s, id, 0, in); err != nil {
			return ScheduleResource{}, err
		}
		row, err := s.Q.CreateDoctorSchedule(ctx, in.params(id, s.Now))
		if err != nil {
			return ScheduleResource{}, err
		}
		return present(ctx, s, row)
	})
}

// UpdateSchedule PUT /doctors/{id}/schedules/{schedule_id}
func (c *Controller) UpdateSchedule(w http.ResponseWriter, r *http.Request) error {
	id, in, err := c.decodeSchedule(w, r)
	if err != nil {
		return err
	}
	rowID, err := httpx.PathID(r, "schedule_id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "schedule updated", func(ctx context.Context, s *care.Scope) (ScheduleResource, error) {
		if err := checkRow(ctx, s, id, rowID, in); err != nil {
			return ScheduleResource{}, err
		}
		p := in.params(id, s.Now)
		row, err := s.Q.UpdateDoctorSchedule(ctx, clinicdb.UpdateDoctorScheduleParams{
			ID: rowID, DoctorID: id, DayOfWeek: p.DayOfWeek, StartTime: p.StartTime, EndTime: p.EndTime,
			SlotMinutes: p.SlotMinutes, MaxPatients: p.MaxPatients, IsActive: p.IsActive, Now: s.Now,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return ScheduleResource{}, httpx.NotFound("schedule not found")
		}
		if err != nil {
			return ScheduleResource{}, err
		}
		return present(ctx, s, row)
	})
}

// DeleteSchedule DELETE /doctors/{id}/schedules/{schedule_id}
func (c *Controller) DeleteSchedule(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	rowID, err := httpx.PathID(r, "schedule_id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "schedule deleted", func(ctx context.Context, s *care.Scope) (any, error) {
		n, err := s.Q.DeleteDoctorSchedule(ctx, clinicdb.DeleteDoctorScheduleParams{ID: rowID, DoctorID: id})
		if err == nil && n == 0 {
			err = httpx.NotFound("schedule not found")
		}
		return nil, err
	})
}

func (c *Controller) decodeSchedule(w http.ResponseWriter, r *http.Request) (int64, ScheduleInput, error) {
	var in ScheduleInput
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return 0, in, err
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return 0, in, err
	}
	errs := httpx.Errors{}
	in.validate(errs, "")
	return id, in, care.Invalid(errs)
}

// checkRow refuses a session that overlaps another one of the doctor's.
func checkRow(ctx context.Context, s *care.Scope, doctorID, rowID int64, in ScheduleInput) error {
	if _, err := lockAndFind(ctx, s, doctorID); err != nil {
		return err
	}
	rows, err := s.Q.ListDoctorSchedules(ctx, doctorID)
	if err != nil {
		return err
	}
	for _, o := range rows {
		if o.ID == rowID || o.DayOfWeek != *in.DayOfWeek {
			continue
		}
		if msg, bad := overlap(o.DayOfWeek, in.start, in.end, care.FromDBClock(o.StartTime), care.FromDBClock(o.EndTime)); bad {
			return httpx.FieldError("start_time", msg)
		}
	}
	return nil
}

func (in *ScheduleInput) params(doctorID int64, now time.Time) clinicdb.CreateDoctorScheduleParams {
	return clinicdb.CreateDoctorScheduleParams{
		DoctorID: doctorID, DayOfWeek: *in.DayOfWeek, StartTime: care.DBClock(in.start), EndTime: care.DBClock(in.end),
		SlotMinutes: null.Int16(in.SlotMinutes), MaxPatients: null.Int16(in.MaxPatients), IsActive: in.active(), Now: now,
	}
}

func schedules(ctx context.Context, s *care.Scope, doctorID int64) ([]ScheduleResource, error) {
	set, err := s.Q.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Q.ListDoctorSchedules(ctx, doctorID)
	out := make([]ScheduleResource, len(rows))
	for i, r := range rows {
		out[i] = newSchedule(r, set.DefaultSlotMinutes, s.TZ)
	}
	return out, err
}

func present(ctx context.Context, s *care.Scope, row clinicdb.DoctorSchedule) (ScheduleResource, error) {
	set, err := s.Q.GetSettings(ctx)
	return newSchedule(row, set.DefaultSlotMinutes, s.TZ), err
}
