// Package seed builds Orvane Group: the directory, reference data, policy v1 and a believable history of requests.
// The history is written through the same commands as the API, so the audit chain and the outbox are real.
package seed

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Site struct {
	Code, Name, Country, Currency string
	Lat, Lon                      float64
	HQ                            bool
	TZ                            string
}

var Sites = []Site{
	{"DXB", "Dubai HQ", "United Arab Emirates", "AED", 25.07, 55.14, true, "Asia/Dubai"},
	{"LUB", "Lubumbashi", "DR Congo", "CDF", -11.66, 27.48, false, "Africa/Lubumbashi"},
	{"KWZ", "Kolwezi", "DR Congo", "CDF", -10.71, 25.47, false, "Africa/Lubumbashi"},
	{"DAR", "Dar es Salaam", "Tanzania", "TZS", -6.79, 39.21, false, "Africa/Dar_es_Salaam"},
	{"NBO", "Nairobi", "Kenya", "KES", -1.29, 36.82, false, "Africa/Nairobi"},
	{"JNB", "Johannesburg", "South Africa", "ZAR", -26.20, 28.05, false, "Africa/Johannesburg"},
	{"KIN", "Kinshasa", "DR Congo", "CDF", -4.44, 15.27, false, "Africa/Kinshasa"},
}

var Departments = [][2]string{
	{"EXEC", "Executive"}, {"FIN", "Finance"}, {"TECH", "Technology"}, {"OPS", "Operations"},
	{"TRD", "Trading"}, {"PPL", "People"}, {"LEG", "Legal and Compliance"},
}

// FX is USD per one unit, as of the seed date. Illustrative.
var FX = map[string]string{"USD": "1", "AED": "0.2723", "CDF": "0.00035", "TZS": "0.00039", "KES": "0.00775", "ZAR": "0.0560"}

type Category struct {
	Code, Name string
	IT         bool
	Tag        string
}

// Placeholder list: Tom sends the real one; an administrator can replace it.
var Categories = []Category{
	{"IT_SW", "IT and Software", true, "project"},
	{"IT_HW", "IT Hardware", true, ""},
	{"TRAVEL", "Travel", false, "trip"},
	{"PRO", "Professional Services", false, ""},
	{"SITE_EQ", "Site Equipment", false, ""},
	{"LOGI", "Logistics and Freight", false, ""},
	{"TRAIN", "Training", false, ""},
	{"FAC", "Facilities", false, ""},
	{"MKT", "Marketing and Events", false, ""},
	{"OTHER", "Other", false, ""},
}

type Person struct {
	First, Last, Title, Dept, Site, Manager string // manager is a handle
	Roles                                   []string
}

func (p Person) Handle() string {
	return strings.ToLower(p.First) + "." + strings.ToLower(strings.ReplaceAll(p.Last, " ", ""))
}

func (p Person) Email() string { return p.Handle() + "@orvane.example" }
func (p Person) Name() string  { return p.First + " " + p.Last }

func r(rs ...string) []string { return append([]string{"requester"}, rs...) }

// Named people (docs/SEED.md). Managers must appear before their reports.
var Named = []Person{
	{"Nadia", "Frost", "Chief Operating Officer", "EXEC", "DXB", "", r("coo", "manager", "dept_head")},
	{"Omar", "Haddad", "Chief of Staff", "EXEC", "DXB", "nadia.frost", r("manager")},
	{"Tom", "Becker", "Head of Finance", "FIN", "DXB", "nadia.frost", r("finance", "dept_head", "manager")},
	{"Daniel", "Reyes", "Technology Lead", "TECH", "DXB", "nadia.frost", r("it_approver", "dept_head", "manager")},
	{"Priya", "Nair", "Director of Operations", "OPS", "DXB", "nadia.frost", r("manager", "dept_head")},
	{"Fatima", "Al Zaabi", "Head of People", "PPL", "DXB", "nadia.frost", r("manager", "dept_head")},
	{"Joseph", "Mwangi", "Country Lead, Kenya", "TRD", "NBO", "nadia.frost", r("manager", "dept_head")},
	{"Mia", "Fontaine", "Compliance Officer", "LEG", "DXB", "nadia.frost", r("manager", "dept_head")},
	{"Elena", "Petrova", "Internal Auditor", "LEG", "DXB", "nadia.frost", r("auditor")},
	{"Sofia", "Marin", "Finance Analyst", "FIN", "DXB", "tom.becker", r("finance")},
	{"Layla", "Hussain", "Accounts Payable Lead", "FIN", "DXB", "tom.becker", r("finance")},
	{"Karim", "Saleh", "Systems Administrator", "TECH", "DXB", "daniel.reyes", r("admin")},
	{"Dev", "Kapoor", "Software Engineer", "TECH", "DXB", "daniel.reyes", r()},
	{"Mei", "Tanaka", "Network Engineer", "TECH", "DXB", "daniel.reyes", r()},
	{"Sam", "Okafor", "Service Desk Analyst", "TECH", "DXB", "daniel.reyes", r()},
	{"Emmanuel", "Kabila", "Site Manager, Lubumbashi", "OPS", "LUB", "priya.nair", r("manager")},
	{"Amara", "Okafor", "Site Manager, Kolwezi", "OPS", "KWZ", "priya.nair", r("manager")},
	{"Leila", "Haddad", "Site Administrator", "OPS", "LUB", "emmanuel.kabila", r()},
	{"Lucas", "Mbeki", "Process Engineer", "OPS", "LUB", "emmanuel.kabila", r()},
	{"Chantal", "Mukendi", "Metallurgist", "OPS", "KWZ", "amara.okafor", r()},
	{"Grace", "Kimaro", "Logistics Coordinator", "OPS", "DAR", "priya.nair", r()},
	{"Baraka", "Mushi", "Dispatch Supervisor", "OPS", "DAR", "grace.kimaro", r()},
	{"Thandi", "Nkosi", "Safety Officer", "OPS", "JNB", "priya.nair", r()},
	{"Hassan", "Idris", "Commodity Trader", "TRD", "DXB", "joseph.mwangi", r()},
	{"Wanjiru", "Kamau", "Trade Analyst", "TRD", "NBO", "joseph.mwangi", r()},
	{"Zainab", "Ali", "Commodity Trader", "TRD", "DXB", "joseph.mwangi", r()},
	{"Noor", "Siddiqui", "HR Partner", "PPL", "DXB", "fatima.alzaabi", r()},
	{"Patrick", "Ilunga", "People Coordinator", "PPL", "LUB", "fatima.alzaabi", r()},
}

var firstNames = []string{"Aisha", "Benjamin", "Chidi", "Dalia", "Eliud", "Farah", "Gideon", "Hana", "Isaac", "Jamila", "Kofi", "Lina", "Moses", "Nasra", "Oscar", "Paula", "Rashid", "Salma", "Tariq", "Uche", "Vivian", "Wael", "Yara", "Zola", "Andre", "Bakari", "Celine", "Deo", "Esther", "Faisal", "Gaby", "Hamza"}
var lastNames = []string{"Kasongo", "Nyerere", "Banda", "Khalil", "Otieno", "Mwamba", "Rahman", "Dlamini", "Tshisekedi", "Haddad", "Mensah", "Njoroge", "Kapenda", "Yusuf", "Sebastian", "Kilonzo", "Abdi", "Mutombo", "Chirwa", "Farouk"}

// generated returns deterministic extra staff so the directory reaches about 120 people.
func generated(n int) []Person {
	type slot struct{ dept, site, mgr, title string }
	slots := []slot{
		{"OPS", "LUB", "emmanuel.kabila", "Plant Operator"}, {"OPS", "LUB", "emmanuel.kabila", "Maintenance Technician"},
		{"OPS", "KWZ", "amara.okafor", "Plant Operator"}, {"OPS", "KWZ", "amara.okafor", "Geologist"}, {"OPS", "DAR", "grace.kimaro", "Port Agent"},
		{"OPS", "JNB", "thandi.nkosi", "Procurement Officer"}, {"TRD", "DXB", "joseph.mwangi", "Trader"}, {"TRD", "NBO", "joseph.mwangi", "Trade Analyst"},
		{"FIN", "DXB", "tom.becker", "Accountant"}, {"TECH", "DXB", "daniel.reyes", "Support Engineer"}, {"PPL", "DXB", "fatima.alzaabi", "Recruiter"},
		{"LEG", "DXB", "mia.fontaine", "Legal Counsel"}, {"OPS", "KIN", "priya.nair", "Customs Liaison"},
	}
	var out []Person
	seen := map[string]bool{}
	for _, p := range Named {
		seen[p.Handle()] = true
	}
	for i := 0; len(out) < n && i < n*4; i++ {
		s := slots[i%len(slots)]
		first, last := firstNames[(i*7)%len(firstNames)], lastNames[(i*11+i/len(firstNames))%len(lastNames)]
		p := Person{First: first, Last: last, Title: s.title, Dept: s.dept, Site: s.site, Manager: s.mgr, Roles: r()}
		if seen[p.Handle()] {
			continue
		}
		seen[p.Handle()] = true
		out = append(out, p)
	}
	return out
}

// Base writes reference data, people, policy v1, FX rates and the delegation allowlist. Idempotent only on an empty database.
func Base(ctx context.Context, tx pgx.Tx, asOf string, extra int) (map[string]string, error) {
	ids := map[string]string{}
	siteID := map[string]string{}
	for _, s := range Sites {
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO sites (code, name, country, currency, timezone, lat, lon, is_hq) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id::text`,
			s.Code, s.Name, s.Country, s.Currency, s.TZ, s.Lat, s.Lon, s.HQ).Scan(&id); err != nil {
			return nil, err
		}
		siteID[s.Code] = id
	}
	deptID := map[string]string{}
	for _, d := range Departments {
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO departments (code, name) VALUES ($1,$2) RETURNING id::text`, d[0], d[1]).Scan(&id); err != nil {
			return nil, err
		}
		deptID[d[0]] = id
	}
	everyone := append(append([]Person{}, Named...), generated(extra)...)
	for _, p := range everyone {
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO users (email, display_name, title, department_id, site_id, roles, external_id) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id::text`,
			p.Email(), p.Name(), p.Title, deptID[p.Dept], siteID[p.Site], p.Roles, "ext-"+p.Handle()).Scan(&id); err != nil {
			return nil, fmt.Errorf("user %s: %w", p.Handle(), err)
		}
		ids[p.Handle()] = id
	}
	for _, p := range everyone {
		if p.Manager == "" {
			continue
		}
		m, ok := ids[p.Manager]
		if !ok {
			return nil, fmt.Errorf("manager %s of %s not found", p.Manager, p.Handle())
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET manager_id=$2 WHERE id=$1`, ids[p.Handle()], m); err != nil {
			return nil, err
		}
	}
	heads := map[string]string{"EXEC": "nadia.frost", "FIN": "tom.becker", "TECH": "daniel.reyes", "OPS": "priya.nair", "TRD": "joseph.mwangi", "PPL": "fatima.alzaabi", "LEG": "mia.fontaine"}
	for d, h := range heads {
		if _, err := tx.Exec(ctx, `UPDATE departments SET head_user_id=$2 WHERE id=$1`, deptID[d], ids[h]); err != nil {
			return nil, err
		}
	}
	for i, c := range Categories {
		if _, err := tx.Exec(ctx, `INSERT INTO categories (code, name, is_it, requires_tag, sort) VALUES ($1,$2,$3,NULLIF($4,''),$5)`, c.Code, c.Name, c.IT, c.Tag, i); err != nil {
			return nil, err
		}
	}
	for cur, rate := range FX {
		if cur == "USD" {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fx_rates (currency, usd_per_unit, as_of) VALUES ($1,$2::numeric,$3::date)`, cur, rate, asOf); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO policies (version, effective_from, note, config) VALUES (1, $1::date - 90, 'Draft authority matrix as read out on the call: COO from 5,000 USD, travel from 10,000 USD', $2::jsonb)`,
		asOf, `{"coo_threshold_usd_minor":500000,"travel_threshold_usd_minor":1000000,"revision_tolerance_pct":10,"split_window_days":30,"reminder_hours":24,"escalation_hours":48,"hold_to_confirm_usd_minor":500000,"quote_required":true}`); err != nil {
		return nil, err
	}
	allowed := [][2]string{{"nadia.frost", "omar.haddad"}, {"nadia.frost", "priya.nair"}, {"tom.becker", "sofia.marin"}, {"daniel.reyes", "mei.tanaka"}, {"priya.nair", "emmanuel.kabila"}, {"joseph.mwangi", "hassan.idris"}}
	for _, p := range allowed {
		if _, err := tx.Exec(ctx, `INSERT INTO delegation_allowed (delegator_id, delegate_id) VALUES ($1,$2)`, ids[p[0]], ids[p[1]]); err != nil {
			return nil, err
		}
	}
	type proj struct {
		kind, code, name, owner, dept, site string
		budget                              int64
	}
	projs := []proj{
		{"project", "ATLAS", "Atlas Finance System", "daniel.reyes", "TECH", "DXB", 25_000_000},
		{"project", "KOLWEZI-NET", "Kolwezi Plant Connectivity", "daniel.reyes", "TECH", "KWZ", 9_000_000},
		{"project", "LUB-TAILINGS", "Lubumbashi Tailings Reprocessing Study", "priya.nair", "OPS", "LUB", 40_000_000},
		{"project", "PEOPLE-HRIS", "People HRIS Replacement", "fatima.alzaabi", "PPL", "DXB", 6_000_000},
		{"trip", "INDABA-27", "Mining Indaba, Cape Town", "joseph.mwangi", "TRD", "JNB", 1_800_000},
		{"trip", "KWZ-VISIT-Q1", "Kolwezi Site Visit Q1", "amara.okafor", "OPS", "KWZ", 900_000},
		{"trip", "NBO-MISSION", "Dubai to Nairobi Trading Mission", "hassan.idris", "TRD", "NBO", 1_200_000},
	}
	for _, p := range projs {
		if _, err := tx.Exec(ctx, `INSERT INTO projects (kind, code, name, owner_id, department_id, site_id, budget_usd_minor, starts_on, ends_on) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::date - 30,$8::date + 180)`,
			p.kind, p.code, p.name, ids[p.owner], deptID[p.dept], siteID[p.site], p.budget, asOf); err != nil {
			return nil, err
		}
	}
	return ids, nil
}
