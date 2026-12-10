# Demo guide for reviewers

A 10-minute script that shows every requirement. Each step says who to sign in as, what to do, and what you should see. The requirement ids are the rows of the [traceability table](traceability.md).

## Before you start

- App: https://preflight.atrix.dev
- Email inbox (Mailpit, every email lands here): https://mail.preflight.atrix.dev. It asks for a login (basic auth); sign in with user `reviewer`, password `preflight-inbox` (demo-only; it is `MAILPIT_BASIC_AUTH` in the deployment `.env`).
- Grafana, read-only: https://grafana.preflight.atrix.dev
- Docs: https://preflight.atrix.dev/docs
- All demo passwords are `preflight`. The sign-in page has a person switcher, so you do not need to type anything. The full list is in [Demo users](DEMO-USERS.md).
- Exchange rates: Finance publishes each month-end rate from the FX rates screen (on the Finance page). The seeded month-end rates are demo values, not market rates; a freshly seeded demo already shows the last month that has ended.
- Use a private window per person, or sign out between steps. A phone-width window (390 px) is useful for steps 4 and 5.
- Sample documents for uploads are in `apps/api/internal/ai/testdata` in the repository. The quote used below is `quote-lubumbashi-bureautique.pdf`.

## Who is who

| Person | Role | Use for |
|---|---|---|
| Leila Haddad | Requester, Lubumbashi, pays in CDF | Raising requests |
| Amara Okafor | Site manager, line manager for Leila | First approval |
| Daniel Reyes | Technology Lead | Line manager of the technology team |
| Nadia Frost | COO | Large approvals, every IT item, delegation |
| Priya Nair | Director of Operations, reports to the COO | The "not clicking twice" case |
| Omar Haddad | Chief of Staff, covering for Nadia | Delegation |
| Tom Becker | Head of Finance | Finance view |
| Sofia Marin | Finance analyst | Recording payment (not the requester) |
| Karim Saleh | Systems administrator | Admin screens |
| Elena Petrova | Internal auditor | Audit |

## The script

### 1. Sign in with the company login (0:00)

Open the app. Choose Leila Haddad in the switcher. You land on the Keycloak sign-in, which stands in for Microsoft Entra. Preflight itself asks for no password. R12, B4.

### 2. Raise an IT request with a quote (0:45)

As Leila, choose New request. Category IT Hardware. Project KOLWEZI Plant Connectivity. Upload the quote. The AI reads it: supplier Lubumbashi Bureautique SARL, amount CDF 14,250,000. USD appears at the month-end rate, and the screen names the month. Leave the quote out once and see that a reason is required (a visa fee is accepted). R1, R6, R9, R15, O1.

The route preview shows two steps: line manager, then the COO. The amount is under 5,000 USD, but the COO approves every IT item. R2, R3, R4. Submit.

### 3. See the notifications (2:15)

Open the Mailpit inbox. The email to the manager has a link. Open it: you reach a confirm screen behind sign-in. Nothing was approved by opening the link. Admin, Notification settings shows the Teams card payload. R11, R13.

### 4. Approve on a phone (3:00)

Sign in as Amara Okafor at 390 px width. Open Approvals and slide to approve. The Approval Rail fills one step. Sign in as Nadia Frost and approve the IT step. The request is now approved. R13.

### 5. Not clicking twice (4:00)

As Priya Nair, raise a 12,000 USD non-IT request. Her manager is Nadia, who is also the COO approver. The route shows the COO step as skipped. Sign in as Nadia and approve once. Both steps complete. R17.

### 6. Rules that block (4:45)

As Nadia, try to approve a request you raised yourself: blocked. As an approver, press Reject without a reason: blocked. With a reason, the requester sees it. R19, D3.

### 7. Change after approval (5:30)

Open an approved request as its requester. Record a lower amount: accepted and kept as a revision. A higher figure is refused there; choose **Price went up: new request**. The new draft is linked to the old one, which stays approved until the new one is, then shows as replaced. R20.

### 8. Delegation (6:15)

The demo data already has Nadia away with Omar covering. As Omar, approve one of Nadia's steps: the audit entry reads "on behalf of Nadia Frost". Raise something above 25,000 USD as someone else: Omar sees it but cannot approve it, and Tom can. As Nadia, open Delegation: one person, a date range, and the list of what is never delegated (our proposal). R14, O3.

### 9. Finance (7:00)

As Tom, open Finance: approved, invoiced, paid and unpaid. Upload an invoice. The AI reads it and suggests the matching request with reasons. Confirm. Open the request, choose Mark as paid, enter the invoice reference and Record payment. The payer cannot be the requester. R5, O1, D3.

### 10. The whole picture (8:00)

As Nadia, open the Dashboard. Spend by department, project, trip, category and site. Open the project ATLAS Finance System: "what has the finance system cost us in total" has one number. Open the Spend Map. The table beside it matches the map totals. R7, R9.

### 11. Audit (8:45)

As Elena, open Audit. Every action shows who and when. Choose Verify hash chain: it passes. Export CSV and open it. R18, D9.

### 12. Assistant, observability, docs (9:30)

Connect an AI assistant to the MCP server and ask "what is waiting for me?" See [MCP](mcp.md). In Grafana, open the Preflight dashboard and find the trace for the request from step 2. This documentation is at `/docs`. R7, B3.

## Other checks worth a minute

| Check | How |
|---|---|
| Policy change | As Karim (admin), publish a new policy with a COO threshold of 7,500 USD. New requests use it. Old requests keep the version they had. R3, O4. |
| Categories | As Karim, edit the category list. The wizard changes at once. R10. |
| Visibility | As Leila, the dashboard shows only his requests. As Nadia, all. Priya and Joseph, heads of different departments, do not see each other's requests, in the API too. R8. |
| Three-year contract | Raise an IT request of 3,000 USD a month for 36 months. It counts as 108,000 USD and reaches the COO. D1. |
| Split purchase | Raise two requests of 3,000 USD in the same category, to the same vendor, within a month. The second carries a split flag. D2. |
| Subscription | Mark a request as recurring at 500 USD a month. It is judged as 6,000 USD for the year and reaches the COO. A reminder opens next year's request. O2. |
| Month-end rate | As Tom, publish last month's rate for a currency in Finance. New requests show that month; old ones keep theirs. R15. |
| SCIM | Create a joiner with the SCIM endpoint. Deprovision a manager with pending approvals: they move to the manager's manager. R16, D5. |
| Double tap | Tap approve twice quickly, or go offline and approve. One action is recorded. |
| Arabic and dark mode | Switch language to Arabic: the layout flips and slide direction flips. Switch to dark. |
