package consultations

import (
	"context"
	"net/http"
	"slices"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

// Items GET /consultations/{id}/prescription-items
func (c *Controller) Items(w http.ResponseWriter, r *http.Request) error {
	return withID(c, w, r, "items fetched", func(ctx context.Context, s *care.Scope, id int64) ([]Item, error) {
		if _, err := find(ctx, s, id); err != nil {
			return nil, err
		}
		return items(ctx, s, id)
	})
}

// ReplaceItems PUT /consultations/{id}/prescription-items
func (c *Controller) ReplaceItems(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Items *[]*ItemInput `json:"items"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.Items == nil {
		return httpx.FieldError("items", "items is required")
	}
	errs := httpx.Errors{}
	if validateItems(errs, "items", *in.Items); errs.Any() {
		return httpx.Validation(errs)
	}
	return withID(c, w, r, "items saved", func(ctx context.Context, s *care.Scope, id int64) ([]Item, error) {
		if _, err := lockDraft(ctx, s, id); err != nil {
			return nil, err
		}
		if err := replaceItems(ctx, s, id, *in.Items, "items"); err != nil {
			return nil, err
		}
		if err := touch(ctx, s, id); err != nil {
			return nil, err
		}
		return items(ctx, s, id)
	})
}

// AddItem POST /consultations/{id}/prescription-items – at the end unless sort_order is sent.
func (c *Controller) AddItem(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in ItemInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return care.Created(w, r, c.db, "item added", func(ctx context.Context, s *care.Scope) (Item, error) {
		if _, err := lockDraft(ctx, s, id); err != nil {
			return Item{}, err
		}
		rows, err := s.Q.ListPrescriptionItems(ctx, id)
		if err != nil {
			return Item{}, err
		}
		if len(rows) >= maxItems {
			return Item{}, httpx.Conflict(httpx.CodeConflict, "the prescription is full")
		}
		order := int16(1)
		if len(rows) > 0 {
			order = rows[len(rows)-1].SortOrder + 1
		}
		if in.SortOrder != nil {
			order = *in.SortOrder
		}
		errs := httpx.Errors{}
		p, err := itemParams(ctx, s, id, &in, order, errs, "")
		if err != nil {
			return Item{}, err
		}
		if errs.Any() {
			return Item{}, httpx.Validation(errs)
		}
		row, err := s.Q.CreatePrescriptionItem(ctx, p)
		if err != nil {
			return Item{}, err
		}
		return newItem(row, s.TZ), touch(ctx, s, id)
	})
}

// UpdateItem PUT /consultations/{id}/prescription-items/{item_id}
func (c *Controller) UpdateItem(w http.ResponseWriter, r *http.Request) error {
	itemID, err := httpx.PathID(r, "item_id")
	if err != nil {
		return err
	}
	var in ItemInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return withID(c, w, r, "item updated", func(ctx context.Context, s *care.Scope, id int64) (Item, error) {
		if _, err := lockDraft(ctx, s, id); err != nil {
			return Item{}, err
		}
		rows, err := s.Q.ListPrescriptionItems(ctx, id)
		if err != nil {
			return Item{}, err
		}
		i := slices.IndexFunc(rows, func(it clinicdb.PrescriptionItem) bool { return it.ID == itemID })
		if i < 0 {
			return Item{}, httpx.NotFound("prescription item not found")
		}
		order := rows[i].SortOrder
		if in.SortOrder != nil {
			order = *in.SortOrder
		}
		errs := httpx.Errors{}
		p, err := itemParams(ctx, s, id, &in, order, errs, "")
		if err != nil {
			return Item{}, err
		}
		if errs.Any() {
			return Item{}, httpx.Validation(errs)
		}
		row, err := s.Q.UpdatePrescriptionItem(ctx, clinicdb.UpdatePrescriptionItemParams{
			ID: itemID, MedicineID: p.MedicineID, MedicineName: p.MedicineName, Dosage: p.Dosage, Frequency: p.Frequency,
			DurationDays: p.DurationDays, Timing: p.Timing, Instructions: p.Instructions, SortOrder: p.SortOrder,
		})
		if err != nil {
			return Item{}, err
		}
		return newItem(row, s.TZ), touch(ctx, s, id)
	})
}

// DeleteItem DELETE /consultations/{id}/prescription-items/{item_id}
func (c *Controller) DeleteItem(w http.ResponseWriter, r *http.Request) error {
	itemID, err := httpx.PathID(r, "item_id")
	if err != nil {
		return err
	}
	return withID(c, w, r, "item deleted", func(ctx context.Context, s *care.Scope, id int64) (any, error) {
		if _, err := lockDraft(ctx, s, id); err != nil {
			return nil, err
		}
		n, err := s.Q.DeletePrescriptionItem(ctx, clinicdb.DeletePrescriptionItemParams{ID: itemID, ConsultationID: id})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, httpx.NotFound("prescription item not found")
		}
		return nil, touch(ctx, s, id)
	})
}

// OrderItems PATCH /consultations/{id}/prescription-items/order
func (c *Controller) OrderItems(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		ItemIDs []int64 `json:"item_ids"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return withID(c, w, r, "items reordered", func(ctx context.Context, s *care.Scope, id int64) ([]Item, error) {
		if _, err := lockDraft(ctx, s, id); err != nil {
			return nil, err
		}
		rows, err := s.Q.ListPrescriptionItems(ctx, id)
		if err != nil {
			return nil, err
		}
		ok := len(rows) == len(in.ItemIDs)
		for _, it := range rows {
			ok = ok && slices.Contains(in.ItemIDs, it.ID)
		}
		if !ok {
			return nil, httpx.FieldError("item_ids", "item_ids must list every item of this consultation once")
		}
		for i, itemID := range in.ItemIDs {
			if err := s.Q.SetPrescriptionItemOrder(ctx, clinicdb.SetPrescriptionItemOrderParams{ID: itemID, SortOrder: int16(i + 1)}); err != nil {
				return nil, err
			}
		}
		if err := touch(ctx, s, id); err != nil {
			return nil, err
		}
		return items(ctx, s, id)
	})
}

// CopyPrescription POST /consultations/{id}/copy-prescription – replaces the list with a past visit's.
func (c *Controller) CopyPrescription(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		FromConsultationID *int64 `json:"from_consultation_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.FromConsultationID == nil {
		return httpx.FieldError("from_consultation_id", "from_consultation_id is required")
	}
	return withID(c, w, r, "prescription copied", func(ctx context.Context, s *care.Scope, id int64) (Detail, error) {
		v, err := lockDraft(ctx, s, id)
		if err != nil {
			return Detail{}, err
		}
		from, err := s.Q.ListConsultations(ctx, clinicdb.ListConsultationsParams{ID: null.ID(in.FromConsultationID), Limit: 1})
		if err != nil {
			return Detail{}, err
		}
		if len(from) == 0 || from[0].ID == id {
			return Detail{}, httpx.FieldError("from_consultation_id", "consultation not found")
		}
		if from[0].PatientID != v.PatientID {
			return Detail{}, httpx.FieldError("from_consultation_id", "must be a visit of the same patient")
		}
		rows, err := s.Q.ListPrescriptionItems(ctx, from[0].ID)
		if err != nil {
			return Detail{}, err
		}
		if len(rows) == 0 {
			return Detail{}, httpx.FieldError("from_consultation_id", "that visit has no prescription")
		}
		if err := s.Q.ClearPrescriptionItems(ctx, id); err != nil {
			return Detail{}, err
		}
		for i, it := range rows {
			_, err := s.Q.CreatePrescriptionItem(ctx, clinicdb.CreatePrescriptionItemParams{
				ConsultationID: id, MedicineID: it.MedicineID, MedicineName: it.MedicineName, Dosage: it.Dosage, Frequency: it.Frequency,
				DurationDays: it.DurationDays, Timing: it.Timing, Instructions: it.Instructions, SortOrder: int16(i + 1), Now: s.Now,
			})
			if err != nil {
				return Detail{}, err
			}
		}
		if err := touch(ctx, s, id); err != nil {
			return Detail{}, err
		}
		return detail(ctx, s, id)
	})
}
