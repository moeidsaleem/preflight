package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/moeidsaleem/preflight/apps/api/internal/ai"
	"github.com/moeidsaleem/preflight/apps/api/internal/app"
)

func (s *Server) health(r fiber.Router) {
	r.Get("/livez", func(c fiber.Ctx) error { return c.JSON(fiber.Map{"status": "ok"}) })
	r.Get("/readyz", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
		defer cancel()
		checks := fiber.Map{}
		ok := true
		if err := s.Pool.Ping(ctx); err != nil {
			checks["database"], ok = "down", false
		} else {
			checks["database"] = "ok"
		}
		if s.Ready != nil {
			if err := s.Ready(ctx); err != nil {
				checks["bus"], ok = "down", false
			} else {
				checks["bus"] = "ok"
			}
		}
		if !s.Auth.Ready() {
			checks["sign_in"] = "waiting for the identity provider"
		}
		if !ok {
			return c.Status(503).JSON(fiber.Map{"status": "not_ready", "checks": checks})
		}
		return c.JSON(fiber.Map{"status": "ready", "checks": checks})
	})
	r.Get("/version", func(c fiber.Ctx) error { return c.JSON(s.Build) })
}

// ----- me and directory -----

type meOut struct {
	User          app.UserDTO      `json:"user"`
	Roles         []string         `json:"roles"`
	DelegationsIn []app.Delegation `json:"delegations_in"`
	Unread        int              `json:"unread_notifications"`
	Pending       int              `json:"pending_count"`
	Policy        any              `json:"policy"`
	PendingAcks   int              `json:"pending_acknowledgements"`
}

func (s *Server) getMe(c fiber.Ctx) error {
	u := me(c)
	ctx := c.Context()
	dto, err := s.App.UserDTOByID(ctx, u.ID)
	if err != nil {
		return err
	}
	acting, err := s.App.ActingFor(ctx, u)
	if err != nil {
		return err
	}
	roles := append([]string{}, u.Roles...)
	if len(acting) > 0 {
		snap, _ := s.App.Snapshot(ctx)
		for _, d := range acting {
			for _, r := range snap.Users[d.Delegator.ID].Roles {
				if r != "requester" && !contains(roles, r) {
					roles = append(roles, r)
				}
			}
		}
	}
	out := meOut{User: dto, Roles: roles, DelegationsIn: acting}
	if out.DelegationsIn == nil {
		out.DelegationsIn = []app.Delegation{}
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE recipient_id=$1 AND channel='inapp' AND read_at IS NULL`, u.ID).Scan(&out.Unread); err != nil {
		out.Unread = 0
	}
	brief, err := s.App.MorningBrief(ctx, u)
	if err != nil {
		return err
	}
	out.Pending = brief.Counts.WaitingForMe
	pol, err := s.App.ListPolicies(ctx)
	if err == nil {
		for _, p := range pol {
			if p.Active {
				out.Policy = p.Config
				break
			}
		}
	}
	if u.Has("finance") {
		_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM requests r JOIN request_revisions v ON v.id=r.current_revision_id WHERE r.status='revision_pending' AND v.status='pending_ack'`).Scan(&out.PendingAcks)
	}
	return c.JSON(out)
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func (s *Server) listUsers(c fiber.Ctx) error {
	out, err := s.App.ListUsers(c.Context(), c.Query("q"), c.Query("role"), queryBoolPtr(c, "active"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

type demoPerson struct {
	ID           string   `json:"id"`
	Email        string   `json:"email"`
	DisplayName  string   `json:"display_name"`
	Title        string   `json:"title"`
	Roles        []string `json:"roles"`
	Story        string   `json:"story"`
	PasswordHint string   `json:"password_hint"`
	LoginURL     string   `json:"login_url"`
	Handle       string   `json:"handle"`
	Site         string   `json:"site,omitempty"`
}

var demoStories = map[string]string{
	"nadia.frost":     "COO. Approves the big ones. Priya reports to her, so she is never asked twice. Omar covers while she is away.",
	"tom.becker":      "Head of Finance. Sees everything approved, invoiced and paid. Acknowledges small revisions, records payment.",
	"daniel.reyes":    "Technology Lead and the IT approver. Every IT request passes him, whatever the amount.",
	"omar.haddad":     "Chief of Staff. On Nadia's cover list: decides on her behalf while she is away.",
	"priya.nair":      "Director of Operations, reports to the COO. Raise a large request and watch one approval cover both steps.",
	"leila.haddad":    "Site administrator in Lubumbashi, pays in Congolese francs. Raise an IT request with a quote.",
	"lucas.mbeki":     "Process engineer in Lubumbashi. A plain requester: raise, track, revise after approval.",
	"hassan.idris":    "Commodity trader in Dubai. Try a trip with colleagues, or split a purchase to see it flagged.",
	"emmanuel.kabila": "Site manager in Lubumbashi. First approver for Leila and Lucas; approve on the phone.",
	"amara.okafor":    "Site manager in Kolwezi. Raise a large trip or a plant purchase and watch it climb to the COO.",
	"sofia.marin":     "Finance analyst. Records invoices and payments; cannot pay a request she raised herself.",
	"joseph.mwangi":   "Country lead, Kenya, and head of Trading. Approves the traders; owns the Mining Indaba trip.",
	"grace.kimaro":    "Logistics coordinator in Dar es Salaam, pays in shillings. Raise freight and see the rate locked in dollars.",
	"mia.fontaine":    "Compliance officer, head of Legal and Compliance. A second head of department to check what each head can see.",
	"fatima.alzaabi":  "Head of People. Raise a sensitive request and see who cannot read it.",
	"karim.saleh":     "Administrator. Policy versions, categories, people and roles, dead letters, cover list.",
	"elena.petrova":   "Internal auditor. Search the audit log, verify the hash chain, export the CSV.",
}

var demoOrder = []string{"nadia.frost", "tom.becker", "daniel.reyes", "omar.haddad", "priya.nair", "leila.haddad", "lucas.mbeki", "emmanuel.kabila", "amara.okafor", "hassan.idris", "grace.kimaro", "joseph.mwangi", "fatima.alzaabi", "mia.fontaine", "sofia.marin", "karim.saleh", "elena.petrova"}

func (s *Server) demoPeople(c fiber.Ctx) error {
	if !s.Cfg.DemoMode {
		return fiber.NewError(404, "Demo mode is off")
	}
	all, err := s.App.ListUsers(c.Context(), "", "", nil)
	if err != nil {
		return err
	}
	byHandle := map[string]app.UserDTO{}
	for _, u := range all {
		byHandle[u.Handle] = u
	}
	out := []demoPerson{}
	for _, h := range demoOrder {
		u, ok := byHandle[h]
		if !ok {
			continue
		}
		site := ""
		if u.SiteName != nil {
			site = *u.SiteName
		}
		out = append(out, demoPerson{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Title: u.Title, Roles: u.Roles, Story: demoStories[h], PasswordHint: "preflight",
			LoginURL: "/auth/login?login_hint=" + u.Email, Handle: h, Site: site})
	}
	return c.JSON(out)
}

func (s *Server) listSites(c fiber.Ctx) error {
	out, err := s.App.ListSites(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) listFx(c fiber.Ctx) error {
	out, err := s.App.ListFxRates(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) putFx(c fiber.Ctx) error {
	var in app.FxRate
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	out, err := s.App.PutFxRate(c.Context(), me(c), in)
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) listCategories(c fiber.Ctx) error {
	out, err := s.App.ListCategories(c.Context(), me(c).Has("admin") && c.Query("include_inactive") == "true")
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) replaceCategories(c fiber.Ctx) error {
	var in []app.Category
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	out, err := s.App.ReplaceCategories(c.Context(), me(c), in)
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) listProjects(c fiber.Ctx) error {
	out, err := s.App.ListProjects(c.Context(), me(c), c.Query("kind"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) createProject(c fiber.Ctx) error {
	var in app.ProjectInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	out, err := s.App.CreateProject(c.Context(), me(c), in)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(out)
}

func (s *Server) getProject(c fiber.Ctx) error {
	out, err := s.App.GetProject(c.Context(), me(c), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

// ----- requests -----

func (s *Server) listRequests(c fiber.Ctx) error {
	f := app.ListFilter{Scope: c.Query("scope"), Statuses: queryMulti(c, "status"), CategoryID: c.Query("category"), ProjectID: c.Query("project"), DepartmentID: c.Query("department"),
		SiteID: c.Query("site"), RequesterID: c.Query("requester"), Q: c.Query("q"), After: c.Query("after"), Limit: queryInt(c, "limit", 50)}
	if v := c.Query("min_usd"); v != "" {
		n := int64(queryInt(c, "min_usd", 0))
		f.MinUSD = &n
	}
	if v := c.Query("max_usd"); v != "" {
		n := int64(queryInt(c, "max_usd", 0))
		f.MaxUSD = &n
	}
	f.SplitOnly = c.Query("split_flag") == "true"
	f.AfterFact = c.Query("after_the_fact") == "true"
	out, err := s.App.ListRequests(c.Context(), me(c), f)
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) createRequest(c fiber.Ctx) error {
	var in app.RequestInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	d, err := s.App.CreateRequest(c.Context(), me(c), in)
	if err != nil {
		return err
	}
	return sendDetail(c, d, 201)
}

func (s *Server) getRequest(c fiber.Ctx) error {
	d, err := s.App.GetRequest(c.Context(), me(c), c.Params("id"))
	if err != nil {
		return err
	}
	return sendDetail(c, d, 200)
}

func (s *Server) updateRequest(c fiber.Ctx) error {
	v, err := ifMatch(c)
	if err != nil {
		return err
	}
	var in app.RequestInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	d, err := s.App.UpdateRequest(c.Context(), me(c), c.Params("id"), v, in)
	if err != nil {
		return err
	}
	return sendDetail(c, d, 200)
}

func (s *Server) previewRoute(c fiber.Ctx) error {
	out, err := s.App.PreviewRoute(c.Context(), me(c), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

type reasonBody struct {
	Reason string `json:"reason"`
}

func (s *Server) command(c fiber.Ctx, fn func(ctx context.Context, u app.User, id string, v int) (app.RequestDetail, error)) error {
	v, err := ifMatch(c)
	if err != nil {
		return err
	}
	d, err := fn(c.Context(), me(c), c.Params("id"), v)
	if err != nil {
		return err
	}
	return sendDetail(c, d, 200)
}

func (s *Server) submit(c fiber.Ctx) error {
	return s.command(c, s.App.Submit)
}

func (s *Server) withdraw(c fiber.Ctx) error {
	var b reasonBody
	if err := decode(c, &b); err != nil {
		return err
	}
	return s.command(c, func(ctx context.Context, u app.User, id string, v int) (app.RequestDetail, error) {
		return s.App.Withdraw(ctx, u, id, v, b.Reason)
	})
}

func (s *Server) cancel(c fiber.Ctx) error {
	var b reasonBody
	if err := decode(c, &b); err != nil {
		return err
	}
	return s.command(c, func(ctx context.Context, u app.User, id string, v int) (app.RequestDetail, error) {
		return s.App.Cancel(ctx, u, id, v, b.Reason)
	})
}

func (s *Server) closeRequest(c fiber.Ctx) error { return s.command(c, s.App.Close) }

func (s *Server) clone(c fiber.Ctx) error {
	d, err := s.App.Clone(c.Context(), me(c), c.Params("id"))
	if err != nil {
		return err
	}
	return sendDetail(c, d, 201)
}

func (s *Server) revise(c fiber.Ctx) error {
	var in app.RevisionInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	return s.command(c, func(ctx context.Context, u app.User, id string, v int) (app.RequestDetail, error) {
		return s.App.Revise(ctx, u, id, v, in)
	})
}

func (s *Server) withdrawRevision(c fiber.Ctx) error { return s.command(c, s.App.WithdrawRevision) }

func (s *Server) diff(c fiber.Ctx) error {
	out, err := s.App.DiffRevisions(c.Context(), me(c), c.Params("id"), queryInt(c, "from", 1), queryInt(c, "to", 2))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) addComment(c fiber.Ctx) error {
	var in struct {
		Body string `json:"body"`
	}
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	out, err := s.App.AddComment(c.Context(), me(c), c.Params("id"), in.Body)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(out)
}

func (s *Server) readUpload(c fiber.Ctx) (string, []byte, error) {
	fh, err := c.FormFile("file")
	if err != nil {
		return "", nil, &app.Problem{Status: 400, Code: "file_required", Title: "Choose a file to upload"}
	}
	if fh.Size > app.MaxUploadBytes {
		return "", nil, &app.Problem{Status: 413, Code: "file_too_large", Title: "File too large", Detail: "Files can be up to 10 MB."}
	}
	f, err := fh.Open()
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	buf := make([]byte, 0, fh.Size)
	b := make([]byte, 32<<10)
	for {
		n, err := f.Read(b)
		buf = append(buf, b[:n]...)
		if err != nil {
			break
		}
	}
	return fh.Filename, buf, nil
}

func (s *Server) uploadAttachment(c fiber.Ctx) error {
	name, data, err := s.readUpload(c)
	if err != nil {
		return err
	}
	kind := c.FormValue("kind")
	if kind == "" {
		kind = "quote"
	}
	out, err := s.App.SaveAttachment(c.Context(), me(c), c.Params("id"), kind, name, data)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(out)
}

func (s *Server) getAttachment(c fiber.Ctx) error {
	out, err := s.App.GetAttachment(c.Context(), me(c), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) downloadAttachment(c fiber.Ctx) error {
	name, ct, data, err := s.App.AttachmentFile(c.Context(), me(c), c.Params("id"))
	if err != nil {
		return err
	}
	c.Set("Content-Type", ct)
	c.Set("Content-Disposition", `inline; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	return c.Send(data)
}

func (s *Server) extract(c fiber.Ctx) error {
	name, data, err := s.readUpload(c)
	if err != nil {
		return err
	}
	raw, err := s.App.ExtractOnly(c.Context(), me(c), name, data)
	if err != nil {
		if err == ai.ErrDisabled {
			return &app.Problem{Status: 503, Code: "ai_disabled", Title: "Reading is switched off"}
		}
		return err
	}
	c.Set("Content-Type", "application/json")
	return c.Send(raw)
}

// ----- approvals -----

func (s *Server) listApprovals(c fiber.Ctx) error {
	out, err := s.App.ListApprovals(c.Context(), me(c), c.Query("state", "waiting_for_me"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) getApproval(c fiber.Ctx) error {
	out, err := s.App.GetApprovalCard(c.Context(), me(c), c.Params("stepId"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) approve(c fiber.Ctx) error {
	v, err := ifMatch(c)
	if err != nil {
		return err
	}
	var in app.ApproveInput
	if err := decode(c, &in); err != nil {
		return err
	}
	d, err := s.App.Approve(c.Context(), me(c), c.Params("stepId"), v, in)
	if err != nil {
		return err
	}
	return sendDetail(c, d, 200)
}

func (s *Server) reject(c fiber.Ctx) error {
	v, err := ifMatch(c)
	if err != nil {
		return err
	}
	var in app.RejectInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	d, err := s.App.Reject(c.Context(), me(c), c.Params("stepId"), v, in)
	if err != nil {
		return err
	}
	return sendDetail(c, d, 200)
}

func (s *Server) openStep(c fiber.Ctx) error {
	d, err := s.App.OpenStep(c.Context(), me(c), c.Params("stepId"))
	if err != nil {
		return err
	}
	return sendDetail(c, d, 200)
}

func (s *Server) resolveLink(c fiber.Ctx) error {
	out, err := s.App.ResolveActionLink(c.Context(), me(c), c.Params("token"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

// ----- delegation -----

func (s *Server) listDelegations(c fiber.Ctx) error {
	out, err := s.App.ListDelegations(c.Context(), me(c))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) createDelegation(c fiber.Ctx) error {
	var in app.DelegationInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	out, err := s.App.CreateDelegation(c.Context(), me(c), in)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(out)
}

func (s *Server) revokeDelegation(c fiber.Ctx) error {
	if err := s.App.RevokeDelegation(c.Context(), me(c), c.Params("id")); err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (s *Server) delegationCandidates(c fiber.Ctx) error {
	who := me(c).ID
	if id := c.Query("for"); id != "" && me(c).Has("admin") {
		who = id
	}
	out, err := s.App.CandidatesFor(c.Context(), who)
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) listAllowed(c fiber.Ctx) error {
	out, err := s.App.ListDelegationAllowed(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) replaceAllowed(c fiber.Ctx) error {
	var in []app.AllowedPair
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	if err := s.App.ReplaceDelegationAllowed(c.Context(), me(c), in); err != nil {
		return err
	}
	return c.SendStatus(204)
}

// ----- finance -----

func (s *Server) financeQueue(c fiber.Ctx) error {
	out, err := s.App.FinanceQueue(c.Context(), me(c), c.Query("stage"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) acknowledge(c fiber.Ctx) error { return s.command(c, s.App.Acknowledge) }

func (s *Server) recordInvoice(c fiber.Ctx) error {
	var in app.InvoiceInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	return s.command(c, func(ctx context.Context, u app.User, id string, v int) (app.RequestDetail, error) {
		return s.App.RecordInvoice(ctx, u, id, v, in)
	})
}

func (s *Server) markPaid(c fiber.Ctx) error {
	var in app.PaymentInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	return s.command(c, func(ctx context.Context, u app.User, id string, v int) (app.RequestDetail, error) {
		return s.App.MarkPaid(ctx, u, id, v, in)
	})
}

func (s *Server) uploadInvoice(c fiber.Ctx) error {
	name, data, err := s.readUpload(c)
	if err != nil {
		return err
	}
	out, err := s.App.UploadInvoice(c.Context(), me(c), name, data)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(out)
}

func (s *Server) decideMatch(c fiber.Ctx) error {
	var in struct {
		Decision string `json:"decision"`
	}
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	d, err := s.App.DecideInvoiceMatch(c.Context(), me(c), c.Params("attachmentId"), c.Params("requestId"), in.Decision)
	if err != nil {
		return err
	}
	return sendDetail(c, d, 200)
}

// ----- dashboard -----

func (s *Server) dashboardSummary(c fiber.Ctx) error {
	var from, to *time.Time
	if v := c.Query("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			from = &t
		}
	}
	if v := c.Query("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			to = &t
		}
	}
	out, err := s.App.DashboardSummary(c.Context(), me(c), from, to, c.Query("group_by", "department"))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) brief(c fiber.Ctx) error {
	out, err := s.App.MorningBrief(c.Context(), me(c))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) spendMap(c fiber.Ctx) error {
	out, err := s.App.SpendMap(c.Context(), me(c))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

// ----- audit -----

func auditFilter(c fiber.Ctx) app.AuditFilter {
	f := app.AuditFilter{RequestID: c.Query("request_id"), ActorID: c.Query("actor_id"), Action: c.Query("action"), Q: c.Query("q")}
	if t, err := time.Parse(time.RFC3339, c.Query("from")); err == nil {
		f.From = &t
	}
	if t, err := time.Parse(time.RFC3339, c.Query("to")); err == nil {
		f.To = &t
	}
	f.After = int64(queryInt(c, "after", 0))
	f.Limit = queryInt(c, "limit", 100)
	return f
}

func (s *Server) searchAudit(c fiber.Ctx) error {
	out, err := s.App.SearchAudit(c.Context(), me(c), auditFilter(c))
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) verifyAudit(c fiber.Ctx) error {
	u := me(c)
	if !(u.Has("finance") || u.Has("coo") || u.Has("admin") || u.Has("auditor")) {
		return app.Forbidden("The audit log is for Finance, the COO, administrators and auditors")
	}
	out, err := s.App.VerifyAudit(c.Context())
	if err != nil {
		return err
	}
	if out.OK {
		chainOK.Store(1)
	} else {
		chainOK.Store(0)
	}
	return c.JSON(out)
}

func (s *Server) exportAudit(c fiber.Ctx) error {
	rows, err := s.App.ExportAuditCSV(c.Context(), me(c), auditFilter(c))
	if err != nil {
		return err
	}
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="preflight-audit-`+time.Now().UTC().Format("2006-01-02")+`.csv"`)
	return c.Send(csvBytes(rows))
}

// ----- admin -----

func (s *Server) listPolicies(c fiber.Ctx) error {
	out, err := s.App.ListPolicies(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) createPolicy(c fiber.Ctx) error {
	var in app.PolicyInput
	if err := decodeRequired(c, &in); err != nil {
		return err
	}
	out, err := s.App.CreatePolicyVersion(c.Context(), me(c), in)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(out)
}

func (s *Server) patchUser(c fiber.Ctx) error {
	var raw map[string]json.RawMessage
	if err := decodeRequired(c, &raw); err != nil {
		return err
	}
	var patch app.UserPatch
	b, _ := json.Marshal(raw)
	if err := json.Unmarshal(b, &patch); err != nil {
		return &app.Problem{Status: 400, Code: "bad_json", Title: "That is not valid JSON", Detail: err.Error()}
	}
	out, err := s.App.UpdateUser(c.Context(), me(c), c.Params("id"), patch, raw)
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) runJobs(c fiber.Ctx) error {
	if s.RunJobs == nil {
		return c.JSON(fiber.Map{"reminders": 0, "escalations": 0, "renewals": 0, "note": "jobs are not wired in this process"})
	}
	out, err := s.RunJobs(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(out)
}

func (s *Server) demoTamper(c fiber.Ctx) error {
	seq, err := s.App.DemoTamper(c.Context(), me(c))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"tampered_seq": seq, "note": "Run the verification: it now fails at this entry."})
}

func (s *Server) demoUntamper(c fiber.Ctx) error {
	if err := s.App.DemoUntamper(c.Context(), me(c)); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"restored": true})
}
