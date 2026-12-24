package consultations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"hms_backend/internal/core/format"
	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/null"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/modules/clinic/doctors"
	"hms_backend/internal/modules/clinic/queue"
	"hms_backend/internal/store/clinicdb"
)

// List returns one page and the total. Patient screens use it too.
func List(ctx context.Context, s *care.Scope, p clinicdb.ListConsultationsParams) ([]Resource, int64, error) {
	rows, err := s.Q.ListConsultations(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Resource, len(rows))
	for i, c := range rows {
		out[i] = newResource(c, s)
	}
	total, err := s.Q.CountConsultations(ctx, clinicdb.CountConsultationsParams{
		DoctorID: p.DoctorID, PatientID: p.PatientID, FromDate: p.FromDate, ToDate: p.ToDate,
		FollowUpFrom: p.FollowUpFrom, FollowUpTo: p.FollowUpTo, Status: p.Status, Search: p.Search,
	})
	return out, total, err
}

// PatientVitals is every visit's vitals, oldest first, for charts.
func PatientVitals(ctx context.Context, s *care.Scope, patientID int64) ([]VisitVitals, error) {
	rows, err := s.Q.ListConsultations(ctx, clinicdb.ListConsultationsParams{PatientID: null.ID(&patientID), Limit: care.All})
	out := []VisitVitals{}
	for i := len(rows) - 1; i >= 0; i-- {
		if v := newVitals(rows[i], s.TZ); v != nil && rows[i].Status != clinicdb.ConsultationStatusCancelled {
			out = append(out, VisitVitals{VisitDate: format.Date(rows[i].VisitDate), ConsultationID: rows[i].ID, Vitals: v})
		}
	}
	return out, err
}

// PatientItems is every visit's prescription lines, newest visit first.
func PatientItems(ctx context.Context, s *care.Scope, patientID int64) ([]VisitItem, error) {
	rows, err := s.Q.ListPatientPrescriptions(ctx, patientID)
	out := make([]VisitItem, len(rows))
	for i, r := range rows {
		out[i] = VisitItem{
			Item: newItem(clinicdb.PrescriptionItem{
				ID: r.ID, MedicineID: r.MedicineID, MedicineName: r.MedicineName, Dosage: r.Dosage, Frequency: r.Frequency,
				DurationDays: r.DurationDays, Timing: r.Timing, Instructions: r.Instructions, SortOrder: r.SortOrder, CreatedAt: r.CreatedAt,
			}, s.TZ),
			VisitDate: format.Date(r.VisitDate), ConsultationID: r.ConsultationID, Doctor: format.IDName{ID: r.DoctorID, Name: r.DoctorName},
		}
	}
	return out, err
}

func findOne(ctx context.Context, s *care.Scope, p clinicdb.ListConsultationsParams, missing string) (clinicdb.ListConsultationsRow, error) {
	p.Limit = 1
	rows, err := s.Q.ListConsultations(ctx, p)
	if err == nil && len(rows) == 0 {
		err = httpx.NotFound(missing)
	}
	if err != nil {
		return clinicdb.ListConsultationsRow{}, err
	}
	return rows[0], nil
}

func find(ctx context.Context, s *care.Scope, id int64) (clinicdb.ListConsultationsRow, error) {
	return findOne(ctx, s, clinicdb.ListConsultationsParams{ID: null.ID(&id)}, "consultation not found")
}

// lockDraft locks a consultation for writing and refuses one that is closed.
func lockDraft(ctx context.Context, s *care.Scope, id int64) (clinicdb.ListConsultationsRow, error) {
	if _, err := s.Q.LockConsultation(ctx, id); err != nil {
		return clinicdb.ListConsultationsRow{}, err
	}
	c, err := find(ctx, s, id)
	if err == nil && c.Status != clinicdb.ConsultationStatusDraft {
		err = httpx.Conflict(httpx.CodeConflict, fmt.Sprintf("consultation is %s; it can no longer be changed", c.Status))
	}
	return c, err
}

func items(ctx context.Context, s *care.Scope, id int64) ([]Item, error) {
	rows, err := s.Q.ListPrescriptionItems(ctx, id)
	out := make([]Item, len(rows))
	for i, r := range rows {
		out[i] = newItem(r, s.TZ)
	}
	return out, err
}

func detail(ctx context.Context, s *care.Scope, id int64) (Detail, error) {
	c, err := find(ctx, s, id)
	if err != nil {
		return Detail{}, err
	}
	list, err := items(ctx, s, id)
	return Detail{Resource: newResource(c, s), Items: list}, err
}

// start opens the visit for a token (§C6.1).
func start(ctx context.Context, s *care.Scope, tokenID int64) (Detail, error) {
	if err := s.Lock(ctx); err != nil {
		return Detail{}, err
	}
	t, err := queue.Find(ctx, s, tokenID)
	var e *httpx.Error
	if errors.As(err, &e) {
		return Detail{}, httpx.FieldError("queue_token_id", "token not found")
	}
	if err != nil {
		return Detail{}, err
	}
	if t.ConsultationID.Valid {
		return Detail{}, httpx.Conflict(httpx.CodeConflict, "a consultation already exists for this token")
	}
	switch t.Status {
	case clinicdb.QueueStatusWaiting, clinicdb.QueueStatusCalled, clinicdb.QueueStatusInConsultation:
	default:
		return Detail{}, httpx.FieldError("queue_token_id", fmt.Sprintf("cannot start a consultation for a %s token", t.Status))
	}
	d, err := doctors.Find(ctx, s, t.DoctorID)
	if err != nil {
		return Detail{}, err
	}
	paid, err := s.Q.CountPaidVisits(ctx, clinicdb.CountPaidVisitsParams{
		PatientID: t.PatientID, DoctorID: t.DoctorID, FromDate: t.QueueDate.AddDate(0, 0, -int(d.FollowUpDays)), ToDate: t.QueueDate,
	})
	if err != nil {
		return Detail{}, err
	}
	p := clinicdb.CreateConsultationParams{
		QueueTokenID: t.ID, PatientID: t.PatientID, DoctorID: t.DoctorID, VisitDate: t.QueueDate, Fee: d.ConsultationFee, Now: s.Now, Actor: s.Actor,
	}
	if paid > 0 {
		p.Fee = d.FollowUpFee
	}
	if t.AppointmentID.Valid {
		rows, err := s.Q.ListAppointments(ctx, clinicdb.ListAppointmentsParams{ID: t.AppointmentID, Limit: 1})
		if err != nil {
			return Detail{}, err
		}
		if len(rows) > 0 {
			p.ChiefComplaint = rows[0].Reason
		}
	}
	id, err := s.Q.CreateConsultation(ctx, p)
	if err != nil {
		return Detail{}, err
	}
	if err := queue.SetStatus(ctx, s, t, clinicdb.QueueStatusInConsultation, sql.NullString{}); err != nil {
		return Detail{}, err
	}
	return detail(ctx, s, id)
}

func save(ctx context.Context, s *care.Scope, id int64, in *Input) (Detail, error) {
	c, err := lockDraft(ctx, s, id)
	if err != nil {
		return Detail{}, err
	}
	followUp, err := in.followUpDate(c.FollowUpDate, c.VisitDate)
	if err != nil {
		return Detail{}, err
	}
	fee := c.Fee
	if in.Fee != nil {
		fee = in.fee.String()
	}
	err = s.Q.UpdateConsultation(ctx, clinicdb.UpdateConsultationParams{
		ID: id, ChiefComplaint: in.ChiefComplaint.or(c.ChiefComplaint), History: in.History.or(c.History), Examination: in.Examination.or(c.Examination),
		Diagnosis: in.Diagnosis.or(c.Diagnosis), Advice: in.Advice.or(c.Advice), FollowUpDate: followUp, Fee: fee, Now: s.Now, Actor: s.Actor,
	})
	if err != nil {
		return Detail{}, err
	}
	if in.Vitals != nil {
		if err := saveVitals(ctx, s, id, in.Vitals); err != nil {
			return Detail{}, err
		}
	}
	if in.Items != nil {
		if err := replaceItems(ctx, s, id, *in.Items, "prescription_items"); err != nil {
			return Detail{}, err
		}
	}
	return detail(ctx, s, id)
}

func saveVitals(ctx context.Context, s *care.Scope, id int64, v *VitalsInput) error {
	return s.Q.SaveVitals(ctx, clinicdb.SaveVitalsParams{
		ConsultationID: id, HeightCm: tenth(v.HeightCm), WeightKg: tenth(v.WeightKg), TemperatureC: tenth(v.TemperatureC),
		PulseBpm: null.Int16(v.PulseBpm), BpSystolic: null.Int16(v.BpSystolic), BpDiastolic: null.Int16(v.BpDiastolic),
		Spo2Percent: null.Int16(v.Spo2Percent), RespiratoryRate: null.Int16(v.RespiratoryRate), Actor: s.Actor, Now: s.Now,
	})
}

// itemParams checks the medicine and copies its name when the line has none.
func itemParams(ctx context.Context, s *care.Scope, id int64, in *ItemInput, order int16, errs httpx.Errors, prefix string) (clinicdb.CreatePrescriptionItemParams, error) {
	p := clinicdb.CreatePrescriptionItemParams{
		ConsultationID: id, MedicineID: null.ID(in.MedicineID), MedicineName: null.String(in.MedicineName).String, Dosage: null.String(in.Dosage),
		Frequency: null.String(in.Frequency), DurationDays: null.Int16(in.DurationDays), Timing: null.String(in.Timing),
		Instructions: null.String(in.Instructions), SortOrder: order, Now: s.Now,
	}
	if in.MedicineID == nil {
		return p, nil
	}
	m, err := s.Q.GetMedicine(ctx, *in.MedicineID)
	if errors.Is(err, sql.ErrNoRows) {
		errs.Add(prefix+"medicine_id", "medicine not found")
		return p, nil
	}
	if err == nil && p.MedicineName == "" {
		p.MedicineName = withStrength(m.Name, m.Strength)
	}
	return p, err
}

// replaceItems swaps the whole list; the order is the order sent.
func replaceItems(ctx context.Context, s *care.Scope, id int64, list []*ItemInput, key string) error {
	errs := httpx.Errors{}
	params := make([]clinicdb.CreatePrescriptionItemParams, len(list))
	for i, in := range list {
		var err error
		if params[i], err = itemParams(ctx, s, id, in, int16(i+1), errs, fmt.Sprintf("%s.%d.", key, i)); err != nil {
			return err
		}
	}
	if errs.Any() {
		return httpx.Validation(errs)
	}
	if err := s.Q.ClearPrescriptionItems(ctx, id); err != nil {
		return err
	}
	for _, p := range params {
		if _, err := s.Q.CreatePrescriptionItem(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// closeVisit completes or cancels a draft and does the same to its token and appointment.
func closeVisit(ctx context.Context, s *care.Scope, id int64, to clinicdb.ConsultationStatus, reason sql.NullString) (Detail, error) {
	if err := s.Lock(ctx); err != nil {
		return Detail{}, err
	}
	c, err := lockDraft(ctx, s, id)
	if err != nil {
		return Detail{}, err
	}
	p := clinicdb.CloseConsultationParams{ID: id, Status: to, CancelReason: reason, Now: s.Now, Actor: s.Actor}
	token := clinicdb.QueueStatusCancelled
	if to == clinicdb.ConsultationStatusCompleted {
		if !c.Diagnosis.Valid {
			return Detail{}, httpx.FieldError("diagnosis", "diagnosis is required to complete the consultation")
		}
		p.CompletedAt = null.Time(s.Now)
		token = clinicdb.QueueStatusCompleted
	}
	if err := s.Q.CloseConsultation(ctx, p); err != nil {
		return Detail{}, err
	}
	t, err := queue.Find(ctx, s, c.QueueTokenID)
	if err != nil {
		return Detail{}, err
	}
	// The queue screen may have completed the token already.
	if t.Status != token {
		if err := queue.SetStatus(ctx, s, t, token, reason); err != nil {
			return Detail{}, err
		}
	}
	return detail(ctx, s, id)
}
