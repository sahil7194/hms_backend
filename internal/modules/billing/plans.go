package billing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/store/publicdb"
)

func (s *Service) Plans(ctx context.Context, search sql.NullString, active sql.NullBool, limit, offset int32) ([]PlanResource, int64, error) {
	rows, err := s.q.ListPlans(ctx, publicdb.ListPlansParams{Search: search, IsActive: active, Limit: limit, Offset: offset})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountPlans(ctx, publicdb.CountPlansParams{Search: search, IsActive: active})
	if err != nil {
		return nil, 0, err
	}
	out := make([]PlanResource, len(rows))
	for i, r := range rows {
		out[i] = newPlan(publicdb.SubscriptionPlan{
			ID: r.ID, Code: r.Code, Name: r.Name, Description: r.Description, Price: r.Price, ValidityMonths: r.ValidityMonths,
			MaxDoctors: r.MaxDoctors, MaxUsers: r.MaxUsers, Features: r.Features, IsActive: r.IsActive,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}, &r.ClinicsCount)
	}
	return out, total, nil
}

// PlansOnSale is the clinic-facing list: active plans, without how many clinics use them.
func (s *Service) PlansOnSale(ctx context.Context) ([]PlanResource, error) {
	out, _, err := s.Plans(ctx, sql.NullString{}, sql.NullBool{Bool: true, Valid: true}, httpx.MaxPerPage, 0)
	for i := range out {
		out[i].ClinicsCount = nil
	}
	return out, err
}

func (s *Service) Plan(ctx context.Context, id int64) (PlanResource, error) {
	p, err := findPlan(ctx, s.q, id)
	if err != nil {
		return PlanResource{}, err
	}
	n, err := s.q.CountPlanClinics(ctx, id)
	return newPlan(p, &n), err
}

func (s *Service) CreatePlan(ctx context.Context, in PlanInput) (PlanResource, error) {
	errs := httpx.Errors{}
	if errs.Required("code", in.Code) && !planCodePattern.MatchString(*in.Code) {
		errs.Add("code", "code must be lower snake_case, 2–50 characters")
	}
	if errs.Any() {
		return PlanResource{}, httpx.Validation(errs)
	}
	p, err := s.q.CreatePlan(ctx, publicdb.CreatePlanParams{
		Code: *in.Code, Name: *in.Name, Description: null.String(in.Description), Price: in.price.String(),
		ValidityMonths: *in.ValidityMonths, MaxDoctors: null.Int32(in.MaxDoctors), MaxUsers: null.Int32(in.MaxUsers),
		Features: features(in.Features), IsActive: in.IsActive == nil || *in.IsActive, Now: s.now(),
	})
	if err != nil {
		return PlanResource{}, err
	}
	return s.Plan(ctx, p.ID)
}

// UpdatePlan changes what new subscriptions get; existing ones keep their snapshot.
func (s *Service) UpdatePlan(ctx context.Context, id int64, in PlanInput) (PlanResource, error) {
	p, err := findPlan(ctx, s.q, id)
	if err != nil {
		return PlanResource{}, err
	}
	if in.Code != nil && *in.Code != p.Code {
		return PlanResource{}, httpx.FieldError("code", "code cannot change after create")
	}
	active := p.IsActive
	if in.IsActive != nil {
		active = *in.IsActive
	}
	err = s.q.UpdatePlan(ctx, publicdb.UpdatePlanParams{
		ID: id, Name: *in.Name, Description: null.String(in.Description), Price: in.price.String(),
		ValidityMonths: *in.ValidityMonths, MaxDoctors: null.Int32(in.MaxDoctors), MaxUsers: null.Int32(in.MaxUsers),
		Features: features(in.Features), IsActive: active, Now: s.now(),
	})
	if err != nil {
		return PlanResource{}, err
	}
	return s.Plan(ctx, id)
}

func (s *Service) DeletePlan(ctx context.Context, id int64) error {
	if _, err := findPlan(ctx, s.q, id); err != nil {
		return err
	}
	n, err := s.q.CountPlanClinics(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return httpx.Conflict(httpx.CodeConflict, fmt.Sprintf("%d clinic(s) are on this plan; make it inactive instead", n))
	}
	return s.q.SoftDeletePlan(ctx, publicdb.SoftDeletePlanParams{ID: id, Now: null.Time(s.now())})
}

func findPlan(ctx context.Context, q *publicdb.Queries, id int64) (publicdb.SubscriptionPlan, error) {
	p, err := q.GetPlan(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return p, httpx.NotFound("plan not found")
	}
	return p, err
}

func features(f map[string]bool) string {
	if f == nil {
		return "{}"
	}
	b, _ := json.Marshal(f) // map[string]bool always encodes
	return string(b)
}
