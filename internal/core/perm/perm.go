// Package perm is the single list of permission codes (api_contract_v2 §D2).
// Routes use these constants; cmd/seed writes them to the permissions table.
package perm

type Scope string

const (
	ScopeClinic   Scope = "clinic"
	ScopePlatform Scope = "platform"
)

type Permission struct {
	Code   string
	Module string
	Scope  Scope
}

// Clinic scope.
const (
	UserView   = "user.view"
	UserCreate = "user.create"
	UserUpdate = "user.update"
	UserDelete = "user.delete"

	RoleView   = "role.view"
	RoleCreate = "role.create"
	RoleUpdate = "role.update"
	RoleDelete = "role.delete"

	SettingsView   = "settings.view"
	SettingsUpdate = "settings.update"

	BillingView = "billing.view"

	DoctorView     = "doctor.view"
	DoctorCreate   = "doctor.create"
	DoctorUpdate   = "doctor.update"
	DoctorDelete   = "doctor.delete"
	DoctorSchedule = "doctor.schedule"
	DoctorLeave    = "doctor.leave"

	PatientView   = "patient.view"
	PatientCreate = "patient.create"
	PatientUpdate = "patient.update"
	PatientDelete = "patient.delete"

	AppointmentView   = "appointment.view"
	AppointmentCreate = "appointment.create"
	AppointmentUpdate = "appointment.update"
	AppointmentCancel = "appointment.cancel"

	QueueView     = "queue.view"
	QueueManage   = "queue.manage"
	QueueCallNext = "queue.call_next"

	ConsultationView   = "consultation.view"
	ConsultationCreate = "consultation.create"
	ConsultationUpdate = "consultation.update"
	ConsultationCancel = "consultation.cancel"
	VitalsRecord       = "vitals.record"

	MedicineView   = "medicine.view"
	MedicineCreate = "medicine.create"
	MedicineUpdate = "medicine.update"
)

// Platform scope.
const (
	PlatformClinicView   = "platform.clinic.view"
	PlatformClinicCreate = "platform.clinic.create"
	PlatformClinicUpdate = "platform.clinic.update"
	PlatformClinicDelete = "platform.clinic.delete"

	PlatformPlanView   = "platform.plan.view"
	PlatformPlanCreate = "platform.plan.create"
	PlatformPlanUpdate = "platform.plan.update"
	PlatformPlanDelete = "platform.plan.delete"

	PlatformCouponView   = "platform.coupon.view"
	PlatformCouponCreate = "platform.coupon.create"
	PlatformCouponUpdate = "platform.coupon.update"
	PlatformCouponDelete = "platform.coupon.delete"

	PlatformLeadView   = "platform.lead.view"
	PlatformLeadUpdate = "platform.lead.update"

	PlatformCampaignView   = "platform.campaign.view"
	PlatformCampaignCreate = "platform.campaign.create"
	PlatformCampaignUpdate = "platform.campaign.update"

	PlatformRoleView   = "platform.role.view"
	PlatformRoleCreate = "platform.role.create"
	PlatformRoleUpdate = "platform.role.update"
	PlatformRoleDelete = "platform.role.delete"

	PlatformSubscriptionManage = "platform.subscription.manage"
	PlatformInvoiceView        = "platform.invoice.view"
	PlatformInvoiceManage      = "platform.invoice.manage"

	PlatformUserView   = "platform.user.view"
	PlatformUserCreate = "platform.user.create"
	PlatformUserUpdate = "platform.user.update"
	PlatformUserDelete = "platform.user.delete"
)

// All returns every permission with its module and scope, for seeding.
func All() []Permission {
	clinic := map[string][]string{
		"user":         {UserView, UserCreate, UserUpdate, UserDelete},
		"role":         {RoleView, RoleCreate, RoleUpdate, RoleDelete},
		"settings":     {SettingsView, SettingsUpdate},
		"billing":      {BillingView},
		"doctor":       {DoctorView, DoctorCreate, DoctorUpdate, DoctorDelete, DoctorSchedule, DoctorLeave},
		"patient":      {PatientView, PatientCreate, PatientUpdate, PatientDelete},
		"appointment":  {AppointmentView, AppointmentCreate, AppointmentUpdate, AppointmentCancel},
		"queue":        {QueueView, QueueManage, QueueCallNext},
		"consultation": {ConsultationView, ConsultationCreate, ConsultationUpdate, ConsultationCancel, VitalsRecord},
		"medicine":     {MedicineView, MedicineCreate, MedicineUpdate},
	}
	platform := map[string][]string{
		"clinic":       {PlatformClinicView, PlatformClinicCreate, PlatformClinicUpdate, PlatformClinicDelete},
		"plan":         {PlatformPlanView, PlatformPlanCreate, PlatformPlanUpdate, PlatformPlanDelete},
		"coupon":       {PlatformCouponView, PlatformCouponCreate, PlatformCouponUpdate, PlatformCouponDelete},
		"lead":         {PlatformLeadView, PlatformLeadUpdate},
		"campaign":     {PlatformCampaignView, PlatformCampaignCreate, PlatformCampaignUpdate},
		"role":         {PlatformRoleView, PlatformRoleCreate, PlatformRoleUpdate, PlatformRoleDelete},
		"subscription": {PlatformSubscriptionManage},
		"invoice":      {PlatformInvoiceView, PlatformInvoiceManage},
		"user":         {PlatformUserView, PlatformUserCreate, PlatformUserUpdate, PlatformUserDelete},
	}
	var out []Permission
	for _, group := range []struct {
		scope Scope
		m     map[string][]string
	}{{ScopeClinic, clinic}, {ScopePlatform, platform}} {
		for module, codes := range group.m {
			for _, c := range codes {
				out = append(out, Permission{Code: c, Module: module, Scope: group.scope})
			}
		}
	}
	return out
}
