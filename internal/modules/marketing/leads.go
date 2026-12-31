package marketing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/store/publicdb"
)

const recentLeadDays = 7

type LeadFilter struct {
	Status, Topic, Campaign, Search sql.NullString // Campaign is a slug
	NoCampaign                      bool
	Limit, Offset                   int32
}

func (s *Service) Leads(ctx context.Context, f LeadFilter) ([]LeadResource, int64, error) {
	phone := phoneDigits(f.Search.String)
	rows, err := s.q.ListLeads(ctx, publicdb.ListLeadsParams{
		Status: f.Status, Topic: f.Topic, Campaign: f.Campaign, NoCampaign: f.NoCampaign, Search: f.Search, Phone: phone,
		Limit: f.Limit, Offset: f.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountLeads(ctx, publicdb.CountLeadsParams{
		Status: f.Status, Topic: f.Topic, Campaign: f.Campaign, NoCampaign: f.NoCampaign, Search: f.Search, Phone: phone,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]LeadResource, len(rows))
	for i, r := range rows {
		out[i] = newLead(r)
	}
	return out, total, nil
}

// LeadSummary is the totals over every lead, and the campaigns to pick from.
func (s *Service) LeadSummary(ctx context.Context) (LeadSummary, error) {
	sum, err := s.q.SumLeads(ctx, s.now().Add(-recentLeadDays*24*time.Hour))
	if err != nil {
		return LeadSummary{}, err
	}
	options, err := s.q.ListCampaignOptions(ctx)
	if err != nil {
		return LeadSummary{}, err
	}
	out := LeadSummary{New: sum.New, Contacted: sum.Contacted, Closed: sum.Closed, Last7Days: sum.Recent, Campaigns: make([]CampaignRef, len(options))}
	for i, o := range options {
		out.Campaigns[i] = CampaignRef(o)
	}
	return out, nil
}

func (s *Service) Lead(ctx context.Context, id int64) (LeadResource, error) {
	r, err := s.findLead(ctx, id)
	if err != nil {
		return LeadResource{}, err
	}
	return newLead(r), nil
}

// SetLeadStatus keeps the first time the lead was contacted; going back to new clears it.
func (s *Service) SetLeadStatus(ctx context.Context, id int64, status publicdb.WebsiteLeadStatus) (LeadResource, error) {
	l, err := s.findLead(ctx, id)
	if err != nil {
		return LeadResource{}, err
	}
	at := l.ContactedAt
	switch {
	case status == publicdb.WebsiteLeadStatusNew:
		at = sql.NullTime{}
	case status == publicdb.WebsiteLeadStatusContacted && !at.Valid:
		at = null.Time(s.now())
	}
	if _, err := s.q.SetLeadStatus(ctx, publicdb.SetLeadStatusParams{ID: id, Status: status, ContactedAt: at, Now: s.now()}); err != nil {
		return LeadResource{}, err
	}
	return s.Lead(ctx, id)
}

// SetLeadCampaign corrects what the link recorded, or fills it in for someone who came without one.
func (s *Service) SetLeadCampaign(ctx context.Context, id int64, in LeadCampaignInput) (LeadResource, error) {
	campaign := sql.NullInt64{}
	if slug := null.String(in.CampaignSlug); slug.Valid {
		cid, err := s.q.FindCampaignBySlug(ctx, slug.String)
		if errors.Is(err, sql.ErrNoRows) {
			return LeadResource{}, httpx.FieldError("campaign_slug", "no campaign has this slug")
		}
		if err != nil {
			return LeadResource{}, err
		}
		campaign = null.ID(&cid)
	}
	_, err := s.q.SetLeadCampaign(ctx, publicdb.SetLeadCampaignParams{ID: id, CampaignID: campaign, UtmSource: null.String(in.UtmSource), Now: s.now()})
	if err != nil {
		return LeadResource{}, err
	}
	return s.Lead(ctx, id)
}

// CreateLead saves a message from the website. Tags that match no campaign never lose the lead.
func (s *Service) CreateLead(ctx context.Context, in LeadInput) error {
	campaign, err := s.campaignOf(ctx, in)
	if err != nil {
		return err
	}
	metadata := sql.NullString{}
	if in.Metadata != nil {
		b, err := json.Marshal(in.Metadata)
		if err != nil {
			return err
		}
		metadata = sql.NullString{String: string(b), Valid: true}
	}
	_, err = s.q.CreateLead(ctx, publicdb.CreateLeadParams{
		Name: *in.Name, Organisation: *in.Organisation, Email: *in.Email, Phone: *in.Phone, Role: *in.Role, Topic: *in.Topic, Message: *in.Message,
		CampaignID: campaign, UtmSource: null.String(in.UtmSource),
		Plan: null.String(in.Plan), PlanUsers: null.Int32(in.PlanUsers), Metadata: metadata, Now: s.now(),
	})
	return err
}

// ---------- helpers ----------

// campaignOf finds the campaign by the short link's slug, else by the tags of the full link.
func (s *Service) campaignOf(ctx context.Context, in LeadInput) (sql.NullInt64, error) {
	if slug := null.String(in.CampaignSlug); slug.Valid {
		id, err := s.q.FindCampaignBySlug(ctx, strings.ToLower(slug.String))
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return null.ID(&id), err
		}
	}
	source, tag := null.String(in.UtmSource), null.String(in.UtmCampaign)
	if !source.Valid || !tag.Valid {
		return sql.NullInt64{}, nil
	}
	id, err := s.q.FindCampaignByTags(ctx, publicdb.FindCampaignByTagsParams{
		UtmSource: source.String, UtmCampaign: tag.String, UtmMedium: null.String(in.UtmMedium),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return sql.NullInt64{}, nil
	}
	return null.ID(&id), err
}

func (s *Service) findLead(ctx context.Context, id int64) (publicdb.ListLeadsRow, error) {
	rows, err := s.q.ListLeads(ctx, publicdb.ListLeadsParams{ID: null.ID(&id), Limit: 1})
	if err != nil {
		return publicdb.ListLeadsRow{}, err
	}
	if len(rows) == 0 {
		return publicdb.ListLeadsRow{}, httpx.NotFound("lead not found")
	}
	return rows[0], nil
}

var phoneSearch = regexp.MustCompile(`^[+0-9][0-9 -]{2,}$`)

// phoneDigits lets "98765 43210" find +919876543210. Not a phone number = null.
func phoneDigits(search string) sql.NullString {
	if !phoneSearch.MatchString(search) {
		return sql.NullString{}
	}
	d := strings.NewReplacer("+", "", " ", "", "-", "").Replace(search)
	return sql.NullString{String: d, Valid: d != ""}
}
