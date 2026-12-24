package queue

import (
	"context"
	"database/sql"
	"net/http"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/modules/clinic/doctors"
	"hms_backend/internal/store/clinicdb"
)

var statuses = []string{"waiting", "called", "in_consultation", "completed", "skipped", "cancelled"}

type Controller struct {
	db *database.DB
}

// Live GET /queue?doctor_id=&date=&status= – in calling order, not paginated. The summary ignores status.
func (c *Controller) Live(w http.ResponseWriter, r *http.Request) error {
	lq, errs := httpx.NewListQuery(r, ""), httpx.Errors{}
	doctorID, date, status := lq.ID("doctor_id"), lq.Date("date"), care.OneOf(lq, errs, "status", statuses...)
	if err := lq.Err(); err != nil {
		return err
	}
	if !doctorID.Valid {
		errs.Add("doctor_id", "doctor_id is required")
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.OK(w, r, c.db, "queue fetched", func(ctx context.Context, s *care.Scope) (Live, error) {
		d, err := doctors.Find(ctx, s, doctorID.Int64)
		if err != nil {
			return Live{}, err
		}
		if !date.Valid {
			date = null.Time(s.Today)
		}
		rows, err := s.Q.ListTokens(ctx, clinicdb.ListTokensParams{DoctorID: doctorID, FromDate: date, ToDate: date, Limit: care.All})
		if err != nil {
			return Live{}, err
		}
		out := Live{Doctor: format.IDName{ID: d.ID, Name: d.Name}, QueueDate: format.Date(date.Time), Summary: map[string]int{}, Tokens: []Resource{}}
		for _, st := range statuses {
			out.Summary[st] = 0
		}
		for _, t := range newList(rows, s) {
			out.Summary[t.Status]++
			if !status.Valid || t.Status == status.String {
				out.Tokens = append(out.Tokens, t)
			}
		}
		if cur := current(rows); cur != nil {
			res := newResource(*cur, s)
			out.Current = &res
		}
		return out, nil
	})
}

// current is who the doctor is seeing, else the patient called last.
func current(rows []clinicdb.ListTokensRow) *clinicdb.ListTokensRow {
	var called *clinicdb.ListTokensRow
	for i, t := range rows {
		switch t.Status {
		case clinicdb.QueueStatusInConsultation:
			return &rows[i]
		case clinicdb.QueueStatusCalled:
			if called == nil || t.CalledAt.Time.After(called.CalledAt.Time) {
				called = &rows[i]
			}
		}
	}
	return called
}

// Display GET /queue/display?date= – every active doctor, for the waiting-room screen.
func (c *Controller) Display(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	date := lq.Date("date")
	if err := lq.Err(); err != nil {
		return err
	}
	return care.OK(w, r, c.db, "display fetched", func(ctx context.Context, s *care.Scope) (Display, error) {
		if !date.Valid {
			date = null.Time(s.Today)
		}
		docs, err := s.Q.ListDoctors(ctx, clinicdb.ListDoctorsParams{IsActive: sql.NullBool{Bool: true, Valid: true}, Limit: care.All})
		if err != nil {
			return Display{}, err
		}
		tokens, err := s.Q.ListTokens(ctx, clinicdb.ListTokensParams{FromDate: date, ToDate: date, Limit: care.All})
		if err != nil {
			return Display{}, err
		}
		leaves, err := s.Q.ListDoctorLeaves(ctx, clinicdb.ListDoctorLeavesParams{FromDate: date, ToDate: date})
		if err != nil {
			return Display{}, err
		}
		byDoctor, onLeave := map[int64][]clinicdb.ListTokensRow{}, map[int64]bool{}
		for _, t := range tokens {
			byDoctor[t.DoctorID] = append(byDoctor[t.DoctorID], t)
		}
		for _, l := range leaves {
			onLeave[l.DoctorID] = onLeave[l.DoctorID] || !l.StartTime.Valid
		}
		out := Display{QueueDate: format.Date(date.Time), GeneratedAt: format.Timestamp(s.Now, s.TZ), Panels: make([]Panel, len(docs))}
		for i, d := range docs {
			p := Panel{
				Doctor: PanelDoctor{ID: d.ID, Name: d.Name, Specialization: format.NullString(d.Specialization)},
				Next:   []PanelNext{}, OnLeave: onLeave[d.ID],
			}
			if cur := current(byDoctor[d.ID]); cur != nil {
				p.Current = &PanelCurrent{TokenNumber: cur.TokenNumber, PatientName: shortName(care.FullName(cur.FirstName, cur.LastName)), Status: string(cur.Status)}
			}
			for _, t := range byDoctor[d.ID] {
				if t.Status != clinicdb.QueueStatusWaiting {
					continue
				}
				p.Waiting++
				if len(p.Next) < 3 {
					p.Next = append(p.Next, PanelNext{TokenNumber: t.TokenNumber, Priority: t.Priority})
				}
			}
			out.Panels[i] = p
		}
		return out, nil
	})
}

// Counters GET /queue/counters?date=
func (c *Controller) Counters(w http.ResponseWriter, r *http.Request) error {
	lq := httpx.NewListQuery(r, "")
	date := lq.Date("date")
	if err := lq.Err(); err != nil {
		return err
	}
	return care.OK(w, r, c.db, "counters fetched", func(ctx context.Context, s *care.Scope) ([]Counter, error) {
		if !date.Valid {
			date = null.Time(s.Today)
		}
		set, err := s.Q.GetSettings(ctx)
		if err != nil {
			return nil, err
		}
		rows, err := s.Q.ListQueueCounters(ctx, date.Time)
		if err != nil {
			return nil, err
		}
		day := format.Date(date.Time)
		if set.TokenReset == sharedCounter {
			last := lastNumber(rows, 0, true)
			return []Counter{{QueueDate: day, LastToken: last, NextToken: last + 1}}, nil
		}
		docs, err := s.Q.ListDoctors(ctx, clinicdb.ListDoctorsParams{IsActive: sql.NullBool{Bool: true, Valid: true}, Limit: care.All})
		if err != nil {
			return nil, err
		}
		out, active := []Counter{}, map[int64]bool{}
		add := func(id int64, name string) {
			last := lastNumber(rows, id, false)
			out = append(out, Counter{Doctor: &format.IDName{ID: id, Name: name}, QueueDate: day, LastToken: last, NextToken: last + 1})
		}
		for _, d := range docs {
			active[d.ID] = true
			add(d.ID, d.Name)
		}
		for _, q := range rows { // gave out tokens that day, no longer active
			if !active[q.DoctorID] {
				add(q.DoctorID, q.DoctorName)
			}
		}
		return out, nil
	})
}

// Index GET /queue/tokens?from=&to=&doctor_id=&patient_id=&status= – newest first.
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	lq, errs := httpx.NewListQuery(r, ""), httpx.Errors{}
	from, to := care.Dates(lq)
	p := clinicdb.ListTokensParams{
		DoctorID: lq.ID("doctor_id"), PatientID: lq.ID("patient_id"), FromDate: from, ToDate: to,
		Status: care.OneOf(lq, errs, "status", statuses...), NewestFirst: true, Limit: lq.Limit(), Offset: lq.Offset(),
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.List(w, r, c.db, "tokens fetched", lq, func(ctx context.Context, s *care.Scope) ([]Resource, int64, error) {
		rows, err := s.Q.ListTokens(ctx, p)
		if err != nil {
			return nil, 0, err
		}
		total, err := s.Q.CountTokens(ctx, clinicdb.CountTokensParams{
			DoctorID: p.DoctorID, PatientID: p.PatientID, FromDate: from, ToDate: to, Status: p.Status,
		})
		return newList(rows, s), total, err
	})
}

func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return care.OK(w, r, c.db, "token fetched", func(ctx context.Context, s *care.Scope) (Resource, error) { return get(ctx, s, id) })
}

// WalkIn POST /queue/tokens
func (c *Controller) WalkIn(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		PatientID *int64 `json:"patient_id"`
		DoctorID  *int64 `json:"doctor_id"`
		Priority  int16  `json:"priority"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	errs := httpx.Errors{}
	if in.PatientID == nil {
		errs.Add("patient_id", "patient_id is required")
	}
	if in.DoctorID == nil {
		errs.Add("doctor_id", "doctor_id is required")
	}
	CheckPriority(errs, in.Priority)
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.Created(w, r, c.db, "token created", func(ctx context.Context, s *care.Scope) (Resource, error) {
		if err := s.Lock(ctx); err != nil {
			return Resource{}, err
		}
		return CheckIn(ctx, s, *in.PatientID, *in.DoctorID, in.Priority, nil)
	})
}

// CheckPriority: 0 is normal, higher is called first.
func CheckPriority(errs httpx.Errors, p int16) {
	if p < 0 || p > 100 {
		errs.Add("priority", "priority must be between 0 and 100")
	}
}

// CallNext POST /queue/call-next
func (c *Controller) CallNext(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		DoctorID *int64 `json:"doctor_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.DoctorID == nil {
		return httpx.FieldError("doctor_id", "doctor_id is required")
	}
	t, err := care.Do(r, c.db, func(ctx context.Context, s *care.Scope) (*Resource, error) { return callNext(ctx, s, *in.DoctorID) })
	if err != nil {
		return err
	}
	msg := "token called"
	if t == nil {
		msg = "queue empty"
	}
	httpx.OK(w, msg, t)
	return nil
}

// ChangeStatus PATCH /queue/tokens/{id}/status
func (c *Controller) ChangeStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Status *string `json:"status"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	errs := httpx.Errors{}
	if errs.Required("status", in.Status) {
		errs.OneOf("status", in.Status, statuses...)
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.OK(w, r, c.db, "token updated", func(ctx context.Context, s *care.Scope) (Resource, error) {
		return changeStatus(ctx, s, id, clinicdb.QueueStatus(*in.Status))
	})
}

// ChangePriority PATCH /queue/tokens/{id}/priority
func (c *Controller) ChangePriority(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Priority *int16 `json:"priority"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	errs := httpx.Errors{}
	if in.Priority == nil {
		errs.Add("priority", "priority is required")
	} else {
		CheckPriority(errs, *in.Priority)
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	return care.OK(w, r, c.db, "priority updated", func(ctx context.Context, s *care.Scope) (Resource, error) {
		if _, err := Find(ctx, s, id); err != nil {
			return Resource{}, err
		}
		if err := s.Q.SetTokenPriority(ctx, clinicdb.SetTokenPriorityParams{ID: id, Priority: *in.Priority, Now: s.Now, Actor: s.Actor}); err != nil {
			return Resource{}, err
		}
		return get(ctx, s, id)
	})
}

// ChangeDoctor PATCH /queue/tokens/{id}/doctor
func (c *Controller) ChangeDoctor(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		DoctorID *int64 `json:"doctor_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if in.DoctorID == nil {
		return httpx.FieldError("doctor_id", "doctor_id is required")
	}
	return care.OK(w, r, c.db, "token moved", func(ctx context.Context, s *care.Scope) (Resource, error) {
		return moveDoctor(ctx, s, id, *in.DoctorID)
	})
}
