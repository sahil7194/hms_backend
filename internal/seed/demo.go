package seed

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"hms_backend/internal/config"
	coreauth "hms_backend/internal/core/auth"
	"hms_backend/internal/core/format"
	"hms_backend/internal/core/perm"
	"hms_backend/internal/core/tenant"
	"hms_backend/internal/database"
	"hms_backend/internal/modules/platform/clinics"
	"hms_backend/internal/store/clinicdb"
	"hms_backend/internal/store/publicdb"
)

// Demo data mirrors hms/frontend src/app/core/mock (mock-db.ts DEMO_ACCOUNTS, identity.ts,
// handlers/users.mock.ts, store.ts, billing-store.ts) so the same logins work against the API.
// Every value here is a published demo value, never a real credential.

type demoUser struct {
	name, email, phone, password string
	roles                        []string
	active                       bool
}

var platformUsers = []demoUser{
	{"Platform Admin", "admin@platform.test", "+919800000001", "Platform@123", []string{"platform_admin"}, true},
	{"Support Desk", "support@platform.test", "+919800000002", "Support@123", []string{"platform_support"}, true},
	{"Finance Team", "finance@platform.test", "+919800000003", "Finance@123", []string{"platform_accounts"}, true},
	{"Ravi Old Ops", "ravi.ops@platform.test", "+919800000004", "RaviOps@123", []string{"platform_support"}, false},
}

type demoClinic struct {
	name, slug, orgType, city, state, address, pin, gstin, phone, email string
	plan                                                                string
	status                                                              publicdb.ClinicStatus // after onboarding
	admin                                                               demoUser
}

var demoClinics = []demoClinic{
	{"Sunrise Clinic", "sunrise", "clinic", "Pune", "Maharashtra", "12, MG Road", "411001", "27ABCDE1234F1Z5", "+919812345678", "contact@sunrise.in", "pro", publicdb.ClinicStatusActive,
		demoUser{"Dr. Anil Mehta", "anil.mehta@sunrise.test", "+919812345601", "Clinic@123", nil, true}},
	{"CarePoint Hospital", "carepoint", "small_hospital", "Mumbai", "Maharashtra", "", "400001", "", "", "contact@carepoint.in", "enterprise", publicdb.ClinicStatusActive,
		demoUser{"Dr. Rakesh Iyer", "rakesh@carepoint.test", "+919845000042", "Clinic@123", nil, true}},
	{"Green Valley Diagnostics", "greenvalley", "clinic", "Nashik", "Maharashtra", "", "400001", "", "", "contact@greenvalley.in", "trial", publicdb.ClinicStatusActive,
		demoUser{"Dr. Sneha Kulkarni", "sneha@greenvalley.test", "+919845000043", "Clinic@123", nil, true}},
	{"Shanti Family Clinic", "shanti", "clinic", "Bengaluru", "Karnataka", "", "400001", "", "", "contact@shanti.in", "starter", publicdb.ClinicStatusSuspended,
		demoUser{"Dr. Kavya Rao", "kavya.rao@shanti.test", "+919845000041", "Shanti@123", nil, true}},
	{"Lotus Child Care", "lotus", "clinic", "Hyderabad", "Telangana", "", "400001", "", "", "contact@lotus.in", "pro", publicdb.ClinicStatusActive,
		demoUser{"Dr. Arjun Reddy", "arjun@lotus.test", "+919845000044", "Clinic@123", nil, true}},
	{"Metro Ortho Centre", "metroortho", "clinic", "Delhi", "Delhi", "", "400001", "", "", "contact@metroortho.in", "pro", publicdb.ClinicStatusActive,
		demoUser{"Dr. Vikram Singh", "vikram@metroortho.test", "+919845000045", "Clinic@123", nil, true}},
	{"Sai Dental Studio", "saidental", "clinic", "Ahmedabad", "Gujarat", "", "400001", "", "", "contact@saidental.in", "starter", publicdb.ClinicStatusActive,
		demoUser{"Dr. Farah Shaikh", "farah@saidental.test", "+919845000046", "Clinic@123", nil, true}},
	{"Old Town Clinic", "oldtown", "clinic", "Kolkata", "West Bengal", "", "400001", "", "", "contact@oldtown.in", "starter", publicdb.ClinicStatusClosed,
		demoUser{"Dr. Amit Bose", "amit@oldtown.test", "+919845000047", "Clinic@123", nil, true}},
}

// Sunrise staff besides the admin (handlers/users.mock.ts). The admin also gets "doctor".
var sunriseStaff = []demoUser{
	{"Reception One", "reception@sunrise.test", "+919812345602", "Reception@123", []string{"receptionist"}, true},
	{"Nurse One", "nurse1@sunrise.test", "+919812345603", "Nurse@123", []string{"nurse", "senior_nurse"}, true},
	{"Dr. Priya Shah", "priya.shah@sunrise.test", "+919812345604", "Doctor@123", []string{"doctor"}, true},
	{"Reception Two", "frontdesk@sunrise.test", "+919812345605", "Frontdesk@123", []string{"receptionist"}, false},
	{"Accounts Desk", "accounts@sunrise.test", "", "Accounts@123", []string{"accounts"}, true},
}

// Custom (non-system) Sunrise roles.
var sunriseCustomRoles = []perm.RoleDef{
	{Code: "accounts", Name: "Accounts", Description: "Billing and clinic profile", Perms: []string{perm.BillingView, perm.SettingsView}},
	{Code: "senior_nurse", Name: "Senior Nurse", Description: "Vitals + queue", Perms: []string{
		perm.PatientView, perm.PatientUpdate, perm.QueueView, perm.QueueManage, perm.VitalsRecord, perm.ConsultationView,
	}},
}

// Demo seeds the demo world. It runs Reference first and skips when Sunrise already exists.
func Demo(ctx context.Context, cfg config.DB, db *database.DB, now time.Time, log func(string, ...any)) error {
	if err := Reference(ctx, db, now, log); err != nil {
		return err
	}
	q := publicdb.New(db.DB)
	if _, err := q.GetClinicBySlug(ctx, "sunrise"); err == nil {
		log("demo data already present (clinic \"sunrise\" exists): nothing to do")
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	// Platform users.
	err := inTx(ctx, db, func(q *publicdb.Queries) error {
		for _, u := range platformUsers {
			if _, err := createUser(ctx, q, nil, u, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("platform users: %w", err)
	}
	log("platform users: %d", len(platformUsers))

	// Clinics, through the same onboarding as POST /platform/clinics (schema + tenant migrations).
	svc := clinics.NewService(cfg, db, q)
	var sunrise publicdb.Clinic
	for _, c := range demoClinics {
		plan, err := q.GetPlanByCode(ctx, c.plan)
		if err != nil {
			return fmt.Errorf("plan %s: %w", c.plan, err)
		}
		in := clinics.OnboardInput{
			Profile: clinics.ProfileFields{
				Name: &c.name, OrgType: &c.orgType, Timezone: ptr("Asia/Kolkata"),
				Email: opt(c.email), PhoneNumber: opt(c.phone), Address: opt(c.address),
				City: opt(c.city), State: opt(c.state), PinCode: opt(c.pin), Gstin: opt(c.gstin),
			},
			Slug:   c.slug,
			PlanID: plan.ID,
			Admin:  clinics.AdminUser{Name: c.admin.name, Email: c.admin.email, PhoneNumber: c.admin.phone, Password: c.admin.password},
		}
		id, provisionErr, err := svc.Onboard(ctx, in)
		if err != nil {
			return fmt.Errorf("clinic %s: %w", c.slug, err)
		}
		if provisionErr != nil {
			return fmt.Errorf("clinic %s: %w", c.slug, provisionErr)
		}
		if c.status != publicdb.ClinicStatusActive {
			if err := q.UpdateClinicStatus(ctx, publicdb.UpdateClinicStatusParams{ID: id, Status: c.status, Now: now}); err != nil {
				return err
			}
		}
		if c.slug == "sunrise" {
			if sunrise, err = q.GetClinicBySlug(ctx, "sunrise"); err != nil {
				return err
			}
		}
		log("clinic %-12s %-10s plan %s", c.slug, c.status, c.plan)
	}

	staff, err := seedSunriseStaff(ctx, db, sunrise, now)
	if err != nil {
		return fmt.Errorf("sunrise staff: %w", err)
	}
	log("sunrise staff: %d users", len(staff))

	if err := seedSunriseTenant(ctx, db, sunrise, staff, now); err != nil {
		return fmt.Errorf("sunrise clinic data: %w", err)
	}
	log("sunrise: 4 doctors with schedules and leaves, 18 patients, 20 medicines")
	return nil
}

// seedSunriseStaff adds custom roles and staff; returns user ids by email (admin included).
func seedSunriseStaff(ctx context.Context, db *database.DB, c publicdb.Clinic, now time.Time) (map[string]int64, error) {
	ids := map[string]int64{}
	err := inTx(ctx, db, func(q *publicdb.Queries) error {
		for _, def := range sunriseCustomRoles {
			if _, err := ensureRole(ctx, q, &c.ID, def, false, now); err != nil {
				return err
			}
		}
		admin, err := q.GetUserByEmail(ctx, "anil.mehta@sunrise.test")
		if err != nil {
			return err
		}
		ids[admin.Email] = admin.ID
		if err := assignRoles(ctx, q, c.ID, admin.ID, []string{"doctor"}, now); err != nil {
			return err
		}
		for _, u := range sunriseStaff {
			id, err := createUser(ctx, q, &c.ID, u, now)
			if err != nil {
				return err
			}
			ids[u.email] = id
		}
		return nil
	})
	return ids, err
}

type demoDoctor struct {
	mockID                                         int
	name, specialization, qualification, reg, mail string
	fee, followUpFee                               string
	followUpDays                                   int16
	active                                         bool
	userEmail                                      string
}

func seedSunriseTenant(ctx context.Context, db *database.DB, c publicdb.Clinic, staff map[string]int64, now time.Time) error {
	doctors := []demoDoctor{
		{4, "Dr. Anil Mehta", "General Physician", "MBBS, MD", "MMC-123456", "mehta@sunrise.in", "500.00", "200.00", 7, true, "anil.mehta@sunrise.test"},
		{5, "Dr. Priya Shah", "Paediatrician", "MBBS, DCH", "", "priya@sunrise.in", "600.00", "250.00", 7, true, "priya.shah@sunrise.test"},
		{6, "Dr. R. Iyer", "Orthopaedic", "MBBS, MS (Ortho)", "", "", "800.00", "300.00", 10, true, ""},
		{7, "Dr. S. Khan", "Dermatologist", "MBBS, DDVL", "", "", "500.00", "200.00", 7, false, ""},
	}
	admin := sql.NullInt64{Int64: staff["anil.mehta@sunrise.test"], Valid: true}
	reception := sql.NullInt64{Int64: staff["reception@sunrise.test"], Valid: true}
	today := format.Today(c.Timezone)

	return tenant.TxSchema(ctx, db, c.SchemaName, func(q *clinicdb.Queries) error {
		doctorIDs := map[int]int64{}
		for _, d := range doctors {
			reg := d.reg
			if reg == "" {
				reg = fmt.Sprintf("MMC-%d", 100000+d.mockID*1111)
			}
			user := sql.NullInt64{}
			if d.userEmail != "" {
				user = sql.NullInt64{Int64: staff[d.userEmail], Valid: true}
			}
			id, err := q.SeedDoctor(ctx, clinicdb.SeedDoctorParams{
				UserID: user, Name: d.name, PhoneNumber: ns(fmt.Sprintf("+9198000000%02d", d.mockID)), Email: ns(d.mail),
				Specialization: ns(d.specialization), Qualification: ns(d.qualification), RegistrationNumber: ns(reg),
				ConsultationFee: d.fee, FollowUpFee: d.followUpFee, FollowUpDays: d.followUpDays, IsActive: d.active, Now: now,
			})
			if err != nil {
				return err
			}
			doctorIDs[d.mockID] = id

			// Mon–Sat; Saturday mornings only; Dr. Iyer evenings only with 20-minute slots.
			for dow := int16(1); dow <= 6; dow++ {
				blocks := [][2]string{{"09:00:00", "13:00:00"}, {"17:00:00", "20:00:00"}}
				slot := sql.NullInt16{}
				switch {
				case d.mockID == 6:
					blocks, slot = [][2]string{{"17:00:00", "20:00:00"}}, sql.NullInt16{Int16: 20, Valid: true}
				case dow == 6:
					blocks = [][2]string{{"09:00:00", "13:00:00"}}
				}
				for _, b := range blocks {
					err := q.SeedDoctorSchedule(ctx, clinicdb.SeedDoctorScheduleParams{
						DoctorID: id, DayOfWeek: dow, StartTime: b[0], EndTime: b[1], SlotMinutes: slot, Now: now,
					})
					if err != nil {
						return err
					}
				}
			}
		}

		leaves := []clinicdb.SeedDoctorLeaveParams{
			{DoctorID: doctorIDs[4], LeaveDate: today.AddDate(0, 0, 18), Reason: ns("Conference")},
			{DoctorID: doctorIDs[5], LeaveDate: today.AddDate(0, 0, 3), StartTime: ns("17:00:00"), EndTime: ns("20:00:00"), Reason: ns("Personal")},
		}
		for _, l := range leaves {
			l.Now, l.CreatedBy = now, admin
			if err := q.SeedDoctorLeave(ctx, l); err != nil {
				return err
			}
		}

		for i, p := range demoPatients() {
			if err := q.SeedPatient(ctx, p.params(i, reception, now)); err != nil {
				return err
			}
		}
		for i, m := range demoMedicines {
			err := q.SeedMedicine(ctx, clinicdb.SeedMedicineParams{
				Name: m[0], GenericName: ns(m[1]), Form: ns(m[2]), Strength: ns(m[3]), DefaultDosage: ns(m[4]),
				DefaultFrequency: ns(m[5]), DefaultDurationDays: days(m[6]), IsActive: i != len(demoMedicines)-1, Now: now,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
}

type demoPatient struct {
	first, last string
	age         int16
	gender      string
	city, blood string
	allergies   string
}

func demoPatients() []demoPatient {
	return []demoPatient{
		{"Ravi", "Kumar", 27, "male", "Pune", "B+", "Penicillin"}, {"Sneha", "Patil", 34, "female", "Pune", "O+", ""},
		{"Amit", "Joshi", 45, "male", "Pune", "A+", ""}, {"Kavita", "Rao", 52, "female", "Pimpri", "AB+", "Sulfa drugs"},
		{"Rahul", "Deshmukh", 19, "male", "Pune", "O-", ""}, {"Meera", "Iyer", 61, "female", "Pune", "B-", ""},
		{"Sanjay", "Gupta", 38, "male", "Hadapsar", "A-", ""}, {"Pooja", "Nair", 29, "female", "Pune", "O+", "Dust"},
		{"Vikram", "Singh", 47, "male", "Kothrud", "B+", ""}, {"Anjali", "Kulkarni", 8, "female", "Pune", "A+", ""},
		{"Farhan", "Shaikh", 33, "male", "Pune", "O+", ""}, {"Lata", "Pawar", 70, "female", "Wakad", "AB-", "Aspirin"},
		{"Nikhil", "Jain", 24, "male", "Pune", "B+", ""}, {"Divya", "Menon", 41, "female", "Baner", "A+", ""},
		{"Arjun", "Reddy", 36, "male", "Pune", "O+", ""}, {"Neha", "Bhosale", 31, "female", "Aundh", "B+", ""},
		{"Ishaan", "Kumar", 4, "male", "Pune", "B+", ""}, {"Geeta", "Sharma", 58, "female", "Pune", "O+", ""},
	}
}

// params follows store.ts: codes P-000501…, every 4th patient without DOB,
// Ravi (501) and Ishaan (517) sharing a family phone.
func (p demoPatient) params(i int, createdBy sql.NullInt64, now time.Time) clinicdb.SeedPatientParams {
	id := 501 + i
	dob := sql.NullTime{}
	if i%4 != 3 {
		year := now.Year() - int(p.age) - 1
		dob = sql.NullTime{Time: time.Date(year, time.Month(i%12+1), (i*7)%28+1, 0, 0, 0, 0, time.UTC), Valid: true}
	}
	phone := fmt.Sprintf("+9198%s", strconv.Itoa(12345678 + i*4111)[:8])
	if id == 517 {
		phone = "+919812345678"
	}
	email := ""
	if i%3 == 0 {
		email = strings.ToLower(p.first) + "@example.com"
	}
	abha, ecName, ecPhone := "", "", ""
	if i%5 == 0 {
		abha = fmt.Sprintf("12-3456-7890-%d", 1000+i)
	}
	if i%2 == 0 {
		ecName, ecPhone = "Family of "+p.first, "+919812300000"
	}
	streets := []string{"Shivaji Nagar", "FC Road", "Camp", "Model Colony"}
	return clinicdb.SeedPatientParams{
		PatientCode: fmt.Sprintf("P-%06d", id), FirstName: p.first, LastName: ns(p.last),
		Gender:      clinicdb.NullGender{Gender: clinicdb.Gender(p.gender), Valid: true},
		DateOfBirth: dob, AgeYears: sql.NullInt16{Int16: p.age, Valid: true}, PhoneNumber: ns(phone), Email: ns(email),
		BloodGroup: ns(p.blood), Address: ns(fmt.Sprintf("%d, %s", 10+i, streets[i%4])), City: ns(p.city),
		PinCode: ns(fmt.Sprintf("4110%02d", i%50)), AbhaNumber: ns(abha), EmergencyContactName: ns(ecName),
		EmergencyContactPhone: ns(ecPhone), Allergies: ns(p.allergies), CreatedBy: createdBy, Now: now,
	}
}

// name, generic, form, strength, dosage, frequency, days (store.ts MEDS). The last one is inactive.
var demoMedicines = [][7]string{
	{"Paracetamol 650 mg", "Paracetamol", "tablet", "650 mg", "650 mg", "1-1-1", "3"},
	{"Paracetamol 500 mg", "Paracetamol", "tablet", "500 mg", "500 mg", "1-1-1", "3"},
	{"Azithromycin 500 mg", "Azithromycin", "tablet", "500 mg", "500 mg", "1-0-0", "3"},
	{"Amoxicillin 500 mg", "Amoxicillin", "capsule", "500 mg", "500 mg", "1-1-1", "5"},
	{"Cetirizine 10 mg", "Cetirizine", "tablet", "10 mg", "10 mg", "0-0-1", "5"},
	{"Pantoprazole 40 mg", "Pantoprazole", "tablet", "40 mg", "40 mg", "1-0-0", "7"},
	{"Ondansetron 4 mg", "Ondansetron", "tablet", "4 mg", "4 mg", "SOS", "3"},
	{"ORS sachet", "Oral rehydration salts", "other", "21.8 g", "1 sachet", "after each loose stool", "3"},
	{"Ibuprofen 400 mg", "Ibuprofen", "tablet", "400 mg", "400 mg", "1-0-1", "3"},
	{"Metformin 500 mg", "Metformin", "tablet", "500 mg", "500 mg", "1-0-1", "30"},
	{"Amlodipine 5 mg", "Amlodipine", "tablet", "5 mg", "5 mg", "1-0-0", "30"},
	{"Salbutamol inhaler", "Salbutamol", "inhaler", "100 mcg", "2 puffs", "SOS", "30"},
	{"Paracetamol syrup 250 mg/5 ml", "Paracetamol", "syrup", "250 mg/5 ml", "5 ml", "1-1-1", "3"},
	{"Cough syrup (Dextromethorphan)", "Dextromethorphan", "syrup", "10 mg/5 ml", "10 ml", "1-1-1", "5"},
	{"Vitamin D3 60000 IU", "Cholecalciferol", "capsule", "60000 IU", "1 cap", "weekly", "56"},
	{"Diclofenac gel", "Diclofenac", "ointment", "1%", "apply locally", "1-1-1", "7"},
	{"Ciprofloxacin eye drops", "Ciprofloxacin", "drops", "0.3%", "1 drop", "1-1-1-1", "5"},
	{"Montelukast 10 mg", "Montelukast", "tablet", "10 mg", "10 mg", "0-0-1", "14"},
	{"Calcium + D3", "Calcium carbonate", "tablet", "500 mg", "1 tab", "0-1-0", "30"},
	{"Old cough mixture", "Mixed", "syrup", "—", "10 ml", "1-1-1", "5"},
}

// ---------- helpers ----------

func createUser(ctx context.Context, q *publicdb.Queries, clinicID *int64, u demoUser, now time.Time) (int64, error) {
	hash, err := coreauth.HashPassword(u.password)
	if err != nil {
		return 0, err
	}
	cid := sql.NullInt64{}
	if clinicID != nil {
		cid = sql.NullInt64{Int64: *clinicID, Valid: true}
	}
	row, err := q.CreateUser(ctx, publicdb.CreateUserParams{
		ClinicID: cid, Name: u.name, Email: u.email, PhoneNumber: ns(u.phone),
		PasswordHash: hash, IsActive: u.active, Now: now,
	})
	if err != nil {
		return 0, fmt.Errorf("user %s: %w", u.email, err)
	}
	cidPtr := clinicID
	return row.ID, assignRoles(ctx, q, valueOr(cidPtr), row.ID, u.roles, now)
}

func assignRoles(ctx context.Context, q *publicdb.Queries, clinicID, userID int64, codes []string, now time.Time) error {
	cid := sql.NullInt64{Int64: clinicID, Valid: clinicID != 0}
	for _, code := range codes {
		r, err := q.GetRoleByCode(ctx, publicdb.GetRoleByCodeParams{ClinicID: cid, Code: code})
		if err != nil {
			return fmt.Errorf("role %s: %w", code, err)
		}
		if err := q.AssignUserRole(ctx, publicdb.AssignUserRoleParams{UserID: userID, RoleID: r.ID, Now: now}); err != nil {
			return err
		}
	}
	return nil
}

func ns(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ptr[T any](v T) *T { return &v }

func valueOr(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func days(s string) sql.NullInt16 {
	n, err := strconv.Atoi(s)
	return sql.NullInt16{Int16: int16(n), Valid: err == nil}
}
