package consultations

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/money"
	"hms_backend/internal/core/null"
)

// text tells a field that was left out (keep it) from one sent as null (clear it).
type text struct {
	sent  bool
	value *string
}

func (t *text) UnmarshalJSON(b []byte) error {
	t.sent = true
	return json.Unmarshal(b, &t.value)
}

func (t text) or(old sql.NullString) sql.NullString {
	if !t.sent {
		return old
	}
	return null.String(t.value)
}

// Input is PUT /consultations/{id} (§C6.2). prescription_items replaces the list when it is sent.
type Input struct {
	ChiefComplaint text          `json:"chief_complaint"`
	History        text          `json:"history"`
	Examination    text          `json:"examination"`
	Diagnosis      text          `json:"diagnosis"`
	Advice         text          `json:"advice"`
	FollowUpDate   text          `json:"follow_up_date"`
	Fee            *json.Number  `json:"fee"`
	Vitals         *VitalsInput  `json:"vitals"`
	Items          *[]*ItemInput `json:"prescription_items"`

	fee      money.Amount
	followUp sql.NullTime
}

func (in *Input) Validate() httpx.Errors {
	errs := httpx.Errors{}
	if in.Fee != nil {
		var err error
		if in.fee, err = money.Parse(in.Fee.String()); err != nil || in.fee < 0 || in.fee > money.Max {
			errs.Add("fee", "fee must be an amount of 0 or more with at most 2 decimals")
		}
	}
	if v := null.String(in.FollowUpDate.value); v.Valid {
		d, err := format.ParseDate(v.String)
		if err != nil {
			errs.Add("follow_up_date", "follow_up_date must be in DD-MM-YYYY format")
		}
		in.followUp = null.Time(d)
	}
	if in.Vitals != nil {
		in.Vitals.validate(errs, "vitals.")
	}
	if in.Items != nil {
		validateItems(errs, "prescription_items", *in.Items)
	}
	return errs
}

func (in *Input) followUpDate(old sql.NullTime, visit time.Time) (sql.NullTime, error) {
	if !in.FollowUpDate.sent {
		return old, nil
	}
	if in.followUp.Valid && !in.followUp.Time.After(visit) {
		return old, httpx.FieldError("follow_up_date", "follow_up_date must be after the visit date")
	}
	return in.followUp, nil
}

// VitalsInput is PUT /consultations/{id}/vitals (§C6.4).
type VitalsInput struct {
	HeightCm        *float64 `json:"height_cm"`
	WeightKg        *float64 `json:"weight_kg"`
	TemperatureC    *float64 `json:"temperature_c"`
	PulseBpm        *int16   `json:"pulse_bpm"`
	BpSystolic      *int16   `json:"bp_systolic"`
	BpDiastolic     *int16   `json:"bp_diastolic"`
	Spo2Percent     *int16   `json:"spo2_percent"`
	RespiratoryRate *int16   `json:"respiratory_rate"`
}

func (v *VitalsInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	v.validate(errs, "")
	return errs
}

func (v *VitalsInput) validate(errs httpx.Errors, prefix string) {
	decimal := func(field string, n *float64, lo, hi float64) {
		if n != nil && (*n < lo || *n > hi) {
			errs.Add(prefix+field, fmt.Sprintf("%s must be between %g and %g", field, lo, hi))
		}
	}
	whole := func(field string, n *int16, lo, hi int16) {
		if n != nil && (*n < lo || *n > hi) {
			errs.Add(prefix+field, fmt.Sprintf("%s must be between %d and %d", field, lo, hi))
		}
	}
	decimal("height_cm", v.HeightCm, 30, 250)
	decimal("weight_kg", v.WeightKg, 0.5, 350)
	decimal("temperature_c", v.TemperatureC, 30, 45)
	whole("pulse_bpm", v.PulseBpm, 20, 250)
	whole("bp_systolic", v.BpSystolic, 50, 280)
	whole("bp_diastolic", v.BpDiastolic, 20, 200)
	whole("spo2_percent", v.Spo2Percent, 0, 100)
	whole("respiratory_rate", v.RespiratoryRate, 4, 80)
	if v.BpSystolic != nil && v.BpDiastolic != nil && *v.BpDiastolic >= *v.BpSystolic {
		errs.Add(prefix+"bp_diastolic", "bp_diastolic must be lower than bp_systolic")
	}
}

// tenth is one decimal, as the columns store it.
func tenth(n *float64) sql.NullString {
	if n == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: strconv.FormatFloat(math.Round(*n*10)/10, 'f', 1, 64), Valid: true}
}

// ItemInput is one prescription line (§C6.5).
type ItemInput struct {
	MedicineID   *int64  `json:"medicine_id"`
	MedicineName *string `json:"medicine_name"`
	Dosage       *string `json:"dosage"`
	Frequency    *string `json:"frequency"`
	DurationDays *int16  `json:"duration_days"`
	Timing       *string `json:"timing"`
	Instructions *string `json:"instructions"`
	SortOrder    *int16  `json:"sort_order"`
}

func (in *ItemInput) Validate() httpx.Errors {
	errs := httpx.Errors{}
	in.validate(errs, "")
	return errs
}

func (in *ItemInput) validate(errs httpx.Errors, prefix string) {
	if in.MedicineID == nil && !null.String(in.MedicineName).Valid {
		errs.Add(prefix+"medicine_name", "medicine_name is required")
	}
	errs.MaxLen(prefix+"medicine_name", in.MedicineName, 200)
	errs.MaxLen(prefix+"dosage", in.Dosage, 50)
	errs.MaxLen(prefix+"frequency", in.Frequency, 50)
	errs.MaxLen(prefix+"timing", in.Timing, 50)
	errs.MaxLen(prefix+"instructions", in.Instructions, 255)
	if d := in.DurationDays; d != nil && (*d < 1 || *d > 365) {
		errs.Add(prefix+"duration_days", "duration_days must be between 1 and 365")
	}
	if n := in.SortOrder; n != nil && *n < 0 {
		errs.Add(prefix+"sort_order", "sort_order must be 0 or more")
	}
}

const maxItems = 100

func validateItems(errs httpx.Errors, key string, items []*ItemInput) {
	if len(items) > maxItems {
		errs.Add(key, fmt.Sprintf("a prescription may not have more than %d lines", maxItems))
		return
	}
	for i, it := range items {
		if it == nil {
			errs.Add(fmt.Sprintf("%s.%d", key, i), "must be an object")
			continue
		}
		it.validate(errs, fmt.Sprintf("%s.%d.", key, i))
	}
}

// withStrength: "Paracetamol" + "650 mg" → "Paracetamol 650 mg", unless the name already says it.
func withStrength(name string, strength sql.NullString) string {
	if !strength.Valid || strings.Contains(strings.ToLower(name), strings.ToLower(strength.String)) {
		return name
	}
	full := name + " " + strength.String
	if len([]rune(full)) > 200 {
		return name
	}
	return full
}
