package appointments

import (
	"hms_backend/internal/core/format"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

type Slot struct {
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Available bool   `json:"available"`
}

type DaySlots struct {
	Date    string `json:"date"`
	OnLeave bool   `json:"on_leave"`
	Slots   []Slot `json:"slots"`
}

type Patient struct {
	ID          int64   `json:"id"`
	PatientCode string  `json:"patient_code"`
	FullName    string  `json:"full_name"`
	PhoneNumber *string `json:"phone_number"`
}

type Token struct {
	ID          int64  `json:"id"`
	TokenNumber int32  `json:"token_number"`
	Status      string `json:"status"`
}

// Resource is the appointment object (§C4.2).
type Resource struct {
	ID           int64          `json:"id"`
	Date         string         `json:"appointment_date"`
	StartTime    *string        `json:"start_time"`
	EndTime      *string        `json:"end_time"`
	Type         string         `json:"type"`
	Source       string         `json:"source"`
	Status       string         `json:"status"`
	Reason       *string        `json:"reason"`
	CancelReason *string        `json:"cancel_reason"`
	Patient      Patient        `json:"patient"`
	Doctor       format.IDName  `json:"doctor"`
	QueueToken   *Token         `json:"queue_token"`
	CreatedAt    string         `json:"created_at"`
	UpdatedAt    string         `json:"updated_at"`
	CreatedBy    *format.IDName `json:"created_by"`
}

func newResource(a clinicdb.ListAppointmentsRow, tz string) Resource {
	res := Resource{
		ID: a.ID, Date: format.Date(a.AppointmentDate), StartTime: care.NullClock(a.StartTime), EndTime: care.NullClock(a.EndTime),
		Type: string(a.Type), Source: string(a.Source), Status: string(a.Status), Reason: format.NullString(a.Reason),
		CancelReason: format.NullString(a.CancelReason),
		Patient: Patient{
			ID: a.PatientID, PatientCode: a.PatientCode, FullName: care.FullName(a.FirstName, a.LastName), PhoneNumber: format.NullString(a.PhoneNumber),
		},
		Doctor:    format.IDName{ID: a.DoctorID, Name: a.DoctorName},
		CreatedAt: format.Timestamp(a.CreatedAt, tz), UpdatedAt: format.Timestamp(a.UpdatedAt, tz), CreatedBy: format.Ref(a.CreatedBy, a.CreatedByName),
	}
	if a.TokenID.Valid {
		res.QueueToken = &Token{ID: a.TokenID.Int64, TokenNumber: a.TokenNumber.Int32, Status: string(a.TokenStatus.QueueStatus)}
	}
	return res
}
