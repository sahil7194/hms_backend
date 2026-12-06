package settings

import (
	"hms_backend/internal/core/format"
	"hms_backend/internal/store/clinicdb"
)

type Resource struct {
	PatientCodePrefix  string         `json:"patient_code_prefix"`
	DefaultSlotMinutes int16          `json:"default_slot_minutes"`
	TokenReset         string         `json:"token_reset"`
	AllowOnlineBooking bool           `json:"allow_online_booking"`
	PrescriptionHeader *string        `json:"prescription_header"`
	PrescriptionFooter *string        `json:"prescription_footer"`
	UpdatedAt          string         `json:"updated_at"`
	UpdatedBy          *format.IDName `json:"updated_by"`
}

func NewResource(s clinicdb.GetSettingsRow, tz string) Resource {
	return Resource{
		PatientCodePrefix:  s.PatientCodePrefix,
		DefaultSlotMinutes: s.DefaultSlotMinutes,
		TokenReset:         s.TokenReset,
		AllowOnlineBooking: s.AllowOnlineBooking,
		PrescriptionHeader: format.NullString(s.PrescriptionHeader),
		PrescriptionFooter: format.NullString(s.PrescriptionFooter),
		UpdatedAt:          format.Timestamp(s.UpdatedAt, tz),
		UpdatedBy:          format.Ref(s.UpdatedBy, s.UpdatedByName),
	}
}
