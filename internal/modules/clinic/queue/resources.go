package queue

import (
	"strings"
	"unicode/utf8"

	"hms_backend/internal/core/format"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

type Patient struct {
	ID          int64   `json:"id"`
	PatientCode string  `json:"patient_code"`
	FullName    string  `json:"full_name"`
	AgeYears    int     `json:"age_years"`
	Gender      *string `json:"gender"`
}

// Resource is the token object (§C5.1).
type Resource struct {
	ID             int64         `json:"id"`
	QueueDate      string        `json:"queue_date"`
	TokenNumber    int32         `json:"token_number"`
	Priority       int16         `json:"priority"`
	Status         string        `json:"status"`
	Patient        Patient       `json:"patient"`
	Doctor         format.IDName `json:"doctor"`
	AppointmentID  *int64        `json:"appointment_id"`
	ConsultationID *int64        `json:"consultation_id"`
	CheckedInAt    string        `json:"checked_in_at"`
	CalledAt       *string       `json:"called_at"`
	StartedAt      *string       `json:"started_at"`
	CompletedAt    *string       `json:"completed_at"`
	WaitMinutes    int           `json:"wait_minutes"`
	CreatedAt      string        `json:"created_at"`
	UpdatedAt      string        `json:"updated_at"`
}

func newResource(t clinicdb.ListTokensRow, s *care.Scope) Resource {
	res := Resource{
		ID: t.ID, QueueDate: format.Date(t.QueueDate), TokenNumber: t.TokenNumber, Priority: t.Priority, Status: string(t.Status),
		Patient: Patient{
			ID: t.PatientID, PatientCode: t.PatientCode, FullName: care.FullName(t.FirstName, t.LastName),
			AgeYears: care.Age(t.DateOfBirth, t.AgeYears, s.Today), Gender: care.Gender(t.Gender),
		},
		Doctor:      format.IDName{ID: t.DoctorID, Name: t.DoctorName},
		CheckedInAt: format.Timestamp(t.CheckedInAt, s.TZ), CalledAt: format.NullTimestamp(t.CalledAt, s.TZ),
		StartedAt: format.NullTimestamp(t.StartedAt, s.TZ), CompletedAt: format.NullTimestamp(t.CompletedAt, s.TZ),
		CreatedAt: format.Timestamp(t.CreatedAt, s.TZ), UpdatedAt: format.Timestamp(t.UpdatedAt, s.TZ),
	}
	if t.AppointmentID.Valid {
		res.AppointmentID = &t.AppointmentID.Int64
	}
	if t.ConsultationID.Valid {
		res.ConsultationID = &t.ConsultationID.Int64
	}
	// Check-in to the doctor starting; still counting for a patient waiting today.
	until := t.StartedAt.Time
	if !t.StartedAt.Valid && t.QueueDate.Equal(s.Today) &&
		(t.Status == clinicdb.QueueStatusWaiting || t.Status == clinicdb.QueueStatusCalled) {
		until = s.Now
	}
	res.WaitMinutes = max(0, int(until.Sub(t.CheckedInAt).Minutes()))
	return res
}

func newList(rows []clinicdb.ListTokensRow, s *care.Scope) []Resource {
	out := make([]Resource, len(rows))
	for i, t := range rows {
		out[i] = newResource(t, s)
	}
	return out
}

// Live is one doctor's queue (§C5.2).
type Live struct {
	Doctor    format.IDName  `json:"doctor"`
	QueueDate string         `json:"queue_date"`
	Summary   map[string]int `json:"summary"`
	Current   *Resource      `json:"current"`
	Tokens    []Resource     `json:"tokens"`
}

// Counter is a §C5.7 row; doctor is null when the clinic shares one run of numbers.
type Counter struct {
	Doctor    *format.IDName `json:"doctor"`
	QueueDate string         `json:"queue_date"`
	LastToken int32          `json:"last_token"`
	NextToken int32          `json:"next_token"`
}

// Display is the waiting-room screen. Names are shortened because everyone can read it.
type Display struct {
	QueueDate   string  `json:"queue_date"`
	GeneratedAt string  `json:"generated_at"`
	Panels      []Panel `json:"panels"`
}

type Panel struct {
	Doctor  PanelDoctor   `json:"doctor"`
	Current *PanelCurrent `json:"current"`
	Next    []PanelNext   `json:"next"`
	Waiting int           `json:"waiting"`
	OnLeave bool          `json:"on_leave"`
}

type PanelDoctor struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Specialization *string `json:"specialization"`
}

type PanelCurrent struct {
	TokenNumber int32  `json:"token_number"`
	PatientName string `json:"patient_name"`
	Status      string `json:"status"`
}

type PanelNext struct {
	TokenNumber int32 `json:"token_number"`
	Priority    int16 `json:"priority"`
}

// shortName: "Ravi Kumar" → "Ravi K."
func shortName(full string) string {
	parts := strings.Fields(full)
	if len(parts) < 2 {
		return full
	}
	initial, _ := utf8.DecodeRuneInString(parts[len(parts)-1])
	return parts[0] + " " + string(initial) + "."
}
