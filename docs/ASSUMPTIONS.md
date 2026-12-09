# Assumptions

Made from the call alone. I worked from the call alone, so every gap in it has a default here. Each default is cheap to change. Open questions that go with them are in [open-questions.md](open-questions.md). Nothing here is Orvane policy.

Each worker appends under its own heading at the bottom. Product decisions come first.

## Facts taken from the call

- Approval by the line manager, then the COO "if it's big", and IT "always, even the small ones". The threshold is "5000, don't quote me", different for travel, and the policy is a draft: "keep it flexible".
- Finance sees all approved spend and what is paid. A quote is attached "mostly", and sometimes there is none (a visa fee). A rejection needs a reason. The manager is notified so they "can't say they didn't see it".
- Requests are tagged to a project (IT) or a trip (travel). Tom sends the category list "this week". No new password. It must work on a phone. It must not stop when the COO is away, but "not just anyone" covers.
- Most spend is in dollars, the sites pay in local currency. About 120 people with joiners and leavers each month. The auditors come in January. If the requester reports to the COO she is "not clicking twice". Approved amounts should not change silently, but "quotes do change".

## Routing and policy

- **IT approver.** An IT approver role reviews every request in an IT category, any amount. The seed holder is Daniel Reyes, the Technology Lead. The call was ambiguous about whether this was Daniel or Nadia.
- **Thresholds.** COO threshold 5,000 USD. Travel threshold 10,000 USD. Both live in a versioned policy table that Admin edits. Each request records the policy version it used. A new version never changes old requests.
- **Total commitment.** The threshold is checked against the full value over the contract term, not the monthly price. This follows from the three-year contract that started the conversation.
- **Split purchases.** The same requester and category with the same vendor or project, each piece under the threshold and together at or over it inside 30 days, gets a flag. It does not block. The approver sees it.
- **One approval for two steps.** If the same person is due in consecutive steps, one approval covers both. The earlier approval counts.
- **No self-approval.** Nobody approves their own request, including the COO. When the named approver is the requester, the next person up the reporting line approves. With nobody above, the Head of Finance stands in. The person who marks a request paid cannot be its requester.
- **Rejection.** A reason is always required. Preset reasons make it quick.
- **Reminders.** An approver is reminded after 24 hours and the request escalates after 48 hours. Both are policy values.

## Revisions

- The approved amount is locked. A revised quote creates a new revision. Every revision is kept, with a side-by-side diff.
- A decrease is recorded. An increase within 10 percent needs a Finance acknowledgement only. A larger increase runs approval again. The tolerance is configurable.
- An approver approves a specific revision. Approving one that has changed fails.

## Recurring spend

- The full term value is approved once. A renewal date creates a reminder, and the reminder opens a new request before renewal. Monthly re-approval was rejected as noise.

## Delegation

- Time-boxed, to a person on an allowed list that Admin keeps for each delegator. The audit log says "on behalf of". The allowlist is checked again when the delegate decides, so removing someone takes effect at once.

## Visibility

- Requester sees own. Manager sees their team. Department head sees their department. COO, Finance and Admin see all. A request flagged sensitive is limited to the requester, approvers, Finance and the COO.
- The Auditor role reads the audit log and request records. Sensitive requests are hidden from auditors in lists unless they are in the audit log, which shows who acted but not the content. This is a guess to confirm.

## Money

- Amounts are entered in the site's local currency. USD is computed at a rate locked on the revision. Rates in the demo are invented and illustrative, as of 2026-12-01.
- The paid amount can differ from the approved amount. It is recorded separately.

## Identity and directory

- OIDC. Keycloak in the demo, Microsoft Entra in production. A user must exist before first sign-in, matched by email. SCIM creates and deprovisions users. A leaver's pending approvals and open requests go to their manager.
- The org chart comes from the directory. Nobody types a manager on a request.

## Notifications

- Email (Mailpit in the demo) and a Teams adaptive-card webhook. Links open a confirm screen behind sign-in. They never act on GET.
- Read receipts are recorded when the notification is opened in the app.

## Data and files

- Quotes and invoices: PDF or image up to 10 MB on a local volume. Production would use object storage with malware scanning.
- Audit data is kept. Nothing deletes an audit row. Retention is a policy decision for Orvane.

## Scope

- The company is fictional. All people, sites, suppliers, rates and documents are invented. Nothing is sent to real people. The demo email goes to Mailpit only.

## core

(Appended by the core worker.)

- **Routing order.** Line manager, then IT for IT categories at any amount, then the COO when the total commitment reaches the threshold. An approver who already appears earlier in the route is not asked again, consecutive or not: one approval covers the later step and the skipped step stays visible on the rail with the reason.
- **Nobody approves their own request.** If a named approver is the requester, the step goes to the next person up the reporting line (the IT lead raising an IT item goes to the COO). With no manager on record (the COO) the Head of Finance stands in, because the CEO is not modelled. Submission is refused if nobody can be found.
- **Thresholds use the full commitment.** Amount times term for a per-month price, converted to USD at the rate locked at submission. At or over the threshold counts. Travel is the categories that need a trip tag and has its own threshold. Both live in the policy version the request was routed under.
- **Exchange rate.** Locked when the request is submitted and never moved afterwards, so approvers decide on a stable dollar figure. A paid amount in the request currency uses the same rate; a different payment currency uses the latest rate. The paid amount may differ from the approved one and the variance is recorded.
- **Revisions.** Tolerance is compared on total commitment in USD at the locked rate, exactly: +10.00% is within tolerance, one cent more is not. Only the requester revises; the currency cannot change after approval. A small increase waits for any Finance user other than the requester. A larger increase builds a new route for the new total and the earlier approval stays the locked amount until the new approvals finish; if they refuse, the approved amount stands. Decreases apply at once and are kept as a revision.
- **Press and hold.** Approving at or above the policy's `hold_to_confirm` amount (default: the COO threshold) needs `confirm_hold: true`; the server enforces it, not only the UI. MCP and email-link approvals carry their own two-step confirmation and send it.
- **Quote rule.** A request needs a quote attached or a stated reason for none; both checks happen at submit, with the stable error code `quote_or_reason_required`.
- **Split purchases.** Same requester and category, same vendor or same project, inside the policy window, each piece under the threshold and together at or over it. The flag is shown to approvers and Finance; it does not block anything.
- **After the fact.** The requester can declare spend that already happened (a reason is then required); a needed-by date in the past does the same. Flagged requests show a "flagged" verdict.
- **Visibility.** Own; manager chain sees everyone below; the head of department sees the department; COO, Finance, Admin, Auditor see all non-sensitive requests. A sensitive request narrows to the requester, anyone on its route (and their active delegates), Finance and the COO. Admin and Auditor cannot read it; the Auditor still sees who did what and when (audit rows keep actor, action and time but lose the content). A request you may not see answers 404, not 403.
- **Delegation.** An administrator keeps the list of who may cover for whom. A delegation is checked against that list when it is made and again at every decision, so removing someone ends their cover at once. The delegate decides "on behalf of" the approver; nobody decides their own request through cover. An overdue step is also open to the person it was escalated to.
- **Idempotency.** Keys are UUIDs, scoped to the caller, kept 24 hours, and share the command's transaction. Same key and request: the stored response; same key, other request: 422; a duplicate that arrives while the first runs waits and replays. Failed commands leave no key behind. CSRF: session cookies are SameSite=Lax and every change needs the custom `Idempotency-Key` header, which a cross-site form cannot send.
- **Audit.** Hash chain written inside the command transaction under an advisory lock; each row hashes the previous hash, its own fields (including the readable summary) and its data. Verified on demand, every 15 minutes (the `preflight_audit_chain_ok` gauge) and by the Auditor's button. In demo mode an administrator can alter one row and restore it so the check can be seen failing.
- **Dashboards read the live tables.** Totals come from the `request_facts` view over the same rows the list uses, so a table and the map always add up, and each person's numbers follow what they may see. The platform `spend_facts` projection remains for the event-log rebuild demo.
- **Categories.** Replacing the list keeps categories already used by requests (hidden, inactive) so history stays readable.
- **Seed.** About 120 people, 55 requests in every state, played through the real commands on a fake clock. The seed marks its own events as published so the notifier does not email the history again. Only the people in the Keycloak realm can sign in (docs/DEMO-USERS.md).
- **Stack choices that differ from the first plan.** Handlers are written by hand against the OpenAPI file and every response in the tests is validated against it (libopenapi-validator) instead of generated with oapi-codegen, because the generators do not cover OpenAPI 3.1 well. Queries are plain pgx rather than sqlc, to keep dynamic visibility filters in one place.

## web

- **Types come from the contract.** `apps/web/src/api/schema.d.ts` is generated from `packages/contract/openapi.yaml` (`pnpm --filter @preflight/web gen:api`) and committed, so the web build does not depend on the YAML being present. A few fields the API returns but the contract does not yet declare (a trip's `travellers`) are read through a local cast.
- **Minor units.** Every supported currency, CDF and TZS included, has two decimals, as ISO 4217 and the API have it. The wizard converts with the rate list for display only; the server locks the real rate at submission.
- **Quote before amount.** The wizard asks for the quote first so the AI reading can fill supplier, amount and currency, then asks for the amount and title with those values in place. A person can overwrite every prefilled value, and a reading that needs review says so.
- **Approve is queued for five seconds.** An approval is written to a local queue first, shown with an Undo notice for 5 seconds, then sent with its own idempotency key. The same queue holds decisions made offline and replays them in order when the connection returns. A reload inside the window still sends the decision once the window has passed.
- **Stale versions.** A request version can move for harmless reasons (a read receipt, a comment). If a decision is refused with 412, the client fetches the card again and retries once only when the revision hash the person saw is still the current one. A changed amount or term is never approved on a stale view: the decision is dropped and the person is told.
- **Hold to confirm.** Approvals at or above the policy's `hold_to_confirm_usd_minor` need press-and-hold (about one second) on the phone slider and in a dialog on desktop. Every gesture has a keyboard and button equivalent.
- **Spend Map.** The 3D globe is loaded only when the map is on screen and the browser is idle, and is skipped under reduced motion, data saver, 2 CPU cores or less, or no WebGL. A flat map plus the full table is always shown: the table is the truth, the map is a view of it.
- **Language.** English and Arabic (right to left). Navigation, status words and the main approval screens are translated; the remaining copy falls back to English. Numbers stay in Western digits and are isolated left to right inside Arabic text.
- **Offline.** The service worker caches the app shell and hashed assets only. API, auth, docs and mail links always go to the network, so nothing about a request is ever served stale from a cache.
- **Reviewer sign-in.** The demo switcher starts the real OIDC flow with `login_hint`; the Keycloak password for every demo account is `preflight` and is shown on the page. There is no password field in Preflight itself.

## ai

- **Model and transport.** Quote and invoice reading uses `claude-haiku-5-5` through the Messages API with plain `net/http` and structured output (`output_config.format`, flat JSON schema; no forced `tool_choice`). The model id can be overridden with `AI_MODEL`.
- **Feature switch.** `ANTHROPIC_API_KEY` set means live reading. No key and `DEMO_MODE=true` means a deterministic sample reading (`demo: true`, the UI says so) so the demo works offline. No key and not demo means the feature is off (`503` on `/extract`, prefill hidden).
- **Nothing the model says is trusted.** Amounts are re-parsed into integer minor units, dates must be real, text that reads like an instruction is dropped and flagged, and a person confirms the prefill. Documents are limited to 10 MB and the type is taken from the bytes.
- **Matching tolerance.** An invoice within 5 percent of the approved amount in the same currency scores as an amount match (separate from the revision tolerance, which is policy). A different currency is never compared without the locked rate, so it only ever reaches "review".
- **Matching never pays.** It returns ranked candidates with reasons and a recommended action; Finance confirms a match and marks paid as separate audited actions.
- **MCP confirmation.** Approve and reject are two calls: a preview with a signed five-minute token, then the decision. Chosen over MCP elicitation because elicitation is optional for clients. The token's nonce is the idempotency key. Without `MCP_CONFIRM_KEY` the signing key is random per process, so a restart voids pending previews.
- **MCP identity.** The token is validated by the same OIDC verifier as the API and mapped to a user by email. No tool takes a user id. A request you may not see answers exactly like one that does not exist.
- **Invented fixtures.** Six sample quotes and invoices (PDF and PNG) with fictional suppliers live in `apps/api/internal/ai/testdata`; one carries hidden injection text and one PNG is a poor scan.

## infra

(Appended by the infra worker.)

## platform

(Appended by the platform worker.)

## docs

- The documentation site is Astro Starlight, built to static files, served under `/docs` by the app host.
- The requirements table is generated from `docs/traceability.yaml`. A row marked built means the code and tests exist in this repository at the commit shown in the changelog.
- Screenshots are captured from the running app with invented data.

## Platform services (outbox, bus, notifier, jobs, SCIM, projections, SSE)
- Delivery is at-least-once; effectively once comes from `processed_events(consumer, event_id)` plus idempotent consumers. The projector commits its fact refresh and the processed marker in one transaction; the notifier de-duplicates on `notifications(event_id, recipient_id, channel, kind)`.
- Ordering is per request: JetStream consumers run one message at a time (MaxAckPending 1) and retry in process before acknowledging, so a failing event never lets a later event of the same request overtake it. The Postgres-only bus dispatches inline in outbox order.
- Retries: 5 attempts with exponential backoff (500 ms, doubling, capped at 15 s), then a dead letter (table plus the PREFLIGHT_DLQ stream). Replay re-runs only the consumer that failed. A failing notification channel (SMTP down) never dead-letters the event: the notification row is retried with backoff (1, 5, 15 minutes, then hourly, 5 attempts).
- SLA ladder (policy config `reminder_hours`, `escalation_hours`, optional `coo_escalation_hours`, defaults 24, 48, escalation + 24; zero means immediately): level 1 reminds the approver, level 2 asks the approver's active delegate, else their manager (never the requester), level 3 asks the COO. When the job was down and several levels are overdue, only the highest notifies. Escalation does not reassign the step; the escalated person may decide it (`approval_steps.escalated_to`).
- Confirm links point at `{PUBLIC_URL}/action/{token}` (route configurable); the token is single use and bound to the step and revision, one per channel. A link never acts on GET.
- Teams: the webhook URL comes from admin settings (env fallback). With none configured the Adaptive Card is stored on the notification row and in `notification_settings.last_teams_payload` and shown in the admin notifications view.
- Read receipts record the first open per (request, user) from the confirm screen, the request view, or an explicit seen call, and the requester sees which approvers were told and when each opened it.
- Renewals: a recurring request approved with a renewal date gets a draft renewal request (title "Renewal: ...", same amount and term) once its `renewal_lead_days` (default 30) before the renewal date; the next renewal date is one term later (12 months when no term is stated). One renewal per request.
- SCIM: `userName` is the email; the display name is stored whole, so `givenName` and `familyName` are derived from it. POST with an existing `externalId` (or an unclaimed seeded email) updates and answers 200 instead of 409. Groups are departments. DELETE deprovisions and never removes the account (the audit trail needs it). A SCIM client can grant any known role: the token is trusted like an admin.
- Leavers: pending approvals go to the nearest active manager who is not the requester of that request (else the COO), open requests the leaver owns get that person as owner (the requester of record does not change), delegations in both directions end, reports and department headship move up, sessions are revoked by the API rejecting inactive users.
- SSE: one API instance. A durable consumer is shared across instances, so with several instances an event would reach only one; revisit with per-instance ephemeral consumers if the app is ever scaled out.
- Projections: `spend_facts` is refreshed per request event from the `request_facts` view, drafts excluded; the rebuild replays the outbox log and recomputes every request it mentions, in one transaction.
