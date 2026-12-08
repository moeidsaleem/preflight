# API reference

The HTTP API is described by an OpenAPI 3.1 contract, `packages/contract/openapi.yaml`. The web client types are generated from it. The Go handlers are written by hand, and every response in the tests is validated against the contract, so the two cannot drift.

**[Open the interactive reference](/docs/api/)** (Scalar, static, works offline). The raw file is at [/docs/api/openapi.yaml](/docs/api/openapi.yaml).

## Conventions

- Base path `/api/v1`. Same origin as the web app.
- Auth: the `pf_session` cookie, or `Authorization: Bearer <access token>` from the OIDC provider.
- Every POST, PUT, PATCH and DELETE needs `Idempotency-Key: <uuid>`. See [Idempotency](architecture/idempotency.md).
- Commands on a request send `If-Match: <version>`. Approve and reject also send `revision_hash`.
- Errors are RFC 9457 `application/problem+json`. Stable `type` codes include `self_approval`, `stale_revision`, `reason_required`, `idempotency_conflict`, `no_route`, `forbidden` and `not_found`.
- Money is `{ amount_minor, currency }`, an integer and an ISO 4217 code.
- Times are UTC ISO 8601.
- Live updates: `GET /events/stream` (Server-Sent Events).

Outside OpenAPI: SCIM 2.0 at `/scim/v2` and the MCP server at `/mcp`. See [MCP](mcp.md) and [Security](architecture/security.md).

## Quick start with curl

In the demo you can get a token for any person from Keycloak with the direct grant, using the `preflight-mcp` client. Demo passwords are `preflight`. This only works in the demo realm.

```bash
BASE=https://preflight.atrix.dev
TOKEN=$(curl -s https://auth.preflight.atrix.dev/realms/preflight/protocol/openid-connect/token \
  -d grant_type=password -d client_id=preflight-mcp -d scope=openid \
  -d username=lucas.mbeki -d password=preflight | jq -r .access_token)
H="Authorization: Bearer $TOKEN"

# what categories exist
curl -s -H "$H" $BASE/api/v1/categories | jq '.[].name'

# create a draft (amount is integer minor units)
curl -s -X POST $BASE/api/v1/requests -H "$H" -H "Idempotency-Key: $(uuidgen)" \
  -H 'Content-Type: application/json' \
  -d '{"title":"Laptops for the Kolwezi plant","category_id":"<category id>","amount":{"amount_minor":1425000000,"currency":"CDF"},"term_months":1}'

# submit it: If-Match carries the version from the response above
curl -s -X POST $BASE/api/v1/requests/<id>/submit -H "$H" \
  -H "Idempotency-Key: $(uuidgen)" -H 'If-Match: 1'
```

The approver then lists their steps with `GET /approvals` and decides with `POST /approvals/{stepId}/approve`, sending `If-Match` with the request version and `revision_hash` with the content hash they saw. Repeating a call with the same `Idempotency-Key` returns the stored response.

## Operations

<!-- api-table:start -->
78 operations in OpenAPI 3.1.0, version 1.0.0.

| Method | Path | Tag | Operation | Summary |
|---|---|---|---|---|
| `GET` | `/api/v1/me` | auth | `getMe` | Current user, effective roles, active delegations, unread count |
| `GET` | `/api/v1/users` | auth | `listUsers` |  |
| `GET` | `/api/v1/demo/people` | auth | `listDemoPeople` | Reviewer switcher |
| `GET` | `/api/v1/requests` | requests | `listRequests` | Requests visible to the caller (visibility rules applied server-side) |
| `POST` | `/api/v1/requests` | requests | `createRequest` | Create a draft |
| `GET` | `/api/v1/requests/{id}` | requests | `getRequest` |  |
| `PATCH` | `/api/v1/requests/{id}` | requests | `updateDraft` | Edit a draft or changes_requested request (creates no revision while draft) |
| `POST` | `/api/v1/requests/{id}/preview-route` | requests | `previewRoute` | Approval route the engine would build for the current draft, with reasons, skipped steps and policy version |
| `POST` | `/api/v1/requests/{id}/submit` | requests | `submitRequest` |  |
| `POST` | `/api/v1/requests/{id}/withdraw` | requests | `withdrawRequest` |  |
| `POST` | `/api/v1/requests/{id}/revisions` | requests | `reviseRequest` | Revise an approved request |
| `GET` | `/api/v1/requests/{id}/revisions/diff` | requests | `diffRevisions` |  |
| `POST` | `/api/v1/requests/{id}/comments` | requests | `addComment` |  |
| `POST` | `/api/v1/requests/{id}/attachments` | requests | `uploadAttachment` | Upload a quote or invoice (PDF or image, max 10 MB) |
| `GET` | `/api/v1/attachments/{id}` | requests | `getAttachment` | Metadata and extraction result |
| `GET` | `/api/v1/attachments/{id}/content` | requests | `downloadAttachment` |  |
| `POST` | `/api/v1/extract` | requests | `extractQuote` | Read an uploaded quote/invoice before a request exists (wizard prefill) |
| `GET` | `/api/v1/approvals` | approvals | `listApprovals` | Steps waiting for me (and for those I cover by delegation), with decision context |
| `POST` | `/api/v1/approvals/{stepId}/approve` | approvals | `approveStep` |  |
| `POST` | `/api/v1/approvals/{stepId}/reject` | approvals | `rejectStep` |  |
| `GET` | `/api/v1/action-links/{token}` | approvals | `resolveActionLink` | Resolve an email deep link to the single approval card |
| `GET` | `/api/v1/delegations` | approvals | `listDelegations` |  |
| `POST` | `/api/v1/delegations` | approvals | `createDelegation` |  |
| `DELETE` | `/api/v1/delegations/{id}` | approvals | `revokeDelegation` |  |
| `GET` | `/api/v1/finance/queue` | finance | `financeQueue` | Approved / invoiced / paid pipeline with ageing buckets |
| `POST` | `/api/v1/finance/requests/{id}/acknowledge` | finance | `acknowledgeRevision` | Finance acknowledgement for an increase within tolerance |
| `POST` | `/api/v1/finance/requests/{id}/pay` | finance | `markPaid` | Record payment with invoice reference |
| `POST` | `/api/v1/finance/invoices` | finance | `uploadInvoice` | Upload an invoice |
| `POST` | `/api/v1/finance/invoices/{attachmentId}/matches/{requestId}` | finance | `decideInvoiceMatch` |  |
| `GET` | `/api/v1/dashboard/summary` | dashboard | `dashboardSummary` | Totals, trends and breakdowns within the caller's visibility |
| `GET` | `/api/v1/dashboard/brief` | dashboard | `morningBrief` | Template-built sentence for Home plus the counts behind it |
| `GET` | `/api/v1/dashboard/map` | dashboard | `spendMap` | Sites, trips and projects as points and links for the Spend Map; always paired with the table rows |
| `GET` | `/api/v1/projects` | dashboard | `listProjects` |  |
| `POST` | `/api/v1/projects` | admin | `createProject` |  |
| `GET` | `/api/v1/projects/{id}` | dashboard | `getProject` |  |
| `GET` | `/api/v1/categories` | requests | `listCategories` |  |
| `PUT` | `/api/v1/categories` | admin | `replaceCategories` | Admin replaces the category list (Tom's list arrives later; this is the change test) |
| `GET` | `/api/v1/sites` | requests | `listSites` |  |
| `GET` | `/api/v1/fx-rates` | requests | `listFxRates` |  |
| `PUT` | `/api/v1/fx-rates` | admin | `putFxRate` | Finance or admin sets a rate |
| `GET` | `/api/v1/admin/policies` | admin | `listPolicies` |  |
| `POST` | `/api/v1/admin/policies` | admin | `createPolicyVersion` | Publish a new policy version (never edits an old one) |
| `PATCH` | `/api/v1/admin/users/{id}` | admin | `updateUser` |  |
| `GET` | `/api/v1/admin/delegation-allowed` | admin | `listDelegationAllowed` |  |
| `PUT` | `/api/v1/admin/delegation-allowed` | admin | `replaceDelegationAllowed` |  |
| `GET` | `/api/v1/admin/notification-settings` | admin | `getNotificationSettings` |  |
| `PUT` | `/api/v1/admin/notification-settings` | admin | `putNotificationSettings` |  |
| `GET` | `/api/v1/admin/scim-status` | admin | `scimStatus` |  |
| `GET` | `/api/v1/admin/dead-letters` | admin | `listDeadLetters` |  |
| `POST` | `/api/v1/admin/dead-letters/{id}/replay` | admin | `replayDeadLetter` |  |
| `POST` | `/api/v1/admin/projections/rebuild` | admin | `rebuildProjections` | Rebuild dashboard projections from the event log (demo of event-driven backbone) |
| `GET` | `/api/v1/notifications` | requests | `listNotifications` |  |
| `POST` | `/api/v1/notifications/{id}/read` | requests | `markNotificationRead` |  |
| `GET` | `/api/v1/audit` | audit | `searchAudit` |  |
| `GET` | `/api/v1/audit/verify` | audit | `verifyAuditChain` |  |
| `GET` | `/api/v1/audit/export.csv` | audit | `exportAuditCsv` |  |
| `GET` | `/api/v1/events/stream` | system | `eventStream` | Server-Sent Events |
| `GET` | `/api/v1/auth/login` | auth | `authLogin` | Start the OIDC code flow (PKCE) |
| `GET` | `/api/v1/auth/callback` | auth | `authCallback` |  |
| `POST` | `/api/v1/auth/logout` | auth | `authLogout` | End the session |
| `POST` | `/api/v1/requests/{id}/cancel` | requests | `cancelRequest` | Cancel an approved request before it is invoiced |
| `POST` | `/api/v1/requests/{id}/clone` | requests | `cloneRequest` | New draft from a rejected, withdrawn, cancelled, paid or closed request of yours |
| `POST` | `/api/v1/requests/{id}/close` | finance | `closeRequest` | Finance closes a paid request |
| `POST` | `/api/v1/requests/{id}/revisions/withdraw` | requests | `withdrawRevision` | Drop a pending revision; the approved amount stands |
| `GET` | `/api/v1/approvals/{stepId}` | approvals | `getApproval` | One approval card by step id (the confirm screen) |
| `POST` | `/api/v1/approvals/{stepId}/open` | approvals | `openApprovalStep` | Read receipt for the person holding the step |
| `GET` | `/api/v1/delegations/candidates` | approvals | `delegationCandidates` | People the caller may name as cover (the allowed list) |
| `POST` | `/api/v1/finance/requests/{id}/invoice` | finance | `recordInvoice` | Record that the invoice arrived (approved to invoiced) |
| `POST` | `/api/v1/requests/{id}/seen` | requests | `markSeen` | Read receipt (platform lane) |
| `GET` | `/api/v1/requests/{id}/receipts` | requests | `listReceipts` | Who has seen this request and when (platform lane) |
| `GET` | `/api/v1/admin/notifications` | admin | `adminNotifications` | Every notification with delivery status (platform lane) |
| `POST` | `/api/v1/admin/jobs/renewals/run` | admin | `runRenewals` | Run the renewal scan now (demo) |
| `POST` | `/api/v1/admin/jobs/escalations/run` | admin | `runEscalations` | Run the reminder and escalation sweep now (demo) |
| `POST` | `/api/v1/demo/tamper-audit` | audit | `demoTamperAudit` | DEMO_MODE and admin only |
| `POST` | `/api/v1/demo/untamper` | audit | `demoUntamperAudit` | DEMO_MODE and admin only |
| `GET` | `/api/v1/livez` | system | `livez` |  |
| `GET` | `/api/v1/readyz` | system | `readyz` |  |
| `GET` | `/api/v1/version` | system | `version` |  |
<!-- api-table:end -->
