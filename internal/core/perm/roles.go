package perm

// RoleDef is a role template: seeded for the platform, or copied into every new clinic.
type RoleDef struct {
	Code        string
	Name        string
	Description string
	Perms       []string
}

// DefaultClinicRoles are created (is_system = true) for every clinic at onboarding (§D2).
func DefaultClinicRoles() []RoleDef {
	return []RoleDef{
		{"clinic_admin", "Clinic Admin", "Full access to the clinic", Codes(ScopeClinic)},
		{"doctor", "Doctor", "Consultations and own queue", []string{
			PatientView, AppointmentView, QueueView, QueueCallNext,
			ConsultationView, ConsultationCreate, ConsultationUpdate, ConsultationCancel,
			VitalsRecord, MedicineView, MedicineCreate,
		}},
		{"receptionist", "Receptionist", "Front desk: patients, appointments, queue", []string{
			PatientView, PatientCreate, PatientUpdate,
			AppointmentView, AppointmentCreate, AppointmentUpdate, AppointmentCancel,
			QueueView, QueueManage, DoctorView,
		}},
		{"nurse", "Nurse", "Vitals and queue", []string{PatientView, QueueView, VitalsRecord, ConsultationView}},
	}
}

// Codes lists every permission code of a scope.
func Codes(scope Scope) []string {
	var out []string
	for _, p := range All() {
		if p.Scope == scope {
			out = append(out, p.Code)
		}
	}
	return out
}
