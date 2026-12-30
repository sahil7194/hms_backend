package marketing

import (
	"database/sql"
	"regexp"
	"strings"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9]{2,4}$`)
	pathPattern = regexp.MustCompile(`^/([a-z0-9]+(-[a-z0-9]+)*(/[a-z0-9]+(-[a-z0-9]+)*)*)?$`) // on the website only
	tagPattern  = regexp.MustCompile(`^[a-z0-9_.-]+$`)
)

const (
	maxTag     = 60
	maxMessage = 5000
)

// CampaignInput is POST and PUT /platform/campaigns (§B7.1).
type CampaignInput struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	LandingPath *string `json:"landing_path"`
	UtmSource   *string `json:"utm_source"`
	UtmMedium   *string `json:"utm_medium"`
	UtmCampaign *string `json:"utm_campaign"`
	UtmTerm     *string `json:"utm_term"`
	UtmContent  *string `json:"utm_content"`
	StartsOn    *string `json:"starts_on"`
	EndsOn      *string `json:"ends_on"`

	starts time.Time
	ends   sql.NullTime
}

func (r *CampaignInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	required(errs, "name", r.Name, 100)
	if r.Slug != nil {
		*r.Slug = strings.ToLower(strings.TrimSpace(*r.Slug))
	}
	if required(errs, "landing_path", r.LandingPath, 100) && !pathPattern.MatchString(*r.LandingPath) {
		errs.Add("landing_path", "landing_path must be a page of the website, e.g. /pricing")
	}
	if errs.Required("utm_source", r.UtmSource) {
		tag(errs, "utm_source", r.UtmSource)
	}
	if errs.Required("utm_medium", r.UtmMedium) {
		tag(errs, "utm_medium", r.UtmMedium)
	}
	tag(errs, "utm_campaign", r.UtmCampaign)
	tag(errs, "utm_term", r.UtmTerm)
	tag(errs, "utm_content", r.UtmContent)

	r.starts = date(errs, "starts_on", r.StartsOn)
	if r.EndsOn != nil && *r.EndsOn != "" {
		r.ends = null.Time(date(errs, "ends_on", r.EndsOn))
		if !errs.Has("starts_on") && !errs.Has("ends_on") && r.ends.Time.Before(r.starts) {
			errs.Add("ends_on", "ends_on cannot be before starts_on")
		}
	}
	return errs
}

// CampaignStatusInput is PATCH /platform/campaigns/{id}/status.
type CampaignStatusInput struct {
	Status *string `json:"status"`
}

func (r *CampaignStatusInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("status", r.Status) {
		errs.OneOf("status", r.Status, campaignActive, campaignPaused)
	}
	return errs
}

// LeadInput is POST /website/leads (§B6.4). The campaign fields come from the link the visitor used.
type LeadInput struct {
	Name         *string `json:"name"`
	Organisation *string `json:"organisation"`
	Email        *string `json:"email"`
	Phone        *string `json:"phone"`
	Role         *string `json:"role"`
	Topic        *string `json:"topic"`
	Message      *string `json:"message"`

	CampaignSlug *string `json:"campaign_slug"`
	UtmSource    *string `json:"utm_source"`
	UtmMedium    *string `json:"utm_medium"`
	UtmCampaign  *string `json:"utm_campaign"`
}

func (r *LeadInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	required(errs, "name", r.Name, 150)
	required(errs, "organisation", r.Organisation, 200)
	if required(errs, "email", r.Email, 255) {
		errs.Email("email", r.Email)
	}
	if required(errs, "phone", r.Phone, 20) {
		errs.Phone("phone", r.Phone)
	}
	required(errs, "role", r.Role, 60)
	required(errs, "topic", r.Topic, 60)
	required(errs, "message", r.Message, maxMessage)
	// Anyone can edit the tags in a link. Bad ones are dropped: the message matters more.
	for _, t := range []**string{&r.CampaignSlug, &r.UtmSource, &r.UtmMedium, &r.UtmCampaign} {
		probe := httpx.Errors{}
		tag(probe, "tag", *t)
		if probe.Any() {
			*t = nil
		}
	}
	return errs
}

// LeadStatusInput is PATCH /platform/leads/{id}/status.
type LeadStatusInput struct {
	Status *string `json:"status"`
}

func (r *LeadStatusInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if errs.Required("status", r.Status) {
		errs.OneOf("status", r.Status, "new", "contacted", "closed")
	}
	return errs
}

// LeadCampaignInput is PUT /platform/leads/{id}/campaign. Null or blank = none.
type LeadCampaignInput struct {
	CampaignSlug *string `json:"campaign_slug"`
	UtmSource    *string `json:"utm_source"`
}

func (r *LeadCampaignInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if r.CampaignSlug != nil {
		*r.CampaignSlug = strings.ToLower(strings.TrimSpace(*r.CampaignSlug))
	}
	tag(errs, "utm_source", r.UtmSource)
	return errs
}

// ---------- helpers ----------

// required trims v and checks it is there and not too long.
func required(errs httpx.Errors, field string, v *string, max int) bool {
	if !errs.Required(field, v) {
		return false
	}
	*v = strings.TrimSpace(*v)
	errs.MaxLen(field, v, max)
	return !errs.Has(field)
}

// tag puts a utm value in the form links use: "Face Book" → face_book. Blank is allowed.
func tag(errs httpx.Errors, field string, v *string) {
	if v == nil {
		return
	}
	*v = strings.Join(strings.Fields(strings.ToLower(*v)), "_")
	if *v == "" {
		return
	}
	errs.MaxLen(field, v, maxTag)
	if !tagPattern.MatchString(*v) {
		errs.Add(field, field+" can have only letters, digits, dots, dashes and underscores")
	}
}

func date(errs httpx.Errors, field string, v *string) time.Time {
	if !errs.Required(field, v) {
		return time.Time{}
	}
	d, err := format.ParseDate(*v)
	if err != nil {
		errs.Add(field, field+" must be in DD-MM-YYYY format")
	}
	return d
}
