package patients

import (
	"hms_backend/internal/core/format"
	"hms_backend/internal/modules/clinic/appointments"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

// Resource is the patient object (§C3.2).
type Resource struct {
	ID                    int64          `json:"id"`
	PatientCode           string         `json:"patient_code"`
	FirstName             string         `json:"first_name"`
	LastName              *string        `json:"last_name"`
	FullName              string         `json:"full_name"`
	Gender                *string        `json:"gender"`
	DateOfBirth           *string        `json:"date_of_birth"`
	AgeYears              int            `json:"age_years"`
	PhoneNumber           *string        `json:"phone_number"`
	Email                 *string        `json:"email"`
	BloodGroup            *string        `json:"blood_group"`
	Address               *string        `json:"address"`
	City                  *string        `json:"city"`
	PinCode               *string        `json:"pin_code"`
	AbhaNumber            *string        `json:"abha_number"`
	EmergencyContactName  *string        `json:"emergency_contact_name"`
	EmergencyContactPhone *string        `json:"emergency_contact_phone"`
	Allergies             *string        `json:"allergies"`
	Notes                 *string        `json:"notes"`
	LastVisitDate         *string        `json:"last_visit_date"`
	CreatedAt             string         `json:"created_at"`
	UpdatedAt             string         `json:"updated_at"`
	CreatedBy             *format.IDName `json:"created_by"`
}

type OpenToken struct {
	ID          int64         `json:"id"`
	TokenNumber int32         `json:"token_number"`
	Status      string        `json:"status"`
	Doctor      format.IDName `json:"doctor"`
}

// Detail adds today's place in the queue and what is booked.
type Detail struct {
	Resource
	OpenQueueToken       *OpenToken              `json:"open_queue_token"`
	UpcomingAppointments []appointments.Resource `json:"upcoming_appointments"`
}

// Duplicate is a meta.possible_duplicates row.
type Duplicate struct {
	ID          int64   `json:"id"`
	PatientCode string  `json:"patient_code"`
	FullName    string  `json:"full_name"`
	PhoneNumber *string `json:"phone_number"`
}

func newResource(p clinicdb.ListPatientsRow, s *care.Scope) Resource {
	return Resource{
		ID: p.ID, PatientCode: p.PatientCode, FirstName: p.FirstName, LastName: format.NullString(p.LastName),
		FullName: care.FullName(p.FirstName, p.LastName), Gender: care.Gender(p.Gender), DateOfBirth: format.NullDate(p.DateOfBirth),
		AgeYears: care.Age(p.DateOfBirth, p.AgeYears, s.Today), PhoneNumber: format.NullString(p.PhoneNumber), Email: format.NullString(p.Email),
		BloodGroup: format.NullString(p.BloodGroup), Address: format.NullString(p.Address), City: format.NullString(p.City),
		PinCode: format.NullString(p.PinCode), AbhaNumber: format.NullString(p.AbhaNumber),
		EmergencyContactName: format.NullString(p.EmergencyContactName), EmergencyContactPhone: format.NullString(p.EmergencyContactPhone),
		Allergies: format.NullString(p.Allergies), Notes: format.NullString(p.Notes), LastVisitDate: format.NullDate(p.LastVisitDate),
		CreatedAt: format.Timestamp(p.CreatedAt, s.TZ), UpdatedAt: format.Timestamp(p.UpdatedAt, s.TZ), CreatedBy: format.Ref(p.CreatedBy, p.CreatedByName),
	}
}
