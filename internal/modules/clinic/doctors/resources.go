package doctors

import (
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/money"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

type Login struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Resource is the doctor object (§C2.2).
type Resource struct {
	ID                 int64        `json:"id"`
	Name               string       `json:"name"`
	PhoneNumber        *string      `json:"phone_number"`
	Email              *string      `json:"email"`
	Specialization     *string      `json:"specialization"`
	Qualification      *string      `json:"qualification"`
	RegistrationNumber *string      `json:"registration_number"`
	ConsultationFee    money.Amount `json:"consultation_fee"`
	FollowUpFee        money.Amount `json:"follow_up_fee"`
	FollowUpDays       int16        `json:"follow_up_days"`
	IsActive           bool         `json:"is_active"`
	User               *Login       `json:"user"`
	CreatedAt          string       `json:"created_at"`
	UpdatedAt          string       `json:"updated_at"`
}

// Detail adds the week.
type Detail struct {
	Resource
	Schedules []ScheduleResource `json:"schedules"`
}

func newResource(d clinicdb.ListDoctorsRow, tz string) Resource {
	res := Resource{
		ID: d.ID, Name: d.Name, PhoneNumber: format.NullString(d.PhoneNumber), Email: format.NullString(d.Email),
		Specialization: format.NullString(d.Specialization), Qualification: format.NullString(d.Qualification),
		RegistrationNumber: format.NullString(d.RegistrationNumber), ConsultationFee: money.FromDB(d.ConsultationFee),
		FollowUpFee: money.FromDB(d.FollowUpFee), FollowUpDays: d.FollowUpDays, IsActive: d.IsActive,
		CreatedAt: format.Timestamp(d.CreatedAt, tz), UpdatedAt: format.Timestamp(d.UpdatedAt, tz),
	}
	if d.UserID.Valid {
		res.User = &Login{ID: d.UserID.Int64, Name: d.UserName.String, Email: d.UserEmail.String}
	}
	return res
}

type ScheduleResource struct {
	ID                   int64  `json:"id"`
	DoctorID             int64  `json:"doctor_id"`
	DayOfWeek            int16  `json:"day_of_week"`
	DayName              string `json:"day_name"`
	StartTime            string `json:"start_time"`
	EndTime              string `json:"end_time"`
	SlotMinutes          *int16 `json:"slot_minutes"`
	EffectiveSlotMinutes int16  `json:"effective_slot_minutes"`
	MaxPatients          *int16 `json:"max_patients"`
	IsActive             bool   `json:"is_active"`
	CreatedAt            string `json:"created_at"`
	UpdatedAt            string `json:"updated_at"`
}

func newSchedule(r clinicdb.DoctorSchedule, defaultSlot int16, tz string) ScheduleResource {
	slot := defaultSlot
	if r.SlotMinutes.Valid {
		slot = r.SlotMinutes.Int16
	}
	return ScheduleResource{
		ID: r.ID, DoctorID: r.DoctorID, DayOfWeek: r.DayOfWeek, DayName: time.Weekday(r.DayOfWeek).String(),
		StartTime: care.Clock(care.FromDBClock(r.StartTime)), EndTime: care.Clock(care.FromDBClock(r.EndTime)),
		SlotMinutes: format.NullInt16(r.SlotMinutes), EffectiveSlotMinutes: slot, MaxPatients: format.NullInt16(r.MaxPatients),
		IsActive: r.IsActive, CreatedAt: format.Timestamp(r.CreatedAt, tz), UpdatedAt: format.Timestamp(r.UpdatedAt, tz),
	}
}

type LeaveResource struct {
	ID        int64          `json:"id"`
	DoctorID  int64          `json:"doctor_id"`
	Doctor    format.IDName  `json:"doctor"`
	LeaveDate string         `json:"leave_date"`
	StartTime *string        `json:"start_time"`
	EndTime   *string        `json:"end_time"`
	Reason    *string        `json:"reason"`
	CreatedAt string         `json:"created_at"`
	CreatedBy *format.IDName `json:"created_by"`
}

func newLeave(l clinicdb.ListDoctorLeavesRow, tz string) LeaveResource {
	return LeaveResource{
		ID: l.ID, DoctorID: l.DoctorID, Doctor: format.IDName{ID: l.DoctorID, Name: l.DoctorName}, LeaveDate: format.Date(l.LeaveDate),
		StartTime: care.NullClock(l.StartTime), EndTime: care.NullClock(l.EndTime), Reason: format.NullString(l.Reason),
		CreatedAt: format.Timestamp(l.CreatedAt, tz), CreatedBy: format.Ref(l.CreatedBy, l.CreatedByName),
	}
}
