package marketing

import (
	"net/http"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/store/publicdb"
)

type Controller struct{ svc *Service }

// ---------- leads ----------

// Leads GET /platform/leads?status=&topic=&campaign=<slug>&no_campaign=true&search=
func (c *Controller) Leads(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	f := LeadFilter{
		Status: lq.Text("status"), Topic: lq.Text("topic"), Campaign: lq.Text("campaign"), NoCampaign: lq.Bool("no_campaign").Bool,
		Search: lq.Search, Limit: lq.Limit(), Offset: lq.Offset(),
	}
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Leads(r.Context(), f)
	if err != nil {
		return err
	}
	httpx.List(w, "leads fetched", rows, lq.Meta(total))
	return nil
}

func (c *Controller) LeadSummary(w http.ResponseWriter, r *http.Request) error {
	res, err := c.svc.LeadSummary(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, "lead summary fetched", res)
	return nil
}

func (c *Controller) Lead(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Lead(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "lead fetched", res)
	return nil
}

func (c *Controller) SetLeadStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req LeadStatusInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.SetLeadStatus(r.Context(), id, publicdb.WebsiteLeadStatus(*req.Status))
	if err != nil {
		return err
	}
	httpx.OK(w, "lead status updated", res)
	return nil
}

func (c *Controller) SetLeadCampaign(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req LeadCampaignInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.SetLeadCampaign(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, "lead campaign updated", res)
	return nil
}

// CreateLead POST /website/leads
func (c *Controller) CreateLead(w http.ResponseWriter, r *http.Request) error {
	var req LeadInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	if err := c.svc.CreateLead(r.Context(), req); err != nil {
		return err
	}
	httpx.Created(w, "lead saved", nil)
	return nil
}

// Subscribe POST /website/subscribers
func (c *Controller) Subscribe(w http.ResponseWriter, r *http.Request) error {
	var req SubscriberInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	if err := c.svc.Subscribe(r.Context(), req); err != nil {
		return err
	}
	httpx.Created(w, "subscriber saved", nil)
	return nil
}

// ---------- campaigns ----------

// Campaigns GET /platform/campaigns?status=&utm_source=&search=
func (c *Controller) Campaigns(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	if err := lq.Err(); err != nil {
		return err
	}
	rows, total, err := c.svc.Campaigns(r.Context(), CampaignFilter{
		Status: lq.Text("status"), Source: lq.Text("utm_source"), Search: lq.Search, Limit: lq.Limit(), Offset: lq.Offset(),
	})
	if err != nil {
		return err
	}
	httpx.List(w, "campaigns fetched", rows, lq.Meta(total))
	return nil
}

func (c *Controller) CampaignSummary(w http.ResponseWriter, r *http.Request) error {
	res, err := c.svc.CampaignSummary(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, "campaign summary fetched", res)
	return nil
}

func (c *Controller) Campaign(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := c.svc.Campaign(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.OK(w, "campaign fetched", res)
	return nil
}

func (c *Controller) CreateCampaign(w http.ResponseWriter, r *http.Request) error {
	var req CampaignInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.CreateCampaign(r.Context(), req)
	if err != nil {
		return err
	}
	httpx.Created(w, "campaign created", res)
	return nil
}

func (c *Controller) UpdateCampaign(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req CampaignInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.UpdateCampaign(r.Context(), id, req)
	if err != nil {
		return err
	}
	httpx.OK(w, "campaign updated", res)
	return nil
}

// SetCampaignStatus PATCH /platform/campaigns/{id}/status: "paused" or "active".
func (c *Controller) SetCampaignStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var req CampaignStatusInput
	if err := httpx.Decode(w, r, &req); err != nil {
		return err
	}
	res, err := c.svc.PauseCampaign(r.Context(), id, *req.Status == campaignPaused)
	if err != nil {
		return err
	}
	httpx.OK(w, "campaign status updated", res)
	return nil
}

// OpenLink POST /website/campaigns/{slug}/open?count=false
func (c *Controller) OpenLink(w http.ResponseWriter, r *http.Request) error {
	res, err := c.svc.OpenLink(r.Context(), r.PathValue("slug"), r.URL.Query().Get("count") != "false")
	if err != nil {
		return err
	}
	httpx.OK(w, "link opened", res)
	return nil
}
