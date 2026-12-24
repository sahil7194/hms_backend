package clinics

import (
	"hms_backend/internal/core/format"
	"hms_backend/internal/store/publicdb"
)

type PlanRef struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type SubscriptionRef struct {
	ID        int64   `json:"id"`
	Plan      PlanRef `json:"plan"`
	Status    string  `json:"status"`
	ValidFrom *string `json:"valid_from"`
	ValidTill *string `json:"valid_till"`
}

// Resource is the §B1.3 clinic object. schema_name is never exposed.
type Resource struct {
	ID                  int64            `json:"id"`
	Name                string           `json:"name"`
	Slug                string           `json:"slug"`
	OrgType             string           `json:"org_type"`
	Status              string           `json:"status"`
	Timezone            string           `json:"timezone"`
	Email               *string          `json:"email"`
	PhoneNumber         *string          `json:"phone_number"`
	Address             *string          `json:"address"`
	City                *string          `json:"city"`
	State               *string          `json:"state"`
	PinCode             *string          `json:"pin_code"`
	Gstin               *string          `json:"gstin"`
	CurrentSubscription *SubscriptionRef `json:"current_subscription"`
	CreatedAt           string           `json:"created_at"`
	UpdatedAt           string           `json:"updated_at"`
}

type Stats struct {
	Users    int64 `json:"users"`
	Doctors  int64 `json:"doctors"`
	Patients int64 `json:"patients"`
}

// DetailResource is GET /platform/clinics/{id}: the clinic plus counts.
type DetailResource struct {
	Resource
	Stats Stats `json:"stats"`
}

// NewResource renders a clinic row; platform timestamps are in Asia/Kolkata (§0.3).
func NewResource(c publicdb.GetClinicRow) Resource {
	res := Resource{
		ID:          c.ID,
		Name:        c.Name,
		Slug:        c.Slug,
		OrgType:     string(c.OrgType),
		Status:      string(c.Status),
		Timezone:    c.Timezone,
		Email:       format.NullString(c.Email),
		PhoneNumber: format.NullString(c.PhoneNumber),
		Address:     format.NullString(c.Address),
		City:        format.NullString(c.City),
		State:       format.NullString(c.State),
		PinCode:     format.NullString(c.PinCode),
		Gstin:       format.NullString(c.Gstin),
		CreatedAt:   format.Timestamp(c.CreatedAt, format.PlatformTZ),
		UpdatedAt:   format.Timestamp(c.UpdatedAt, format.PlatformTZ),
	}
	if c.CurrentSubscriptionID.Valid && c.PlanID.Valid {
		res.CurrentSubscription = &SubscriptionRef{
			ID:        c.CurrentSubscriptionID.Int64,
			Plan:      PlanRef{ID: c.PlanID.Int64, Code: c.PlanCode.String, Name: c.PlanName.String},
			Status:    string(c.SubStatus.SubscriptionStatus),
			ValidFrom: format.NullDate(c.SubValidFrom),
			ValidTill: format.NullDate(c.SubValidTill),
		}
	}
	return res
}
