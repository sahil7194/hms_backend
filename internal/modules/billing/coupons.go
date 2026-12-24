package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/money"
	"hms_backend/internal/core/null"
	"hms_backend/internal/store/publicdb"
)

// Coupon statuses, worked out by the ListCoupons query.
const (
	couponActive    = "active"
	couponScheduled = "scheduled"
	couponUsedUp    = "used_up"
	couponExpired   = "expired"
	couponInactive  = "inactive"
)

type CouponFilter struct {
	Status, Search sql.NullString
	Limit, Offset  int32
}

func (s *Service) Coupons(ctx context.Context, f CouponFilter) ([]CouponResource, int64, error) {
	rows, err := s.q.ListCoupons(ctx, publicdb.ListCouponsParams{
		Today: s.couponDay(), Status: f.Status, Search: f.Search, Limit: f.Limit, Offset: f.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	counts, err := s.CouponCounts(ctx, f.Search)
	if err != nil {
		return nil, 0, err
	}
	total := counts["all"]
	if f.Status.Valid {
		total = counts[f.Status.String]
	}
	out := make([]CouponResource, len(rows))
	for i, r := range rows {
		plans, err := s.q.ListCouponPlans(ctx, r.ID)
		if err != nil {
			return nil, 0, err
		}
		out[i] = newCoupon(r, plans)
	}
	return out, total, nil
}

// CouponCounts is how many coupons have each status, for the filter buttons.
func (s *Service) CouponCounts(ctx context.Context, search sql.NullString) (map[string]int64, error) {
	rows, err := s.q.CountCouponsByStatus(ctx, publicdb.CountCouponsByStatusParams{Today: s.couponDay(), Search: search})
	if err != nil {
		return nil, err
	}
	out := map[string]int64{"all": 0, couponActive: 0, couponScheduled: 0, couponUsedUp: 0, couponExpired: 0, couponInactive: 0}
	for _, r := range rows {
		out[r.Status] = r.Total
		out["all"] += r.Total
	}
	return out, nil
}

func (s *Service) Coupon(ctx context.Context, id int64) (CouponResource, error) {
	c, err := findCoupon(ctx, s.q, publicdb.ListCouponsParams{ID: null.ID(&id), Today: s.couponDay()})
	if errors.Is(err, sql.ErrNoRows) {
		return CouponResource{}, httpx.NotFound("coupon not found")
	}
	if err != nil {
		return CouponResource{}, err
	}
	plans, err := s.q.ListCouponPlans(ctx, id)
	return newCoupon(c, plans), err
}

func (s *Service) CreateCoupon(ctx context.Context, in CouponInput) (CouponResource, error) {
	errs := httpx.Errors{}
	if errs.Required("code", in.Code) && !couponCodePattern.MatchString(*in.Code) {
		errs.Add("code", "code must be 3–30 letters and digits")
	}
	if errs.Any() {
		return CouponResource{}, httpx.Validation(errs)
	}
	var id int64
	err := s.inTx(ctx, func(q *publicdb.Queries) error {
		var err error
		id, err = q.CreateCoupon(ctx, publicdb.CreateCouponParams{
			Code: *in.Code, Description: null.String(in.Description), DiscountType: publicdb.CouponDiscountType(*in.DiscountType),
			DiscountValue: in.value.String(), MaxDiscount: in.maxDiscount, ValidFrom: in.from, ValidTill: in.till,
			MaxUses: null.Int32(in.MaxUses), MaxUsesPerClinic: null.Int32(in.MaxUsesPerClinic),
			IsActive: in.IsActive == nil || *in.IsActive, Now: s.now(),
		})
		if err != nil {
			return err
		}
		return setCouponPlans(ctx, q, id, in.PlanIDs)
	})
	if err != nil {
		return CouponResource{}, err
	}
	return s.Coupon(ctx, id)
}

// UpdateCoupon changes what later subscriptions get; invoices keep the discount they were raised with.
func (s *Service) UpdateCoupon(ctx context.Context, id int64, in CouponInput) (CouponResource, error) {
	err := s.changeCoupon(ctx, id, func(q *publicdb.Queries, c publicdb.ListCouponsRow) error {
		if in.Code != nil && *in.Code != c.Code {
			return httpx.FieldError("code", "code cannot change after create")
		}
		active := c.IsActive
		if in.IsActive != nil {
			active = *in.IsActive
		}
		err := q.UpdateCoupon(ctx, publicdb.UpdateCouponParams{
			ID: id, Description: null.String(in.Description), DiscountType: publicdb.CouponDiscountType(*in.DiscountType),
			DiscountValue: in.value.String(), MaxDiscount: in.maxDiscount, ValidFrom: in.from, ValidTill: in.till,
			MaxUses: null.Int32(in.MaxUses), MaxUsesPerClinic: null.Int32(in.MaxUsesPerClinic), IsActive: active, Now: s.now(),
		})
		if err != nil {
			return err
		}
		if err := q.ClearCouponPlans(ctx, id); err != nil {
			return err
		}
		return setCouponPlans(ctx, q, id, in.PlanIDs)
	})
	if err != nil {
		return CouponResource{}, err
	}
	return s.Coupon(ctx, id)
}

// DeleteCoupon removes a coupon nobody ever used.
func (s *Service) DeleteCoupon(ctx context.Context, id int64) error {
	return s.changeCoupon(ctx, id, func(q *publicdb.Queries, _ publicdb.ListCouponsRow) error {
		n, err := q.CountCouponRedemptions(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return httpx.Conflict(httpx.CodeConflict, "this coupon has been used; make it inactive instead")
		}
		return q.DeleteCoupon(ctx, id)
	})
}

// PreviewCoupon is what an invoice for the plan would come to with the code. Nothing is saved,
// and Start checks again. Without a clinic (onboarding) the per-clinic limit cannot be hit.
func (s *Service) PreviewCoupon(ctx context.Context, in CouponPreviewInput) (CouponPreview, error) {
	plan, err := s.q.GetPlan(ctx, *in.PlanID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !plan.IsActive) {
		return CouponPreview{}, httpx.FieldError("subscription_plan_id", "selected plan does not exist or is no longer sold")
	}
	if err != nil {
		return CouponPreview{}, err
	}
	d, err := checkCoupon(ctx, s.q, *in.Code, in.ClinicID, plan, s.now())
	if err != nil {
		return CouponPreview{}, err
	}
	price := money.FromDB(plan.Price)
	total := price - d.amount
	subtotal, tax := money.SplitGST(total, gstPercent)
	return CouponPreview{
		Code: d.code, Detail: d.detail, PlanPrice: price, DiscountAmount: d.amount, Subtotal: subtotal, TaxAmount: tax, TotalAmount: total,
	}, nil
}

// ---------- helpers ----------

// discount is a coupon that passed every check, worked out for one plan. The zero value is no coupon.
type discount struct {
	couponID     int64
	code, detail string
	amount       money.Amount
}

// takeCoupon locks the coupon until commit, so the last use cannot be taken twice, then checks it.
// A blank code is no discount.
func takeCoupon(ctx context.Context, q *publicdb.Queries, code string, clinicID int64, plan publicdb.SubscriptionPlan, now time.Time) (discount, error) {
	code = couponCode(code)
	if code == "" {
		return discount{}, nil
	}
	if _, err := q.LockCoupon(ctx, code); err != nil {
		return discount{}, err
	}
	return checkCoupon(ctx, q, code, &clinicID, plan, now)
}

// checkCoupon says why a code cannot be used (422 on coupon_code), or what it takes off the plan price.
func checkCoupon(ctx context.Context, q *publicdb.Queries, code string, clinicID *int64, plan publicdb.SubscriptionPlan, now time.Time) (discount, error) {
	no := func(msg string) (discount, error) { return discount{}, httpx.FieldError("coupon_code", msg) }
	c, err := findCoupon(ctx, q, publicdb.ListCouponsParams{Code: null.String(&code), Today: null.Time(dateIn(now, format.PlatformTZ))})
	if errors.Is(err, sql.ErrNoRows) {
		return no("No coupon has this code. Check the spelling.")
	}
	if err != nil {
		return discount{}, err
	}
	switch c.Status {
	case couponInactive:
		return no(c.Code + " is inactive.")
	case couponExpired:
		return no(c.Code + " expired on " + format.Date(c.ValidTill.Time) + ".")
	case couponUsedUp:
		return no(fmt.Sprintf("%s has been used %d of %d times.", c.Code, c.Used, c.MaxUses.Int32))
	case couponScheduled:
		return no(c.Code + " starts on " + format.Date(c.ValidFrom) + ".")
	}
	plans, err := q.ListCouponPlans(ctx, c.ID)
	if err != nil {
		return discount{}, err
	}
	if len(plans) > 0 {
		names, ok := make([]string, len(plans)), false
		for i, p := range plans {
			names[i] = p.Name
			ok = ok || p.ID == plan.ID
		}
		if !ok {
			return no(c.Code + " works only with: " + strings.Join(names, ", ") + ".")
		}
	}
	price := money.FromDB(plan.Price)
	if price == 0 {
		return no("The " + plan.Name + " plan is free, so it needs no coupon.")
	}
	if clinicID != nil && c.MaxUsesPerClinic.Valid {
		n, err := q.CountClinicCouponUses(ctx, publicdb.CountClinicCouponUsesParams{CouponID: c.ID, ClinicID: *clinicID})
		if err != nil {
			return discount{}, err
		}
		if n >= int64(c.MaxUsesPerClinic.Int32) {
			return no("This clinic has already used " + c.Code + " as often as it may.")
		}
	}
	return discount{couponID: c.ID, code: c.Code, detail: couponDetail(c), amount: couponAmount(c, price)}, nil
}

// couponAmount is what the coupon takes off price: never more than price.
func couponAmount(c publicdb.ListCouponsRow, price money.Amount) money.Amount {
	off := money.FromDB(c.DiscountValue)
	if c.DiscountType == publicdb.CouponDiscountTypePercent {
		off = (price*off + 5000) / 10000 // off is hundredths of a percent; half a paisa rounds up
		if c.MaxDiscount.Valid {
			off = min(off, money.FromDB(c.MaxDiscount.String))
		}
	}
	return min(off, price)
}

// couponDetail is the discount in words: "20% off, up to ₹3,000".
func couponDetail(c publicdb.ListCouponsRow) string {
	short := func(v string) string { return strings.TrimSuffix(money.FromDB(v).String(), ".00") }
	if c.DiscountType != publicdb.CouponDiscountTypePercent {
		return "₹" + groupDigits(short(c.DiscountValue)) + " off"
	}
	out := short(c.DiscountValue) + "% off"
	if c.MaxDiscount.Valid {
		out += ", up to ₹" + groupDigits(short(c.MaxDiscount.String))
	}
	return out
}

// groupDigits adds Indian separators: 150000.50 → 1,50,000.50.
func groupDigits(s string) string {
	whole, rest := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		whole, rest = s[:i], s[i:]
	}
	for size := 3; len(whole) > size; size = 2 {
		rest = "," + whole[len(whole)-size:] + rest
		whole = whole[:len(whole)-size]
	}
	return whole + rest
}

// couponDay is the date coupons start and end by.
func (s *Service) couponDay() sql.NullTime { return null.Time(dateIn(s.now(), format.PlatformTZ)) }

func findCoupon(ctx context.Context, q *publicdb.Queries, p publicdb.ListCouponsParams) (publicdb.ListCouponsRow, error) {
	p.Limit = 1
	rows, err := q.ListCoupons(ctx, p)
	if err != nil {
		return publicdb.ListCouponsRow{}, err
	}
	if len(rows) == 0 {
		return publicdb.ListCouponsRow{}, sql.ErrNoRows
	}
	return rows[0], nil
}

// changeCoupon runs fn on the coupon while holding its row lock.
func (s *Service) changeCoupon(ctx context.Context, id int64, fn func(q *publicdb.Queries, c publicdb.ListCouponsRow) error) error {
	return s.inTx(ctx, func(q *publicdb.Queries) error {
		c, err := findCoupon(ctx, q, publicdb.ListCouponsParams{ID: null.ID(&id), Today: s.couponDay()})
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound("coupon not found")
		}
		if err != nil {
			return err
		}
		if _, err := q.LockCoupon(ctx, c.Code); err != nil {
			return err
		}
		return fn(q, c)
	})
}

func setCouponPlans(ctx context.Context, q *publicdb.Queries, id int64, planIDs []int64) error {
	seen := map[int64]bool{}
	for _, p := range planIDs {
		if seen[p] {
			continue
		}
		seen[p] = true
		if _, err := q.GetPlan(ctx, p); errors.Is(err, sql.ErrNoRows) {
			return httpx.FieldError("plan_ids", "a selected plan does not exist")
		} else if err != nil {
			return err
		}
		if err := q.AddCouponPlan(ctx, publicdb.AddCouponPlanParams{CouponID: id, PlanID: p}); err != nil {
			return err
		}
	}
	return nil
}
