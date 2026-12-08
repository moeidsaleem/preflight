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
- **Split purchases.** The same requester and category, together passing the threshold inside 30 days, gets a flag. It does not block. The approver sees it.
- **One approval for two steps.** If the same person is due in consecutive steps, one approval covers both. The earlier approval counts.
- **No self-approval.** Nobody approves their own request, including the COO. The person who marks a request paid cannot be its requester.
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

## web

(Appended by the web worker.)

## ai

(Appended by the ai worker.)

## infra

(Appended by the infra worker.)

## platform

(Appended by the platform worker.)

## docs

- The documentation site is Astro Starlight, built to static files, served under `/docs` by the app host.
- The requirements table is generated from `docs/traceability.yaml`. A row marked built means the code and tests exist in this repository at the commit shown in the changelog.
- Screenshots are captured from the running app with invented data.
