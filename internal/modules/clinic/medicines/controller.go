package medicines

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

type Controller struct {
	db *database.DB
}

// Index GET /medicines?search=&is_active=&form= – 10 per page unless asked otherwise (autocomplete).
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	if r.URL.Query().Get("per_page") == "" {
		lq.PerPage = 10
	}
	active, form := lq.Bool("is_active"), lq.Text("form")
	return care.List(w, r, c.db, "medicines fetched", lq, func(ctx context.Context, s *care.Scope) ([]Resource, int64, error) {
		rows, err := s.Q.ListMedicines(ctx, clinicdb.ListMedicinesParams{
			IsActive: active, Form: form, Search: lq.Search, Limit: lq.Limit(), Offset: lq.Offset(),
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]Resource, len(rows))
		for i, m := range rows {
			out[i] = newResource(m, s.TZ)
		}
		total, err := s.Q.CountMedicines(ctx, clinicdb.CountMedicinesParams{IsActive: active, Form: form, Search: lq.Search})
		return out, total, err
	})
}

func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "medicine fetched", func(ctx context.Context, s *care.Scope) (Resource, error) {
		m, err := find(ctx, s, id)
		return newResource(m, s.TZ), err
	})
}

func (c *Controller) Store(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return care.Created(w, r, c.db, "medicine created", func(ctx context.Context, s *care.Scope) (Resource, error) {
		if err := checkName(ctx, s, *in.Name, 0); err != nil {
			return Resource{}, err
		}
		m, err := s.Q.CreateMedicine(ctx, clinicdb.CreateMedicineParams{
			Name: null.String(in.Name).String, GenericName: null.String(in.GenericName), Form: null.String(in.Form),
			Strength: null.String(in.Strength), DefaultDosage: null.String(in.DefaultDosage),
			DefaultFrequency: null.String(in.DefaultFrequency), DefaultDurationDays: null.Int16(in.DefaultDurationDays),
			IsActive: in.IsActive == nil || *in.IsActive, Now: s.Now,
		})
		return newResource(m, s.TZ), err
	})
}

// Update never changes past prescriptions: they keep the name they were written with.
func (c *Controller) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in Input
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return care.OK(w, r, c.db, "medicine updated", func(ctx context.Context, s *care.Scope) (Resource, error) {
		m, err := find(ctx, s, id)
		if err != nil {
			return Resource{}, err
		}
		if err := checkName(ctx, s, *in.Name, id); err != nil {
			return Resource{}, err
		}
		if in.IsActive != nil {
			m.IsActive = *in.IsActive
		}
		m, err = s.Q.UpdateMedicine(ctx, clinicdb.UpdateMedicineParams{
			ID: id, Name: null.String(in.Name).String, GenericName: null.String(in.GenericName), Form: null.String(in.Form),
			Strength: null.String(in.Strength), DefaultDosage: null.String(in.DefaultDosage),
			DefaultFrequency: null.String(in.DefaultFrequency), DefaultDurationDays: null.Int16(in.DefaultDurationDays),
			IsActive: m.IsActive, Now: s.Now,
		})
		return newResource(m, s.TZ), err
	})
}

// Destroy only makes the medicine inactive.
func (c *Controller) Destroy(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "medicine deactivated", func(ctx context.Context, s *care.Scope) (Resource, error) {
		m, err := find(ctx, s, id)
		if err != nil {
			return Resource{}, err
		}
		m, err = s.Q.UpdateMedicine(ctx, clinicdb.UpdateMedicineParams{
			ID: id, Name: m.Name, GenericName: m.GenericName, Form: m.Form, Strength: m.Strength, DefaultDosage: m.DefaultDosage,
			DefaultFrequency: m.DefaultFrequency, DefaultDurationDays: m.DefaultDurationDays, IsActive: false, Now: s.Now,
		})
		return newResource(m, s.TZ), err
	})
}

func find(ctx context.Context, s *care.Scope, id int64) (clinicdb.Medicine, error) {
	m, err := s.Q.GetMedicine(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return m, httpx.NotFound("medicine not found")
	}
	return m, err
}

func checkName(ctx context.Context, s *care.Scope, name string, exceptID int64) error {
	n, err := s.Q.CountMedicinesNamed(ctx, clinicdb.CountMedicinesNamedParams{Name: null.String(&name).String, ExceptID: exceptID})
	if err != nil || n == 0 {
		return err
	}
	e := httpx.Conflict(httpx.CodeConflict, "a medicine with this name already exists")
	e.Fields = httpx.Errors{"name": {"a medicine with this name already exists"}}
	return e
}
