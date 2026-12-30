package marketing

import (
	"context"
	"database/sql"
	"errors"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/store/publicdb"
)

// Campaign statuses, worked out by the ListCampaigns query.
const (
	campaignActive    = "active"
	campaignPaused    = "paused"
	campaignScheduled = "scheduled"
	campaignEnded     = "ended"
)

type CampaignFilter struct {
	Status, Source, Search sql.NullString
	Limit, Offset          int32
}

func (s *Service) Campaigns(ctx context.Context, f CampaignFilter) ([]CampaignResource, int64, error) {
	rows, err := s.q.ListCampaigns(ctx, publicdb.ListCampaignsParams{
		Today: s.today(), Status: f.Status, UtmSource: f.Source, Search: f.Search, Limit: f.Limit, Offset: f.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountCampaigns(ctx, publicdb.CountCampaignsParams{
		Today: s.today(), Status: f.Status, UtmSource: f.Source, Search: f.Search,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]CampaignResource, len(rows))
	for i, r := range rows {
		out[i] = newCampaign(r)
	}
	return out, total, nil
}

// CampaignSummary is the totals over every campaign, and the sources to filter by.
func (s *Service) CampaignSummary(ctx context.Context) (CampaignSummary, error) {
	sum, err := s.q.SumCampaigns(ctx, s.today().Time)
	if err != nil {
		return CampaignSummary{}, err
	}
	sources, err := s.q.ListCampaignSources(ctx)
	return CampaignSummary{Active: sum.Active, Visits: sum.Visits, Leads: sum.Leads, Sources: sources}, err
}

func (s *Service) Campaign(ctx context.Context, id int64) (CampaignResource, error) {
	c, err := s.find(ctx, publicdb.ListCampaignsParams{ID: null.ID(&id)})
	if err != nil {
		return CampaignResource{}, err
	}
	return newCampaign(c), nil
}

func (s *Service) CreateCampaign(ctx context.Context, in CampaignInput) (CampaignResource, error) {
	errs := httpx.Errors{}
	if errs.Required("slug", in.Slug) && !slugPattern.MatchString(*in.Slug) {
		errs.Add("slug", "slug must be 2 to 4 letters or digits")
	}
	if errs.Any() {
		return CampaignResource{}, httpx.Validation(errs)
	}
	// Name the campaign that has the slug; the unique key still guards against two saves at once.
	if other, err := s.find(ctx, publicdb.ListCampaignsParams{Slug: null.String(in.Slug)}); err == nil {
		return CampaignResource{}, httpx.FieldError("slug", "already used by "+other.Name)
	} else if !isNotFound(err) {
		return CampaignResource{}, err
	}
	id, err := s.q.CreateCampaign(ctx, publicdb.CreateCampaignParams{
		Name: *in.Name, Slug: *in.Slug, LandingPath: *in.LandingPath, UtmSource: *in.UtmSource, UtmMedium: *in.UtmMedium,
		UtmCampaign: null.String(in.UtmCampaign), UtmTerm: null.String(in.UtmTerm), UtmContent: null.String(in.UtmContent),
		StartsOn: in.starts, EndsOn: in.ends, Now: s.now(),
	})
	if err != nil {
		return CampaignResource{}, err
	}
	return s.Campaign(ctx, id)
}

// UpdateCampaign changes where the link goes from now on. The slug stays: it may already be printed.
func (s *Service) UpdateCampaign(ctx context.Context, id int64, in CampaignInput) (CampaignResource, error) {
	c, err := s.find(ctx, publicdb.ListCampaignsParams{ID: null.ID(&id)})
	if err != nil {
		return CampaignResource{}, err
	}
	if in.Slug != nil && *in.Slug != c.Slug {
		return CampaignResource{}, httpx.FieldError("slug", "slug cannot change after create")
	}
	err = s.q.UpdateCampaign(ctx, publicdb.UpdateCampaignParams{
		ID: id, Name: *in.Name, LandingPath: *in.LandingPath, UtmSource: *in.UtmSource, UtmMedium: *in.UtmMedium,
		UtmCampaign: null.String(in.UtmCampaign), UtmTerm: null.String(in.UtmTerm), UtmContent: null.String(in.UtmContent),
		StartsOn: in.starts, EndsOn: in.ends, Now: s.now(),
	})
	if err != nil {
		return CampaignResource{}, err
	}
	return s.Campaign(ctx, id)
}

// PauseCampaign pauses or resumes. A paused link still opens its page; it is not counted or tagged.
func (s *Service) PauseCampaign(ctx context.Context, id int64, paused bool) (CampaignResource, error) {
	if _, err := s.q.SetCampaignPaused(ctx, publicdb.SetCampaignPausedParams{ID: id, IsPaused: paused, Now: s.now()}); err != nil {
		return CampaignResource{}, err
	}
	return s.Campaign(ctx, id)
}

// OpenLink is where /c/<slug> goes. Only an active campaign is tagged; count is false for robots.
func (s *Service) OpenLink(ctx context.Context, slug string, count bool) (LinkTarget, error) {
	c, err := s.find(ctx, publicdb.ListCampaignsParams{Slug: null.String(&slug)})
	if err != nil {
		return LinkTarget{}, err
	}
	if c.Status != campaignActive {
		return LinkTarget{Path: c.LandingPath}, nil
	}
	if count {
		if err := s.q.CountCampaignVisit(ctx, c.ID); err != nil {
			return LinkTarget{}, err
		}
	}
	return newLinkTarget(c), nil
}

// ---------- helpers ----------

func (s *Service) find(ctx context.Context, p publicdb.ListCampaignsParams) (publicdb.ListCampaignsRow, error) {
	p.Today, p.Limit = s.today(), 1
	rows, err := s.q.ListCampaigns(ctx, p)
	if err != nil {
		return publicdb.ListCampaignsRow{}, err
	}
	if len(rows) == 0 {
		return publicdb.ListCampaignsRow{}, httpx.NotFound("campaign not found")
	}
	return rows[0], nil
}

func isNotFound(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Code == httpx.CodeNotFound
}
