package httpapi

import (
	"github.com/gofiber/fiber/v3"
)

// Routes mounts the contract. api is the /api/v1 group; root carries the unversioned auth and health routes.
func (s *Server) Routes(root fiber.Router) fiber.Router {
	if err := s.initMetrics(); err != nil {
		s.Log.Warn("metrics unavailable", "err", err)
	}
	root.Use(s.requestID, s.tracing)

	s.health(root)
	s.health(root.Group("/api/v1"))

	root.Get("/auth/login", s.login)
	root.Get("/auth/callback", s.callback)
	root.All("/auth/logout", s.logout)
	api := root.Group("/api/v1")
	api.Get("/auth/login", s.login)
	api.Get("/auth/callback", s.callback)
	api.All("/auth/logout", s.logout)
	api.Get("/demo/people", s.demoPeople)

	p := root.Group("/api/v1", s.require, s.idempotent)
	admin := s.requireRole("admin")

	p.Get("/me", s.getMe)
	p.Get("/users", s.listUsers)
	p.Get("/sites", s.listSites)
	p.Get("/fx-rates", s.listFx)
	p.Put("/fx-rates", s.putFx)
	p.Get("/categories", s.listCategories)
	p.Put("/categories", s.replaceCategories)
	p.Get("/projects", s.listProjects)
	p.Post("/projects", s.createProject)
	p.Get("/projects/:id", s.getProject)

	p.Get("/requests", s.listRequests)
	p.Post("/requests", s.createRequest)
	p.Get("/requests/:id", s.getRequest)
	p.Patch("/requests/:id", s.updateRequest)
	p.Post("/requests/:id/preview-route", s.previewRoute)
	p.Post("/requests/:id/submit", s.submit)
	p.Post("/requests/:id/withdraw", s.withdraw)
	p.Post("/requests/:id/cancel", s.cancel)
	p.Post("/requests/:id/clone", s.clone)
	p.Post("/requests/:id/close", s.closeRequest)
	p.Post("/requests/:id/revisions", s.revise)
	p.Get("/requests/:id/revisions/diff", s.diff)
	p.Post("/requests/:id/revisions/withdraw", s.withdrawRevision)
	p.Post("/requests/:id/comments", s.addComment)
	p.Post("/requests/:id/attachments", s.uploadAttachment)
	p.Get("/attachments/:id", s.getAttachment)
	p.Get("/attachments/:id/content", s.downloadAttachment)
	p.Post("/extract", s.extract)

	p.Get("/approvals", s.listApprovals)
	p.Get("/approvals/:stepId", s.getApproval)
	p.Post("/approvals/:stepId/approve", s.approve)
	p.Post("/approvals/:stepId/reject", s.reject)
	p.Post("/approvals/:stepId/open", s.openStep)
	p.Get("/action-links/:token", s.resolveLink)

	p.Get("/delegations", s.listDelegations)
	p.Post("/delegations", s.createDelegation)
	p.Delete("/delegations/:id", s.revokeDelegation)
	p.Get("/delegations/candidates", s.delegationCandidates)

	p.Get("/finance/queue", s.financeQueue)
	p.Post("/finance/requests/:id/acknowledge", s.acknowledge)
	p.Post("/finance/requests/:id/invoice", s.recordInvoice)
	p.Post("/finance/requests/:id/pay", s.markPaid)
	p.Post("/finance/invoices", s.uploadInvoice)
	p.Post("/finance/invoices/:attachmentId/matches/:requestId", s.decideMatch)

	p.Get("/dashboard/summary", s.dashboardSummary)
	p.Get("/dashboard/brief", s.brief)
	p.Get("/dashboard/map", s.spendMap)

	p.Get("/audit", s.searchAudit)
	p.Get("/audit/verify", s.verifyAudit)
	p.Get("/audit/export.csv", s.exportAudit)

	p.Get("/admin/policies", s.listPolicies)
	p.Post("/admin/policies", admin, s.createPolicy)
	p.Patch("/admin/users/:id", admin, s.patchUser)
	p.Get("/admin/delegation-allowed", admin, s.listAllowed)
	p.Put("/admin/delegation-allowed", admin, s.replaceAllowed)
	p.Post("/demo/tamper-audit", admin, s.demoTamper)
	p.Post("/demo/untamper-audit", admin, s.demoUntamper)
	p.Post("/demo/untamper", admin, s.demoUntamper)
	return p
}

// AdminOnly is the middleware the platform lane uses for its admin routes.
func (s *Server) AdminOnly() fiber.Handler { return s.requireRole("admin") }
