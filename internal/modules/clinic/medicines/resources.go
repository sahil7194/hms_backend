package medicines

import (
	"hms_backend/internal/core/format"
	"hms_backend/internal/store/clinicdb"
)

type Resource struct {
	ID                  int64   `json:"id"`
	Name                string  `json:"name"`
	GenericName         *string `json:"generic_name"`
	Form                *string `json:"form"`
	Strength            *string `json:"strength"`
	DefaultDosage       *string `json:"default_dosage"`
	DefaultFrequency    *string `json:"default_frequency"`
	DefaultDurationDays *int16  `json:"default_duration_days"`
	IsActive            bool    `json:"is_active"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
}

func newResource(m clinicdb.Medicine, tz string) Resource {
	return Resource{
		ID: m.ID, Name: m.Name, GenericName: format.NullString(m.GenericName), Form: format.NullString(m.Form),
		Strength: format.NullString(m.Strength), DefaultDosage: format.NullString(m.DefaultDosage),
		DefaultFrequency: format.NullString(m.DefaultFrequency), DefaultDurationDays: format.NullInt16(m.DefaultDurationDays),
		IsActive: m.IsActive, CreatedAt: format.Timestamp(m.CreatedAt, tz), UpdatedAt: format.Timestamp(m.UpdatedAt, tz),
	}
}
