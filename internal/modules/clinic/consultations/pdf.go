package consultations

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"hms_backend/internal/core/httpx"
	"hms_backend/internal/core/pdf"
	"hms_backend/internal/modules/clinic/care"
	"hms_backend/internal/store/clinicdb"
)

// PDF GET /consultations/{id}/prescription.pdf
func (c *Controller) PDF(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	doc, err := care.Do(r, c.db, func(ctx context.Context, s *care.Scope) ([]byte, error) {
		v, err := detail(ctx, s, id)
		if err != nil {
			return nil, err
		}
		set, err := s.Q.GetSettings(ctx)
		return prescription(v, set), err
	})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="prescription-%d.pdf"`, id))
	w.Header().Set("Content-Length", strconv.Itoa(len(doc)))
	_, _ = w.Write(doc)
	return nil
}

const (
	left   = 48.0
	right  = pdf.Width - 48
	bottom = pdf.Height - 60
)

// sheet writes downwards and starts a new page when the current one is full.
type sheet struct {
	pages []*pdf.Page
	y     float64
}

func (s *sheet) room(height float64) *pdf.Page {
	if len(s.pages) == 0 || s.y+height > bottom {
		s.pages, s.y = append(s.pages, &pdf.Page{}), 56
	}
	return s.pages[len(s.pages)-1]
}

func (s *sheet) text(x, size float64, bold bool, body string) {
	for _, line := range pdf.Wrap(body, size, bold, right-x) {
		s.room(size+4).Text(x, s.y, size, bold, line)
		s.y += size + 4
	}
}

func (s *sheet) rule() {
	s.room(16).Line(left, right, s.y-4)
	s.y += 12
}

func (s *sheet) section(title string, body *string) {
	if body == nil {
		return
	}
	s.room(34) // keep the title with its first line
	s.text(left, 9, true, title)
	s.text(left, 10, false, *body)
	s.y += 6
}

func prescription(v Detail, set clinicdb.GetSettingsRow) []byte {
	s := &sheet{}
	if set.PrescriptionHeader.Valid {
		s.text(left, 11, true, set.PrescriptionHeader.String)
		s.y += 2
	}
	s.text(left, 14, true, v.Doctor.Name)
	s.text(left, 9, false, join(" | ", v.Doctor.Qualification, prefixed("Reg. no. ", v.Doctor.RegistrationNumber)))
	s.rule()

	who := fmt.Sprintf("%s (%s)", v.Patient.FullName, v.Patient.PatientCode)
	s.room(14).TextRight(right, s.y, 10, false, v.VisitDate)
	s.text(left, 10, true, who)
	age := fmt.Sprintf("%d years", v.Patient.AgeYears)
	s.text(left, 9, false, join(" | ", &age, v.Patient.Gender))
	if v.Patient.Allergies != nil {
		s.text(left, 9, true, "Allergies: "+*v.Patient.Allergies)
	}
	if line := vitalsLine(v.Vitals); line != "" {
		s.text(left, 9, false, line)
	}
	s.rule()

	if v.Status != string(clinicdb.ConsultationStatusCompleted) {
		s.text(left, 11, true, strings.ToUpper(v.Status))
		s.y += 4
	}
	s.section("Complaints", v.ChiefComplaint)
	s.section("Examination", v.Examination)
	s.section("Diagnosis", v.Diagnosis)

	if len(v.Items) > 0 {
		s.room(40)
		s.text(left, 13, true, "Rx")
		s.y += 2
		for i, it := range v.Items {
			s.room(30)
			s.text(left, 10, true, fmt.Sprintf("%d. %s", i+1, it.MedicineName))
			var days *string
			if it.DurationDays != nil {
				d := fmt.Sprintf("%d day(s)", *it.DurationDays)
				days = &d
			}
			if line := join(" | ", it.Dosage, it.Frequency, it.Timing, days); line != "" {
				s.text(left+14, 9, false, line)
			}
			if it.Instructions != nil {
				s.text(left+14, 9, false, *it.Instructions)
			}
			s.y += 4
		}
		s.y += 4
	}
	s.section("Advice", v.Advice)
	s.section("Follow-up", v.FollowUpDate)

	s.y += 30
	s.room(30).TextRight(right, s.y, 10, true, v.Doctor.Name)
	s.y += 24
	if set.PrescriptionFooter.Valid {
		s.rule()
		s.text(left, 8, false, set.PrescriptionFooter.String)
	}
	if len(s.pages) > 1 {
		for i, p := range s.pages {
			p.TextRight(right, pdf.Height-30, 8, false, fmt.Sprintf("%s  %d / %d", v.Patient.PatientCode, i+1, len(s.pages)))
		}
	}
	return pdf.Render(s.pages...)
}

func vitalsLine(v *Vitals) string {
	if v == nil {
		return ""
	}
	var parts []string
	num := func(label string, n *float64, unit string) {
		if n != nil {
			parts = append(parts, fmt.Sprintf("%s %g%s", label, *n, unit))
		}
	}
	whole := func(label string, n *int16, unit string) {
		if n != nil {
			parts = append(parts, fmt.Sprintf("%s %d%s", label, *n, unit))
		}
	}
	if v.BpSystolic != nil && v.BpDiastolic != nil {
		parts = append(parts, fmt.Sprintf("BP %d/%d", *v.BpSystolic, *v.BpDiastolic))
	}
	whole("Pulse", v.PulseBpm, "")
	num("Temp", v.TemperatureC, "°C")
	whole("SpO2", v.Spo2Percent, "%")
	whole("Resp", v.RespiratoryRate, "")
	num("Weight", v.WeightKg, " kg")
	num("Height", v.HeightCm, " cm")
	num("BMI", v.BMI, "")
	return strings.Join(parts, " | ")
}

func prefixed(prefix string, v *string) *string {
	if v == nil {
		return nil
	}
	out := prefix + *v
	return &out
}

func join(sep string, parts ...*string) string {
	var out []string
	for _, p := range parts {
		if p != nil {
			out = append(out, *p)
		}
	}
	return strings.Join(out, sep)
}
