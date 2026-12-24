package consultations

import (
	"context"
	"database/sql"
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

// Index GET /consultations?doctor_id=&patient_id=&date=&from=&to=&status=&follow_up_date=&search=
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	lq, errs := httpx.NewListQuery(r, ""), httpx.Errors{}
	from, to := care.Dates(lq)
	followUp := lq.Date("follow_up_date")
	p := clinicdb.ListConsultationsParams{
		DoctorID: lq.ID("doctor_id"), PatientID: lq.ID("patient_id"), FromDate: from, ToDate: to, FollowUpFrom: followUp, FollowUpTo: followUp,
		Status: care.OneOf(lq, errs, "status", "draft", "completed", "cancelled"), Search: lq.Search, Limit: lq.Limit(), Offset: lq.Offset(),
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.List(w, r, c.db, "consultations fetched", lq, func(ctx context.Context, s *care.Scope) ([]Resource, int64, error) {
		return List(ctx, s, p)
	})
}

// FollowUps GET /consultations/follow-ups?from=&to=&doctor_id= – the next 7 days unless asked otherwise.
func (c *Controller) FollowUps(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	from, to, doctorID := lq.Date("from"), lq.Date("to"), lq.ID("doctor_id")
	return care.List(w, r, c.db, "follow-ups fetched", lq, func(ctx context.Context, s *care.Scope) ([]Resource, int64, error) {
		if !from.Valid {
			from = null.Time(s.Today)
		}
		if !to.Valid {
			to = null.Time(from.Time.AddDate(0, 0, 7))
		}
		return List(ctx, s, clinicdb.ListConsultationsParams{
			DoctorID: doctorID, FollowUpFrom: from, FollowUpTo: to, ByFollowUp: true, Limit: lq.Limit(), Offset: lq.Offset(),
			Status: sql.NullString{String: string(clinicdb.ConsultationStatusCompleted), Valid: true},
		})
	})
}

func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	return withID(c, w, r, "consultation fetched", detail)
}

// ByToken GET /queue/tokens/{id}/consultation
func (c *Controller) ByToken(w http.ResponseWriter, r *http.Request) error {
	return withID(c, w, r, "consultation fetched", func(ctx context.Context, s *care.Scope, tokenID int64) (Detail, error) {
		v, err := findOne(ctx, s, clinicdb.ListConsultationsParams{QueueTokenID: null.ID(&tokenID)}, "no consultation for this token")
		if err != nil {
			return Detail{}, err
		}
		return detail(ctx, s, v.ID)
	})
}

// Start POST /consultations
func (c *Controller) Start(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		QueueTokenID *int64 `json:"queue_token_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.QueueTokenID == nil {
		return httpx.FieldError("queue_token_id", "queue_token_id is required")
	}
	return care.Created(w, r, c.db, "consultation started", func(ctx context.Context, s *care.Scope) (Detail, error) {
		return start(ctx, s, *in.QueueTokenID)
	})
}

// Update PUT /consultations/{id} – autosave; a field that is left out keeps its value.
func (c *Controller) Update(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return withID(c, w, r, "consultation saved", func(ctx context.Context, s *care.Scope, id int64) (Detail, error) {
		return save(ctx, s, id, &in)
	})
}

// Complete POST /consultations/{id}/complete – no body.
func (c *Controller) Complete(w http.ResponseWriter, r *http.Request) error {
	return withID(c, w, r, "consultation completed", func(ctx context.Context, s *care.Scope, id int64) (Detail, error) {
		return closeVisit(ctx, s, id, clinicdb.ConsultationStatusCompleted, sql.NullString{})
	})
}

// Cancel POST /consultations/{id}/cancel
func (c *Controller) Cancel(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Reason *string `json:"reason"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	errs := httpx.Errors{}
	errs.Required("reason", in.Reason)
	errs.MaxLen("reason", in.Reason, 255)
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return withID(c, w, r, "consultation cancelled", func(ctx context.Context, s *care.Scope, id int64) (Detail, error) {
		return closeVisit(ctx, s, id, clinicdb.ConsultationStatusCancelled, null.String(in.Reason))
	})
}

// Vitals GET /consultations/{id}/vitals – null until recorded.
func (c *Controller) Vitals(w http.ResponseWriter, r *http.Request) error {
	return withID(c, w, r, "vitals fetched", getVitals)
}

func getVitals(ctx context.Context, s *care.Scope, id int64) (*Vitals, error) {
	v, err := find(ctx, s, id)
	return newVitals(v, s.TZ), err
}

// SaveVitals PUT /consultations/{id}/vitals
func (c *Controller) SaveVitals(w http.ResponseWriter, r *http.Request) error {
	var in VitalsInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	return withID(c, w, r, "vitals saved", func(ctx context.Context, s *care.Scope, id int64) (*Vitals, error) {
		if _, err := lockDraft(ctx, s, id); err != nil {
			return nil, err
		}
		if err := saveVitals(ctx, s, id, &in); err != nil {
			return nil, err
		}
		if err := touch(ctx, s, id); err != nil {
			return nil, err
		}
		return getVitals(ctx, s, id)
	})
}

func touch(ctx context.Context, s *care.Scope, id int64) error {
	return s.Q.TouchConsultation(ctx, clinicdb.TouchConsultationParams{ID: id, Now: s.Now, Actor: s.Actor})
}

// withID reads {id}, runs fn in the clinic and answers 200.
func withID[T any](c *Controller, w http.ResponseWriter, r *http.Request, msg string, fn func(ctx context.Context, s *care.Scope, id int64) (T, error)) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, msg, func(ctx context.Context, s *care.Scope) (T, error) { return fn(ctx, s, id) })
}
