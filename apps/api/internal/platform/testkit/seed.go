package testkit

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Org is a small Orvane: ids of the people the platform tests need.
type Org struct {
	DeptExec, DeptTech, DeptOps, SiteDXB, SiteLUB, CatIT, CatTravel, ProjectAtlas string
	Nadia, Tom, Daniel, Omar, Priya, Mia, Leila, Sofia, Karim                     string
	PolicyVersion                                                                 int
}

func add(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		t.Fatalf("seed: %v\n%s", err, sql)
	}
	return id
}

func user(t testing.TB, pool *pgxpool.Pool, name, email, title string, mgr, dept, site string, roles ...string) string {
	t.Helper()
	if roles == nil {
		roles = []string{}
	}
	var m, d, s any
	if mgr != "" {
		m = mgr
	}
	if dept != "" {
		d = dept
	}
	if site != "" {
		s = site
	}
	return add(t, pool, `INSERT INTO users (display_name,email,title,manager_id,department_id,site_id,roles) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id::text`, name, email, title, m, d, s, roles)
}

// SeedOrg inserts sites, departments, categories, a project, policy v1 and the people.
func SeedOrg(t testing.TB, pool *pgxpool.Pool) Org {
	t.Helper()
	var o Org
	o.SiteDXB = add(t, pool, `INSERT INTO sites (code,name,country,currency,is_hq) VALUES ('DXB','Dubai HQ','AE','AED',true) RETURNING id::text`)
	o.SiteLUB = add(t, pool, `INSERT INTO sites (code,name,country,currency) VALUES ('LUB','Lubumbashi','CD','CDF') RETURNING id::text`)
	o.DeptExec = add(t, pool, `INSERT INTO departments (code,name) VALUES ('EXEC','Executive') RETURNING id::text`)
	o.DeptTech = add(t, pool, `INSERT INTO departments (code,name) VALUES ('TECH','Technology') RETURNING id::text`)
	o.DeptOps = add(t, pool, `INSERT INTO departments (code,name) VALUES ('OPS','Operations') RETURNING id::text`)
	o.CatIT = add(t, pool, `INSERT INTO categories (code,name,is_it,requires_tag) VALUES ('IT_SW','IT and Software',true,'project') RETURNING id::text`)
	o.CatTravel = add(t, pool, `INSERT INTO categories (code,name,requires_tag) VALUES ('TRAVEL','Travel','trip') RETURNING id::text`)
	Must(t, nil)
	Exec(t, pool, `INSERT INTO policies (version, config) VALUES (1, '{"coo_threshold_usd_minor":500000,"travel_threshold_usd_minor":1000000,"revision_tolerance_pct":10,"split_window_days":30,"reminder_hours":24,"escalation_hours":48,"hold_to_confirm_usd_minor":500000,"quote_required":true}')`)
	o.PolicyVersion = 1

	o.Nadia = user(t, pool, "Nadia Frost", "nadia.frost@orvane.example", "COO", "", o.DeptExec, o.SiteDXB, "coo", "manager", "dept_head")
	o.Tom = user(t, pool, "Tom Becker", "tom.becker@orvane.example", "Head of Finance", o.Nadia, o.DeptExec, o.SiteDXB, "finance", "dept_head", "manager")
	o.Daniel = user(t, pool, "Daniel Reyes", "daniel.reyes@orvane.example", "Technology Lead", o.Nadia, o.DeptTech, o.SiteDXB, "it_approver", "dept_head", "manager")
	o.Omar = user(t, pool, "Omar Haddad", "omar.haddad@orvane.example", "Chief of Staff", o.Nadia, o.DeptExec, o.SiteDXB, "manager")
	o.Priya = user(t, pool, "Priya Nair", "priya.nair@orvane.example", "Director of Operations", o.Nadia, o.DeptOps, o.SiteDXB, "manager", "dept_head")
	o.Mia = user(t, pool, "Mia Fontaine", "mia.fontaine@orvane.example", "Site Manager", o.Priya, o.DeptOps, o.SiteLUB, "manager")
	o.Leila = user(t, pool, "Leila Kabila", "leila.kabila@orvane.example", "Process Engineer", o.Mia, o.DeptOps, o.SiteLUB)
	o.Sofia = user(t, pool, "Sofia Marin", "sofia.marin@orvane.example", "Finance Analyst", o.Tom, o.DeptExec, o.SiteDXB, "finance")
	o.Karim = user(t, pool, "Karim Saleh", "karim.saleh@orvane.example", "Systems Administrator", o.Daniel, o.DeptTech, o.SiteDXB, "admin")
	Exec(t, pool, `UPDATE departments SET head_user_id=$1 WHERE id=$2`, o.Nadia, o.DeptExec)
	Exec(t, pool, `UPDATE departments SET head_user_id=$1 WHERE id=$2`, o.Daniel, o.DeptTech)
	Exec(t, pool, `UPDATE departments SET head_user_id=$1 WHERE id=$2`, o.Priya, o.DeptOps)
	o.ProjectAtlas = add(t, pool, `INSERT INTO projects (kind,code,name,department_id,budget_usd_minor) VALUES ('project','ATLAS','ATLAS Finance System',$1,25000000) RETURNING id::text`, o.DeptTech)
	return o
}

type Req struct {
	ID, RevisionID string
	Number         string
}

// NewRequest inserts a request with one revision. status is the request status.
func NewRequest(t testing.TB, pool *pgxpool.Pool, o Org, requester, category, status string, amountMinor int64, currency string, termMonths int, sensitive bool) Req {
	t.Helper()
	dept := o.DeptOps
	var r Req
	r.ID = add(t, pool, `INSERT INTO requests (requester_id, owner_id, department_id, site_id, category_id, project_id, status, sensitive, policy_version, submitted_at)
VALUES ($1,$1,$2,$3,$4,$5,$6,$7,1, now()) RETURNING id::text`, requester, dept, o.SiteLUB, category, o.ProjectAtlas, status, sensitive)
	r.RevisionID = add(t, pool, `INSERT INTO request_revisions (request_id, rev_no, title, vendor, amount_minor, currency, fx_rate, amount_usd_minor, term_months, total_usd_minor, no_quote_reason, created_by, content_hash)
VALUES ($1,1,'Kolwezi Starlink backhaul','Starlink',$2::bigint,$3,1,$2::bigint,$4::int,$2::bigint*$4::int,'test',$5,'hash') RETURNING id::text`, r.ID, amountMinor, currency, termMonths, requester)
	Exec(t, pool, `UPDATE requests SET current_revision_id=$1 WHERE id=$2`, r.RevisionID, r.ID)
	if err := pool.QueryRow(context.Background(), `SELECT number FROM requests WHERE id=$1`, r.ID).Scan(&r.Number); err != nil {
		t.Fatal(err)
	}
	return r
}

// AddStep adds an approval step; activatedAgo > 0 makes it pending and activated that long ago.
func AddStep(t testing.TB, pool *pgxpool.Pool, r Req, seq int, kind, approver, status string, activatedAt time.Time) string {
	t.Helper()
	var act any
	if !activatedAt.IsZero() {
		act = activatedAt
	}
	return add(t, pool, `INSERT INTO approval_steps (request_id, revision_id, seq, kind, approver_id, status, activated_at) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id::text`,
		r.ID, r.RevisionID, seq, kind, approver, status, act)
}

func Count(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(fmt.Errorf("%w: %s", err, sql))
	}
	return n
}
