# Assumptions

Made from the call alone. I worked from the call alone, so every gap in it has a default here. Each default is cheap to change. Open questions that go with them are in [open-questions.md](open-questions.md). Nothing here is Orvane policy.

Each worker appends under its own heading at the bottom. Product decisions come first.

## Facts taken from the call

- Approval by the line manager, then the COO "if it's big", and IT "always, even the small ones". The threshold is "5000, don't quote me", different for travel, and the policy is a draft: "keep it flexible".
- Finance sees all approved spend and what is paid. A quote is attached "mostly", and sometimes there is none (a visa fee). A rejection needs a reason. The manager is notified so they "can't say they didn't see it".
- Requests are tagged to a project (IT) or a trip (travel). Tom sends the category list "this week". No new password. It must work on a phone. It must not stop when the COO is away, but "not just anyone" covers.
- Most spend is in dollars, the sites pay in local currency. About 120 people with joiners and leavers each month. The auditors come in January. If the requester reports to the COO she is "not clicking twice". Approved amounts should not change silently, but "quotes do change".

## Version 2: judgement calls

Made while applying the seven answers in [open-questions.md](open-questions.md). Each is cheap to change.

### Thresholds
- 5,000 USD general and 2,000 USD travel, per request on total commitment. At or over the figure counts. Travel means a category that needs a trip.
- The upgrade publishes a new policy version. Timing and split settings carry over from the version before. Requests already in review keep the version they were submitted under.

### Subscriptions
- A subscription is a request marked recurring. It is judged on twelve months: the monthly price times twelve, or the yearly price. Its term is fixed at twelve; longer is refused.
- A contract that is not marked recurring still counts its full term.
- With no renewal date given, it is one year after submission. The renewal draft is again one year.

### After approval
- An increase is a higher total in the request's currency, a longer term, or a different description. One cent counts. There is no tolerance and no acknowledgement.
- A lower figure, or a new quote at the same figure, is recorded at once. A replaced quote is audited, and Finance and the last approver are told. After a decrease the lower figure is the approved one.
- The new request carries the full new amount, not the difference. The old approval stands until the new one is approved; then the old one is cancelled as "replaced", so spend is not counted twice. This also applies when a higher invoice was already recorded but nothing paid. A paid request cannot be replaced.
- One replacement at a time. The old request cannot be paid while its replacement is in review, and a replacement cannot be submitted once the old one is paid.
- Finance cannot pay more than the approved total. A payment in another currency is compared in USD.

### Cover
- Every approver may pick one person, not only the COO. Only the person away picks; an administrator can end cover but not create it. One person at a time, at most 90 days.
- "Pays them": Preflight has no payee field, so the supplier name is matched against the covering person's name or email.
- "Their own reporting line": the requester is anywhere above or below the covering person. So someone who sits above a team cannot cover for approvals from that team.
- The cover limit compares total commitment in USD with the current policy, not the version the request was submitted under. Exactly 25,000 is still delegated.
- Head of Finance means the Finance person who heads a department. They may decide the COO's step above the limit only while the COO has cover running, and the same rules about their own requests and line apply.
- While covering anyone, a person cannot publish a policy version, replace the categories, change people or roles, or end other people's cover.
- Cover reads only what it can decide: a request with a step waiting on the person covered, while the window is open, and not one the deputy is barred from. After deciding, the deputy gets the outcome without the content. Every read that only cover allows is audited as "on behalf of". An escalation gives the same limited reading.
- A restricted request is never described in a message or pushed to a deputy; they read it in Preflight, where it is recorded. In-app notices and email about an unrestricted request a deputy may decide are not counted as reads.
- Escalation to the approver's manager is not delegation and the limit does not apply to it. An escalation to a delegate gives no right that ends later than the cover itself.

### Visibility and the parked flag
- Unchanged: requester sees own, managers see their reporting line, heads see their department, COO and Finance see all, Admin and Auditor see all that is not restricted.
- The sensitive flag is **parked**. It is not on any screen or in any response, and asking the API to set it is refused. The stored value and the rule behind it stay, so nothing restricted became wider. Copies, replacements and renewals of a restricted request stay restricted.
- Audit rows written before version 2 may still carry the word in their data. The audit chain is never rewritten.
- With no allowed list, anyone the approver picks can read what they may decide while covering, restricted requests included.

### IT
- Line manager, then the COO. When both are the same person, one approval. When the COO raises an IT item, the Head of Finance stands in.
- Daniel Reyes stays Technology Lead and line manager of the technology team. The IT approver role routes nothing and is no longer offered in the screens.

### Exchange rate
- Finance publishes one rate per currency per month, only once the month has ended. A request locks the latest published one when submitted, even if that is older than last month, and the screen names the month.
- The upgrade turns the latest daily rate of the most recent month that has ended into that month's month-end rate. A currency with rates only from the running month gets none. Finance publishes last month's rate after the upgrade.
- A draft can be saved without a published rate; submitting needs one. A month's rate that submitted requests use cannot be changed. If there is no month-end rate on the approval day, the screen says the submission rate stands.

## Routing, rejection and reminders

- **Split purchases.** The same requester and category with the same vendor or project, each piece under the threshold and together at or over it inside 30 days, gets a flag. It does not block.
- **One approval for two steps.** If the same person is due twice, one approval covers both.
- **No self-approval.** Nobody approves their own request. The next person up the reporting line approves; with nobody above, the Head of Finance. The person who marks a request paid cannot be its requester.
- **Rejection.** A reason is always required.
- **Reminders.** An approver is reminded after 24 hours and the request escalates after 48 hours.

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

- **Nobody approves their own request.** If a named approver is the requester, the step goes to the next person up the reporting line (the IT lead raising an IT item goes to the COO). With no manager on record (the COO) the Head of Finance stands in, because the CEO is not modelled. Submission is refused if nobody can be found.
- **Press and hold.** Approving at or above the policy's `hold_to_confirm` amount (default: the COO threshold) needs `confirm_hold: true`; the server enforces it, not only the UI. MCP and email-link approvals carry their own two-step confirmation and send it.
- **Quote rule.** A request needs a quote attached or a stated reason for none; both checks happen at submit, with the stable error code `quote_or_reason_required`.
- **Split purchases.** Same requester and category, same vendor or same project, inside the policy window, each piece under the threshold and together at or over it. The flag is shown to approvers and Finance; it does not block anything.
- **After the fact.** The requester can declare spend that already happened (a reason is then required); a needed-by date in the past does the same. Flagged requests show a "flagged" verdict.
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
- **Matching tolerance.** An invoice within 5 percent of the approved amount in the same currency scores as an amount match (a matching hint only: payment above the approved amount is blocked). A different currency is never compared without the locked rate, so it only ever reaches "review".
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
