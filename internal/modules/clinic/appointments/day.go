package appointments

import (
	"context"
	"time"

	"hms_backend/internal/core/null"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

type span struct{ start, end int } // minutes since midnight

func (a span) overlaps(b span) bool { return a.start < b.end && a.end > b.start }

type session struct {
	span
	slot       int // minutes
	max, taken int // max 0 = no cap
}

// day is what decides whether a doctor can be booked on a date.
type day struct {
	sessions []session
	leaves   []span
	taken    []span
	onLeave  bool // the full day
	before   int  // times up to and including this one have passed; -1 for a later date
}

// loadDay reads the doctor's day. exceptID leaves out the appointment being moved.
func loadDay(ctx context.Context, s *care.Scope, doctorID int64, date time.Time, exceptID int64) (day, error) {
	d := day{before: -1}
	switch {
	case date.Before(s.Today):
		d.before = 24 * 60
	case date.Equal(s.Today):
		d.before = s.MinutesNow()
	}
	set, err := s.Q.GetSettings(ctx)
	if err != nil {
		return d, err
	}
	rows, err := s.Q.ListDoctorSchedules(ctx, doctorID)
	if err != nil {
		return d, err
	}
	for _, r := range rows {
		if !r.IsActive || time.Weekday(r.DayOfWeek) != date.Weekday() {
			continue
		}
		one := session{span: span{care.FromDBClock(r.StartTime), care.FromDBClock(r.EndTime)}, slot: int(set.DefaultSlotMinutes), max: int(r.MaxPatients.Int16)}
		if r.SlotMinutes.Valid {
			one.slot = int(r.SlotMinutes.Int16)
		}
		d.sessions = append(d.sessions, one)
	}
	leaves, err := s.Q.ListDoctorLeaves(ctx, clinicdb.ListDoctorLeavesParams{DoctorID: null.ID(&doctorID), FromDate: null.Time(date), ToDate: null.Time(date)})
	if err != nil {
		return d, err
	}
	for _, l := range leaves {
		if !l.StartTime.Valid || !l.EndTime.Valid {
			d.onLeave = true
			continue
		}
		d.leaves = append(d.leaves, span{care.FromDBClock(l.StartTime.String), care.FromDBClock(l.EndTime.String)})
	}
	taken, err := s.Q.ListTakenTimes(ctx, clinicdb.ListTakenTimesParams{DoctorID: doctorID, AppointmentDate: date})
	if err != nil {
		return d, err
	}
	for _, a := range taken {
		if a.ID == exceptID || !a.StartTime.Valid {
			continue
		}
		sp := span{start: care.FromDBClock(a.StartTime.String)}
		sp.end = sp.start + 1
		if a.EndTime.Valid {
			sp.end = care.FromDBClock(a.EndTime.String)
		}
		d.taken = append(d.taken, sp)
		if i := d.sessionAt(sp.start); i >= 0 {
			d.sessions[i].taken++
		}
	}
	return d, nil
}

// sessionAt is the session a start time falls in, or -1.
func (d *day) sessionAt(start int) int {
	for i, s := range d.sessions {
		if start >= s.start && start < s.end {
			return i
		}
	}
	return -1
}

func hits(list []span, at span) bool {
	for _, s := range list {
		if s.overlaps(at) {
			return true
		}
	}
	return false
}

func (s session) full() bool { return s.max > 0 && s.taken >= s.max }

func (d *day) slots() []Slot {
	out := []Slot{}
	if d.onLeave {
		return out
	}
	for _, s := range d.sessions {
		for t := s.start; t+s.slot <= s.end; t += s.slot {
			at := span{t, t + s.slot}
			out = append(out, Slot{
				StartTime: care.Clock(at.start), EndTime: care.Clock(at.end),
				Available: t > d.before && !s.full() && !hits(d.leaves, at) && !hits(d.taken, at),
			})
		}
	}
	return out
}
