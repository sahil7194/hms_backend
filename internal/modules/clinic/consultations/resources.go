package consultations

import (
	"database/sql"
	"math"
	"strconv"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/money"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

type Patient struct {
	ID          int64   `json:"id"`
	PatientCode string  `json:"patient_code"`
	FullName    string  `json:"full_name"`
	AgeYears    int     `json:"age_years"`
	Gender      *string `json:"gender"`
	Allergies   *string `json:"allergies"`
}

type Doctor struct {
	ID                 int64   `json:"id"`
	Name               string  `json:"name"`
	Qualification      *string `json:"qualification"`
	RegistrationNumber *string `json:"registration_number"`
}

type Token struct {
	ID          int64  `json:"id"`
	TokenNumber int32  `json:"token_number"`
	QueueDate   string `json:"queue_date"`
}

type Appointment struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type Vitals struct {
	HeightCm        *float64       `json:"height_cm"`
	WeightKg        *float64       `json:"weight_kg"`
	BMI             *float64       `json:"bmi"`
	TemperatureC    *float64       `json:"temperature_c"`
	PulseBpm        *int16         `json:"pulse_bpm"`
	BpSystolic      *int16         `json:"bp_systolic"`
	BpDiastolic     *int16         `json:"bp_diastolic"`
	Spo2Percent     *int16         `json:"spo2_percent"`
	RespiratoryRate *int16         `json:"respiratory_rate"`
	RecordedBy      *format.IDName `json:"recorded_by"`
	RecordedAt      *string        `json:"recorded_at"`
}

// VisitVitals is a GET /patients/{id}/vitals row.
type VisitVitals struct {
	VisitDate      string `json:"visit_date"`
	ConsultationID int64  `json:"consultation_id"`
	*Vitals
}

// Item is a prescription line.
type Item struct {
	ID           int64   `json:"id"`
	MedicineID   *int64  `json:"medicine_id"`
	MedicineName string  `json:"medicine_name"`
	Dosage       *string `json:"dosage"`
	Frequency    *string `json:"frequency"`
	DurationDays *int16  `json:"duration_days"`
	Timing       *string `json:"timing"`
	Instructions *string `json:"instructions"`
	SortOrder    int16   `json:"sort_order"`
	CreatedAt    string  `json:"created_at"`
}

// VisitItem is a GET /patients/{id}/prescriptions row.
type VisitItem struct {
	Item
	VisitDate      string        `json:"visit_date"`
	ConsultationID int64         `json:"consultation_id"`
	Doctor         format.IDName `json:"doctor"`
}

// Resource is the consultation as lists show it (§C6.3 without prescription_items).
type Resource struct {
	ID             int64          `json:"id"`
	VisitDate      string         `json:"visit_date"`
	Status         string         `json:"status"`
	ChiefComplaint *string        `json:"chief_complaint"`
	History        *string        `json:"history"`
	Examination    *string        `json:"examination"`
	Diagnosis      *string        `json:"diagnosis"`
	Advice         *string        `json:"advice"`
	FollowUpDate   *string        `json:"follow_up_date"`
	Fee            money.Amount   `json:"fee"`
	CompletedAt    *string        `json:"completed_at"`
	CancelReason   *string        `json:"cancel_reason"`
	Patient        Patient        `json:"patient"`
	Doctor         Doctor         `json:"doctor"`
	QueueToken     Token          `json:"queue_token"`
	Appointment    *Appointment   `json:"appointment"`
	Vitals         *Vitals        `json:"vitals"`
	CreatedAt      string         `json:"created_at"`
	UpdatedAt      string         `json:"updated_at"`
	CreatedBy      *format.IDName `json:"created_by"`
}

type Detail struct {
	Resource
	Items []Item `json:"prescription_items"`
}

func newResource(c clinicdb.ListConsultationsRow, s *care.Scope) Resource {
	res := Resource{
		ID: c.ID, VisitDate: format.Date(c.VisitDate), Status: string(c.Status), ChiefComplaint: format.NullString(c.ChiefComplaint),
		History: format.NullString(c.History), Examination: format.NullString(c.Examination), Diagnosis: format.NullString(c.Diagnosis),
		Advice: format.NullString(c.Advice), FollowUpDate: format.NullDate(c.FollowUpDate), Fee: money.FromDB(c.Fee),
		CompletedAt: format.NullTimestamp(c.CompletedAt, s.TZ), CancelReason: format.NullString(c.CancelReason),
		Patient: Patient{
			ID: c.PatientID, PatientCode: c.PatientCode, FullName: care.FullName(c.FirstName, c.LastName),
			AgeYears: care.Age(c.DateOfBirth, c.AgeYears, s.Today), Gender: care.Gender(c.Gender), Allergies: format.NullString(c.Allergies),
		},
		Doctor: Doctor{
			ID: c.DoctorID, Name: c.DoctorName, Qualification: format.NullString(c.Qualification), RegistrationNumber: format.NullString(c.RegistrationNumber),
		},
		QueueToken: Token{ID: c.QueueTokenID, TokenNumber: c.TokenNumber, QueueDate: format.Date(c.QueueDate)},
		Vitals:     newVitals(c, s.TZ),
		CreatedAt:  format.Timestamp(c.CreatedAt, s.TZ), UpdatedAt: format.Timestamp(c.UpdatedAt, s.TZ), CreatedBy: format.Ref(c.CreatedBy, c.CreatedByName),
	}
	if c.AppointmentID.Valid {
		res.Appointment = &Appointment{ID: c.AppointmentID.Int64, Type: string(c.AppointmentType.AppointmentType)}
	}
	return res
}

func newVitals(c clinicdb.ListConsultationsRow, tz string) *Vitals {
	if !c.VitalsID.Valid {
		return nil
	}
	v := &Vitals{
		HeightCm: decimal(c.HeightCm), WeightKg: decimal(c.WeightKg), TemperatureC: decimal(c.TemperatureC),
		PulseBpm: format.NullInt16(c.PulseBpm), BpSystolic: format.NullInt16(c.BpSystolic), BpDiastolic: format.NullInt16(c.BpDiastolic),
		Spo2Percent: format.NullInt16(c.Spo2Percent), RespiratoryRate: format.NullInt16(c.RespiratoryRate),
		RecordedBy: format.Ref(c.RecordedBy, c.RecordedByName), RecordedAt: format.NullTimestamp(c.RecordedAt, tz),
	}
	if v.HeightCm != nil && v.WeightKg != nil && *v.HeightCm > 0 {
		m := *v.HeightCm / 100
		bmi := math.Round(*v.WeightKg/(m*m)*10) / 10
		v.BMI = &bmi
	}
	return v
}

func decimal(s sql.NullString) *float64 {
	n, err := strconv.ParseFloat(s.String, 64)
	if !s.Valid || err != nil {
		return nil
	}
	return &n
}

func newItem(i clinicdb.PrescriptionItem, tz string) Item {
	res := Item{
		ID: i.ID, MedicineName: i.MedicineName, Dosage: format.NullString(i.Dosage), Frequency: format.NullString(i.Frequency),
		DurationDays: format.NullInt16(i.DurationDays), Timing: format.NullString(i.Timing), Instructions: format.NullString(i.Instructions),
		SortOrder: i.SortOrder, CreatedAt: format.Timestamp(i.CreatedAt, tz),
	}
	if i.MedicineID.Valid {
		res.MedicineID = &i.MedicineID.Int64
	}
	return res
}
