package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/store/clinicdb"
	"hms_backend/internal/store/publicdb"
)

// Clinic is what starting a subscription needs to know about the clinic.
type Clinic struct {
	ID       int64
	Name     string
	Gstin    sql.NullString
	Timezone string
}

type SubscriptionFilter struct {
	ClinicID, PlanID sql.NullInt64
	Status           sql.NullString
	ExpiringInDays   *int
	Sort             string
	Limit, Offset    int32
}

func (s *Service) Subscriptions(ctx context.Context, f SubscriptionFilter, tz string) ([]SubscriptionResource, int64, error) {
	today := dateIn(s.now(), format.PlatformTZ)
	var till sql.NullTime
	if f.ExpiringInDays != nil {
		till = null.Time(today.AddDate(0, 0, *f.ExpiringInDays))
	}
	rows, err := s.q.ListSubscriptions(ctx, publicdb.ListSubscriptionsParams{
		ClinicID: f.ClinicID, PlanID: f.PlanID, Status: f.Status, ExpiringTill: till, Today: today,
		Sort: f.Sort, Limit: f.Limit, Offset: f.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountSubscriptions(ctx, publicdb.CountSubscriptionsParams{
		ClinicID: f.ClinicID, PlanID: f.PlanID, Status: f.Status, ExpiringTill: till, Today: today,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]SubscriptionResource, len(rows))
	for i, r := range rows {
		out[i] = newSubscription(publicdb.GetSubscriptionRow(r), tz)
	}
	return out, total, nil
}

// ClinicSubscriptions is the history of one clinic; 404 when the clinic does not exist.
func (s *Service) ClinicSubscriptions(ctx context.Context, clinicID int64, f SubscriptionFilter) ([]SubscriptionResource, int64, error) {
	if _, err := findClinic(ctx, s.q, clinicID); err != nil {
		return nil, 0, err
	}
	f.ClinicID = null.ID(&clinicID)
	return s.Subscriptions(ctx, f, format.PlatformTZ)
}

func (s *Service) Subscription(ctx context.Context, id int64) (SubscriptionDetail, error) {
	sub, err := findSubscription(ctx, s.q, id)
	if err != nil {
		return SubscriptionDetail{}, err
	}
	invoices, _, err := s.Invoices(ctx, InvoiceFilter{SubscriptionID: null.ID(&id), Limit: httpx.MaxPerPage}, format.PlatformTZ)
	if err != nil {
		return SubscriptionDetail{}, err
	}
	return SubscriptionDetail{SubscriptionResource: newSubscription(sub, format.PlatformTZ), Invoices: invoices}, nil
}

// Current is the clinic's own plan with usage; nil when it never had one.
func (s *Service) Current(ctx context.Context, t *tenant.Tenant) (*CurrentSubscription, error) {
	c, err := findClinic(ctx, s.q, t.ClinicID)
	if err != nil || !c.CurrentSubscriptionID.Valid {
		return nil, err
	}
	sub, err := findSubscription(ctx, s.q, c.CurrentSubscriptionID.Int64)
	if err != nil {
		return nil, err
	}
	res := &CurrentSubscription{SubscriptionResource: newSubscription(sub, t.Timezone)}
	res.Usage.Users, err = s.q.CountUsers(ctx, publicdb.CountUsersParams{
		ClinicID: null.ID(&t.ClinicID), IsActive: sql.NullBool{Bool: true, Valid: true},
	})
	if err != nil {
		return nil, err
	}
	err = tenant.TxSchema(ctx, s.db, t.Schema, func(q *clinicdb.Queries) error {
		res.Usage.Doctors, err = q.CountActiveDoctors(ctx)
		return err
	})
	return res, err
}

// Assign starts or renews a plan for a clinic and raises the invoice (§B3.1).
func (s *Service) Assign(ctx context.Context, clinicID int64, in SubscriptionInput) (SubscriptionResource, error) {
	var id int64
	err := s.inTx(ctx, func(q *publicdb.Queries) error {
		if _, err := q.LockClinic(ctx, clinicID); err != nil {
			return err
		}
		c, err := findClinic(ctx, q, clinicID)
		if err != nil {
			return err
		}
		if c.Status == publicdb.ClinicStatusClosed || c.Status == publicdb.ClinicStatusProvisioning {
			return httpx.Conflict(httpx.CodeConflict, "cannot assign a plan to a "+string(c.Status)+" clinic")
		}
		plan, err := q.GetPlan(ctx, *in.PlanID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !plan.IsActive) {
			return httpx.FieldError("subscription_plan_id", "selected plan does not exist or is no longer sold")
		}
		if err != nil {
			return err
		}
		id, err = Start(ctx, q, Clinic{ID: c.ID, Name: c.Name, Gstin: c.Gstin, Timezone: c.Timezone}, plan,
			publicdb.SubscriptionStatus(*in.Status), in.from, in.AutoRenew, in.Coupon, s.now())
		return err
	})
	if err != nil {
		return SubscriptionResource{}, err
	}
	return s.subscription(ctx, id)
}

// Start creates a subscription with the plan's price and limits copied in, raises its invoice
// and points the clinic at the right subscription. Also used by onboarding. The caller holds
// the clinic lock (or has just created the clinic). A coupon discounts this invoice only; the
// subscription keeps the plan price.
func Start(ctx context.Context, q *publicdb.Queries, c Clinic, plan publicdb.SubscriptionPlan,
	status publicdb.SubscriptionStatus, from time.Time, autoRenew bool, coupon *string, now time.Time,
) (int64, error) {
	till := format.AddMonths(from, int(plan.ValidityMonths)).AddDate(0, 0, -1)
	if err := checkOverlap(ctx, q, c.ID, 0, from, till, "valid_from"); err != nil {
		return 0, err
	}
	var off discount
	if coupon != nil {
		var err error
		if off, err = takeCoupon(ctx, q, *coupon, c.ID, plan, now); err != nil {
			return 0, err
		}
	}
	sub, err := q.CreateSubscription(ctx, publicdb.CreateSubscriptionParams{
		ClinicID: c.ID, SubscriptionPlanID: plan.ID, Status: status, Price: plan.Price,
		MaxDoctors: plan.MaxDoctors, MaxUsers: plan.MaxUsers, ValidFrom: from, ValidTill: till, AutoRenew: autoRenew, Now: now,
	})
	if err != nil {
		return 0, err
	}
	if err := raiseInvoice(ctx, q, c, sub, off, now); err != nil {
		return 0, err
	}
	return sub.ID, syncCurrent(ctx, q, c.ID, c.Timezone, now)
}

// Patch switches auto_renew and / or extends valid_till.
func (s *Service) Patch(ctx context.Context, id int64, in SubscriptionPatch) (SubscriptionResource, error) {
	err := s.changeSubscription(ctx, id, func(q *publicdb.Queries, sub publicdb.GetSubscriptionRow, now time.Time) error {
		if !isLive(sub.Status) {
			return httpx.Conflict(httpx.CodeConflict, "only active or trial subscriptions can be changed")
		}
		till, renew := sub.ValidTill, sub.AutoRenew
		if in.ValidTill != nil {
			till = in.till
			if !till.After(sub.ValidTill) {
				return httpx.FieldError("valid_till", "valid_till must be after the current end date "+format.Date(sub.ValidTill))
			}
			if err := checkOverlap(ctx, q, sub.ClinicID, id, sub.ValidFrom, till, "valid_till"); err != nil {
				return err
			}
		}
		if in.AutoRenew != nil {
			renew = *in.AutoRenew
		}
		return q.UpdateSubscriptionTerms(ctx, publicdb.UpdateSubscriptionTermsParams{ID: id, AutoRenew: renew, ValidTill: till, Now: now})
	})
	if err != nil {
		return SubscriptionResource{}, err
	}
	return s.subscription(ctx, id)
}

// Cancel ends a subscription at once: without another valid one the clinic gets 402.
func (s *Service) Cancel(ctx context.Context, id int64) (SubscriptionResource, error) {
	err := s.changeSubscription(ctx, id, func(q *publicdb.Queries, sub publicdb.GetSubscriptionRow, now time.Time) error {
		if !isLive(sub.Status) {
			return httpx.Conflict(httpx.CodeConflict, "a subscription that is "+string(sub.Status)+" cannot be cancelled")
		}
		return q.CancelSubscription(ctx, publicdb.CancelSubscriptionParams{ID: id, CancelledAt: null.Time(now), Now: now})
	})
	if err != nil {
		return SubscriptionResource{}, err
	}
	return s.subscription(ctx, id)
}

// ExpireDue is the nightly job (§B3.2): subscriptions past valid_till become expired and
// clinics move on to the subscription that covers today. Safe to run any time, on any number of servers.
func (s *Service) ExpireDue(ctx context.Context) (int, error) {
	now := s.now()
	// Timezones are at most 14 hours ahead of UTC, so nothing after UTC today can be over anywhere.
	rows, err := s.q.ListEndedSubscriptions(ctx, dateIn(now, "UTC"))
	if err != nil {
		return 0, err
	}
	clinics := map[int64]bool{}
	expired := 0
	for _, r := range rows {
		today := dateIn(now, r.Timezone)
		if !r.ValidTill.Before(today) {
			continue
		}
		n, err := s.q.ExpireSubscription(ctx, publicdb.ExpireSubscriptionParams{ID: r.ID, Today: today, Now: now})
		if err != nil {
			return expired, err
		}
		expired += int(n)
		clinics[r.ClinicID] = true
	}
	starting, err := s.q.ListClinicsWithUpcoming(ctx, dateIn(now, "UTC").AddDate(0, 0, 1))
	if err != nil {
		return expired, err
	}
	for _, id := range starting {
		clinics[id] = true
	}
	for id := range clinics {
		err := s.inTx(ctx, func(q *publicdb.Queries) error {
			if n, err := q.LockClinic(ctx, id); err != nil || n == 0 { // 0: deleted clinic
				return err
			}
			c, err := findClinic(ctx, q, id)
			if err != nil {
				return err
			}
			return syncCurrent(ctx, q, id, c.Timezone, now)
		})
		if err != nil {
			return expired, err
		}
	}
	return expired, nil
}

// RunExpiry calls ExpireDue now and then every interval until ctx ends.
func (s *Service) RunExpiry(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		n, err := s.ExpireDue(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			slog.ErrorContext(ctx, "expire subscriptions", "err", err)
		case n > 0:
			slog.InfoContext(ctx, "subscriptions expired", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// ---------- helpers ----------

func (s *Service) subscription(ctx context.Context, id int64) (SubscriptionResource, error) {
	sub, err := findSubscription(ctx, s.q, id)
	if err != nil {
		return SubscriptionResource{}, err
	}
	return newSubscription(sub, format.PlatformTZ), nil
}

// changeSubscription runs fn under the clinic lock, then refreshes the clinic's current one.
func (s *Service) changeSubscription(ctx context.Context, id int64,
	fn func(q *publicdb.Queries, sub publicdb.GetSubscriptionRow, now time.Time) error,
) error {
	sub, err := findSubscription(ctx, s.q, id)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(q *publicdb.Queries) error {
		if _, err := q.LockClinic(ctx, sub.ClinicID); err != nil {
			return err
		}
		if sub, err = findSubscription(ctx, q, id); err != nil {
			return err
		}
		c, err := findClinic(ctx, q, sub.ClinicID)
		if err != nil {
			return err
		}
		now := s.now()
		if err := fn(q, sub, now); err != nil {
			return err
		}
		return syncCurrent(ctx, q, sub.ClinicID, c.Timezone, now)
	})
}

func isLive(st publicdb.SubscriptionStatus) bool {
	return st == publicdb.SubscriptionStatusActive || st == publicdb.SubscriptionStatusTrial
}

// checkOverlap: one live subscription per clinic for any day. PostgreSQL also has an EXCLUDE
// constraint for it, SQLite does not.
func checkOverlap(ctx context.Context, q *publicdb.Queries, clinicID, selfID int64, from, till time.Time, field string) error {
	rows, err := q.ListClinicSubscriptions(ctx, clinicID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.ID == selfID || !isLive(r.Status) || r.ValidFrom.After(till) || r.ValidTill.Before(from) {
			continue
		}
		msg := fmt.Sprintf("overlaps the %s subscription from %s to %s", r.Status, format.Date(r.ValidFrom), format.Date(r.ValidTill))
		e := httpx.Conflict(httpx.CodeConflict, msg)
		e.Fields = httpx.Errors{field: {msg}}
		return e
	}
	return nil
}

// syncCurrent points clinics.current_subscription_id at the live subscription covering today,
// else the next live one, else the latest of all (so the clinic still shows what it had).
func syncCurrent(ctx context.Context, q *publicdb.Queries, clinicID int64, tz string, now time.Time) error {
	rows, err := q.ListClinicSubscriptions(ctx, clinicID) // latest start first
	if err != nil || len(rows) == 0 {
		return err
	}
	today := dateIn(now, tz)
	pick := rows[0]
	for _, r := range rows {
		if !isLive(r.Status) {
			continue
		}
		pick = r // ends up as the earliest live one
		if !r.ValidFrom.After(today) && !r.ValidTill.Before(today) {
			break
		}
	}
	c, err := q.GetClinicTenant(ctx, clinicID)
	if err != nil || c.CurrentSubscriptionID == null.ID(&pick.ID) {
		return err
	}
	return q.SetClinicCurrentSubscription(ctx, publicdb.SetClinicCurrentSubscriptionParams{
		ID: clinicID, SubscriptionID: null.ID(&pick.ID), Now: now,
	})
}

func findClinic(ctx context.Context, q *publicdb.Queries, id int64) (publicdb.GetClinicRow, error) {
	c, err := q.GetClinic(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return c, httpx.NotFound("clinic not found")
	}
	return c, err
}

func findSubscription(ctx context.Context, q *publicdb.Queries, id int64) (publicdb.GetSubscriptionRow, error) {
	sub, err := q.GetSubscription(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return sub, httpx.NotFound("subscription not found")
	}
	return sub, err
}
