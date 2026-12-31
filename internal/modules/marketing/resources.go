package marketing

import (
	"encoding/json"

	"hms_backend/internal/core/format"
	"hms_backend/internal/store/publicdb"
)

// CampaignResource is the §B7.1 object. utm_campaign is null when the link uses the slug.
type CampaignResource struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	LandingPath string  `json:"landing_path"`
	UtmSource   string  `json:"utm_source"`
	UtmMedium   string  `json:"utm_medium"`
	UtmCampaign *string `json:"utm_campaign"`
	UtmTerm     *string `json:"utm_term"`
	UtmContent  *string `json:"utm_content"`
	StartsOn    string  `json:"starts_on"`
	EndsOn      *string `json:"ends_on"`
	Status      string  `json:"status"`
	Visits      int64   `json:"visits"`
	Leads       int64   `json:"leads"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func newCampaign(c publicdb.ListCampaignsRow) CampaignResource {
	return CampaignResource{
		ID: c.ID, Name: c.Name, Slug: c.Slug, LandingPath: c.LandingPath, UtmSource: c.UtmSource, UtmMedium: c.UtmMedium,
		UtmCampaign: format.NullString(c.UtmCampaign), UtmTerm: format.NullString(c.UtmTerm), UtmContent: format.NullString(c.UtmContent),
		StartsOn: format.Date(c.StartsOn), EndsOn: format.NullDate(c.EndsOn), Status: c.Status, Visits: c.Visits, Leads: c.Leads,
		CreatedAt: format.Timestamp(c.CreatedAt, format.PlatformTZ), UpdatedAt: format.Timestamp(c.UpdatedAt, format.PlatformTZ),
	}
}

type CampaignSummary struct {
	Active  int64    `json:"active"`
	Visits  int64    `json:"visits"`
	Leads   int64    `json:"leads"`
	Sources []string `json:"sources"`
}

// LinkTarget is what the website redirects a short link to. No slug = open the page without tags.
type LinkTarget struct {
	Path        string  `json:"path"`
	Slug        *string `json:"slug"`
	UtmSource   *string `json:"utm_source"`
	UtmMedium   *string `json:"utm_medium"`
	UtmCampaign *string `json:"utm_campaign"`
	UtmTerm     *string `json:"utm_term"`
	UtmContent  *string `json:"utm_content"`
}

func newLinkTarget(c publicdb.ListCampaignsRow) LinkTarget {
	t := LinkTarget{
		Path: c.LandingPath, Slug: &c.Slug, UtmSource: &c.UtmSource, UtmMedium: &c.UtmMedium, UtmCampaign: &c.Slug,
		UtmTerm: format.NullString(c.UtmTerm), UtmContent: format.NullString(c.UtmContent),
	}
	if c.UtmCampaign.Valid {
		t.UtmCampaign = &c.UtmCampaign.String
	}
	return t
}

type CampaignRef struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// LeadResource is the §B6.1 object.
type LeadResource struct {
	ID           int64           `json:"id"`
	Name         string          `json:"name"`
	Organisation string          `json:"organisation"`
	Email        string          `json:"email"`
	Phone        string          `json:"phone"`
	Role         string          `json:"role"`
	Topic        string          `json:"topic"`
	Message      string          `json:"message"`
	Status       string          `json:"status"`
	Campaign     *CampaignRef    `json:"campaign"`
	UtmSource    *string         `json:"utm_source"`
	Plan         *string         `json:"plan"`
	PlanUsers    *int32          `json:"plan_users"`
	Metadata     json.RawMessage `json:"metadata"` // null when nil
	ContactedAt  *string         `json:"contacted_at"`
	CreatedAt    string          `json:"created_at"`
	UpdatedAt    string          `json:"updated_at"`
}

func newLead(l publicdb.ListLeadsRow) LeadResource {
	res := LeadResource{
		ID: l.ID, Name: l.Name, Organisation: l.Organisation, Email: l.Email, Phone: l.Phone, Role: l.Role, Topic: l.Topic,
		Message: l.Message, Status: string(l.Status), UtmSource: format.NullString(l.UtmSource),
		Plan: format.NullString(l.Plan), PlanUsers: format.NullInt32(l.PlanUsers),
		ContactedAt: format.NullTimestamp(l.ContactedAt, format.PlatformTZ),
		CreatedAt:   format.Timestamp(l.CreatedAt, format.PlatformTZ), UpdatedAt: format.Timestamp(l.UpdatedAt, format.PlatformTZ),
	}
	if l.CampaignID.Valid {
		res.Campaign = &CampaignRef{ID: l.CampaignID.Int64, Slug: l.CampaignSlug.String, Name: l.CampaignName.String}
	}
	if l.Metadata.Valid {
		res.Metadata = json.RawMessage(l.Metadata.String)
	}
	return res
}

type LeadSummary struct {
	New       int64         `json:"new"`
	Contacted int64         `json:"contacted"`
	Closed    int64         `json:"closed"`
	Last7Days int64         `json:"last_7_days"`
	Campaigns []CampaignRef `json:"campaigns"`
}
