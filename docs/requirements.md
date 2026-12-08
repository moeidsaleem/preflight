# Requirements traceability

Every row of the requirements list is mapped to where it is built: a screen, an endpoint and a test. A row that is not built says why. The table is generated, so it cannot drift from the code. The docs build fails if a requirement has no entry, if an endpoint named here is not in the OpenAPI contract, or (in strict mode, used by CI) if a named test does not exist.

The sources are the brief, the call transcript and the decisions taken where the call was silent. Row ids: **B** for brief rules, **R** for what the call asked for, **O** for topics raised and left open, **D** for what a real company needs that nobody said.

<!-- traceability:start -->
**43 rows.** Built: 41. Partial: 0. Left out: 2. Generated from `docs/traceability.yaml`, `packages/contract/openapi.yaml` and the test sources by `apps/docs/scripts/gen-traceability.mjs`. Do not edit by hand.

### A. Brief rules

| Id | Requirement | Status | Where it is built | Screens | Endpoints | Tests |
|---|---|---|---|---|---|---|
| B1 | Backend in Python, Java, C# or Go (we chose Go, Fiber v3). Everything else free choice. | <span class="status built">built</span> | Go 1.23 and Fiber v3 API in apps/api. |  |  | n/a |
| B2 | Hosted and usable by them. Free tier is fine. | <span class="status built">built</span> | Hosted at https://preflight.atrix.dev on a single host with Docker compose; reviewers need no install. |  |  | n/a |
| B3 | Built and hosted as for a real company with its own IT, security, finance and audit teams. | <span class="status built">built</span> | SSO, roles, hash-chained audit, backups, observability, SCIM, runbook, CI. See the architecture and operations sections. |  |  | n/a |
| B4 | First version: link to the running system, source access, and a way to use it as different people. | <span class="status built">built</span> | Live URL, private repo moeidsaleem/preflight, and the demo switcher with one login per role. | Sign-in, Demo switcher | `GET /demo/people` | n/a |
| B5 | Repo access for the reviewer (GitHub collaborator invite). | <span class="status left-out">left-out</span> | Left out: Moeid decides the repository invitation. Nothing was sent to Auremin. |  |  | n/a |
| B6 | Final version: same as B4 plus a one-page note: built, assumed, left out and why, next. | <span class="status built">built</span> | The one-page note is docs/note.md. |  |  | n/a |
| B7 | Questions to Nadia allowed (the stakeholder mailbox). I worked from the call alone and wrote a default for every open question (docs/ASSUMPTIONS.md, docs/open-questions.md); I am sending the questions with this version. | <span class="status left-out">left-out</span> | Left out: I worked from the call alone. Questions are listed in docs/open-questions.md and each has an assumption in docs/ASSUMPTIONS.md. |  |  | n/a |

### B. What the call asked for

| Id | Requirement | Status | Where it is built | Screens | Endpoints | Tests |
|---|---|---|---|---|---|---|
| R1 | Request raised before any spend | <span class="status built">built</span> | Draft, submit, approve, then spend. A request in draft or in review cannot be paid. | New request wizard, Request detail | `POST /requests`<br>`POST /requests/{id}/submit` | not yet found |
| R2 | Line manager approves | <span class="status built">built</span> | The line manager comes from the directory (users.manager_id). | Request detail, Approvals inbox | `POST /requests/{id}/preview-route`<br>`GET /approvals` | not yet found |
| R3 | COO approves big ones; about 5,000, draft policy, travel differs, will change | <span class="status built">built</span> | Versioned policy table with a COO threshold and a separate travel threshold. Each request stores the policy version it used. | Admin > Policies | `GET /admin/policies`<br>`POST /admin/policies` | not yet found |
| R4 | IT approves every IT item, even small | <span class="status built">built</span> | Every IT-category request gets an IT approver step, whatever the amount. Seed approver is Daniel Reyes. | Request detail, Approval Rail | `POST /requests/{id}/preview-route` | not yet found |
| R5 | Finance sees everything approved, paid and unpaid; releases payment when invoice arrives | <span class="status built">built</span> | Finance queue with approved, invoiced, paid and unpaid. Mark paid needs an invoice reference. | Finance | `GET /finance/queue`<br>`POST /finance/requests/{id}/pay` | not yet found |
| R6 | Quote attached, unless none exists (visa fee) | <span class="status built">built</span> | A quote is required unless the requester gives a "no quote" reason. | New request wizard | `POST /requests/{id}/attachments` | not yet found |
| R7 | Dashboard: what waits for me, plus the whole picture (e.g. IT spend) | <span class="status built">built</span> | Home shows what waits for me and my requests. The dashboard shows spend by department, project, trip, category and site. | Home, Approvals inbox, Dashboard | `GET /approvals`<br>`GET /dashboard/summary`<br>`GET /dashboard/brief` | not yet found |
| R8 | Transparent, but some data sensitive; heads see their own | <span class="status built">built</span> | Own, team, department and all scopes. A sensitive flag limits a request to the requester, approvers, Finance and the COO. Enforced in the API. | Request list scopes, New request wizard (sensitive flag) | `GET /requests`<br>`GET /requests/{id}` | not yet found |
| R9 | Tag each request to a project (IT) or a trip (travel); total per project or trip | <span class="status built">built</span> | Every IT request is tagged to a project and every travel request to a trip. Totals per project and trip. | Projects and trips, Dashboard | `GET /projects`<br>`GET /projects/{id}`<br>`POST /projects` | not yet found |
| R10 | Proper categories; Tom sends list "this week" | <span class="status built">built</span> | Categories are a list that Admin can replace. The seed list is a placeholder until Tom sends his. | Admin > Categories | `GET /categories`<br>`PUT /categories` | not yet found |
| R11 | Manager notified by email or Teams; "can't say they didn't see it" | <span class="status built">built</span> | Email to Mailpit and a Teams adaptive-card webhook. Read receipts, reminder after 24 hours, escalation after 48 hours. | Admin > Notification settings, Notifications | `GET /notifications`<br>`POST /notifications/{id}/read`<br>`GET /admin/notification-settings`<br>`PUT /admin/notification-settings` | not yet found |
| R12 | No new password; uses normal login | <span class="status built">built</span> | OIDC sign-in. Keycloak in the demo, Microsoft Entra in production. Preflight stores no passwords. | Sign-in | `GET /me` | not yet found |
| R13 | Works on the phone, between meetings | <span class="status built">built</span> | Mobile-first layout, slide to approve, swipe deck, installable PWA, email link opens a confirm screen. | Approvals inbox (mobile deck) | `GET /action-links/{token}`<br>`POST /approvals/{stepId}/approve` | not yet found |
| R14 | Cover when COO is away; "not just anyone" | <span class="status built">built</span> | Time-boxed delegation to people on an allowed list. The audit log says "on behalf of". | Delegation, Admin > Delegation allowed list | `GET /delegations`<br>`POST /delegations`<br>`DELETE /delegations/{id}`<br>`GET /admin/delegation-allowed`<br>`PUT /admin/delegation-allowed` | not yet found |
| R15 | Mostly USD; sites pay local currency | <span class="status built">built</span> | The requester enters the local currency. USD is computed at a rate locked on the revision. | New request wizard, Request detail | `GET /fx-rates`<br>`GET /sites` | `TestAddCurrencyMismatchAndOverflow` (apps/api/internal/domain/money/money_test.go) |
| R16 | Whole company incl. sites, about 120, monthly joiners and leavers | <span class="status built">built</span> | SCIM 2.0 Users and Groups. A leaver's pending approvals go to the manager. | Admin > SCIM status | `GET /admin/scim-status`<br>`POST /scim/v2/Users`<br>`PATCH /scim/v2/Users/{id}` | not yet found |
| R17 | Requester reports to COO: no double approval | <span class="status built">built</span> | When the same person is approver in two steps, one approval covers both and the earlier step shows as skipped. | Approval Rail | `POST /approvals/{stepId}/approve` | not yet found |
| R18 | Auditors in January: who approved what and when | <span class="status built">built</span> | Append-only audit log with a sha256 hash chain, verification and CSV export. | Audit | `GET /audit`<br>`GET /audit/verify`<br>`GET /audit/export.csv` | not yet found |
| R19 | Rejection needs a reason ("sometimes I just want to say no") | <span class="status built">built</span> | Reject needs a reason. Preset reasons are offered. | Approvals inbox, Request detail | `POST /approvals/{stepId}/reject` | not yet found |
| R20 | Approved amount cannot be changed silently; quotes do change | <span class="status built">built</span> | Revisions keep every version. Up to 10 percent needs a Finance acknowledgement, more re-runs approval, and a stale version cannot be approved. | Request detail > Revisions diff | `POST /requests/{id}/revisions`<br>`GET /requests/{id}/revisions/diff`<br>`POST /finance/requests/{id}/acknowledge` | not yet found |
| R21 | One-word name | <span class="status built">built</span> | The product is called Preflight. |  |  | n/a |
| R22 | Looks nice, clean, not like the accounting system | <span class="status built">built</span> | Design follows the Auremin design language, own mark, light and dark themes, WCAG AA, RTL. | All screens |  | n/a |
| R23 | See something rough this week | <span class="status built">built</span> | A working first version with the whole flow, built in one day. |  |  | n/a |

### C. Raised but left open in the call

| Id | Requirement | Status | Where it is built | Screens | Endpoints | Tests |
|---|---|---|---|---|---|---|
| O1 | AI reads the invoice and matches it | <span class="status built">built</span> | Claude reads quotes and invoices and suggests matches. Switches off cleanly with no API key. | New request wizard (prefill), Finance (invoice match) | `POST /extract`<br>`POST /finance/invoices`<br>`POST /finance/invoices/{attachmentId}/matches/{requestId}` | `TestExtractionJSONContractShape` (apps/api/internal/ai/mock_test.go)<br>`TestMatchTable` (apps/api/internal/ai/match_test.go)<br>`TestMatchRankedBestFirstAndAlternativesNeverRecommended` (apps/api/internal/ai/match_test.go) |
| O2 | Recurring subscriptions and retainers | <span class="status built">built</span> | The full term value is approved once. A renewal reminder creates a new request before the renewal date. | New request wizard (recurring), Request detail |  | not yet found |
| O3 | Who covers for Nadia | <span class="status built">built</span> | Named delegates for set dates from an allowed list. | Delegation | `POST /delegations` | not yet found |
| O4 | Policy thresholds and travel limits | <span class="status built">built</span> | Thresholds are configuration in the policy table, edited by Admin. Seeded at 5,000 USD and 10,000 USD for travel. | Admin > Policies | `POST /admin/policies` | not yet found |

### D. Not said, but a real company needs it

| Id | Requirement | Status | Where it is built | Screens | Endpoints | Tests |
|---|---|---|---|---|---|---|
| D1 | Total commitment counts: the trigger was a three-year contract, so thresholds apply to the full contract value, not the monthly price. | <span class="status built">built</span> | Thresholds apply to the total commitment over the contract term, not the monthly price. | New request wizard, Approval Rail |  | not yet found |
| D2 | Split purchases to dodge the threshold get flagged. | <span class="status built">built</span> | A flag marks requests that look like a split purchase (same requester and category in a window of 30 days). | Request detail |  | not yet found |
| D3 | Nobody approves their own request; whoever marks it paid is not the requester. | <span class="status built">built</span> | Self-approval is blocked and the payer cannot be the requester. |  | `POST /approvals/{stepId}/approve`<br>`POST /finance/requests/{id}/pay` | not yet found |
| D4 | Any approver can be away, not only Nadia: reminders, then escalation. | <span class="status built">built</span> | Reminders after 24 hours, escalation after 48 hours, for every approver. |  |  | not yet found |
| D5 | Leavers: pending approvals move to their manager; their open requests get an owner. | <span class="status built">built</span> | Deprovisioning hands pending approvals and open requests to the manager. |  |  | not yet found |
| D6 | Withdraw or cancel a request; spend that already happened (emergency) is flagged as after the fact. | <span class="status built">built</span> | Requesters can withdraw. Spend that already happened is flagged as after the fact. |  | `POST /requests/{id}/withdraw` | not yet found |
| D7 | Exchange rate locked at approval; the paid amount may differ and is recorded. | <span class="status built">built</span> | The rate is locked on the revision. The paid amount is recorded separately. |  | `POST /finance/requests/{id}/pay` | not yet found |
| D8 | Org chart and managers come from the directory, not typed in. | <span class="status built">built</span> | Managers and org data come from the directory (SCIM and seed), never typed on a request. |  | `GET /users`<br>`PATCH /admin/users/{id}` | n/a |
| D9 | Data kept for audit; exports for auditors. | <span class="status built">built</span> | Audit rows are never deleted. CSV export for auditors. |  | `GET /audit/export.csv` | not yet found |
<!-- traceability:end -->

## How the table is built

- `docs/requirements.md` is the list of rows.
- `docs/traceability.yaml` gives each row a status, a place, screens, endpoints and test phrases.
- `apps/docs/scripts/gen-traceability.mjs` checks endpoints against `packages/contract/openapi.yaml`, searches test names in Go, Vitest and Playwright files, and rewrites the table above.
