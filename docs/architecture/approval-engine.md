# Approval engine

The engine builds the route for a request when it is submitted, and rebuilds it when a revision needs approval again. It is a pure function of the request, the policy version and the directory, so it can be tested with tables.

## Route

The route is built from three rules, in this order.

| Step kind | When it is added | Approver |
|---|---|---|
| `line_manager` | Always | The requester's manager from the directory. If there is none, the fallback approver (the Head of Finance in the seed). |
| `it` | The category is an IT category, any amount | The COO. |
| `coo` | Total commitment is at or above the COO threshold, or the travel threshold for a trip | The COO. |

The kinds `dept_head` and `finance_ack` exist in the schema; `finance_ack` appears only on history from version 1.

The request page shows the route as the Approval Rail, with the reason for each step. `POST /requests/{id}/preview-route` returns the same route while the request is still a draft.

If a named approver is the requester (the COO raising her own request), the engine walks up the reporting line to the next person. When nobody is above, the fallback approver takes the step, and the same person covers the COO step too. If no approver can be found, submission is refused with `no_route`.

## Thresholds

- The policy is a versioned table. Editing creates a new version. A request records the version it was routed with, so changing the policy never rewrites history.
- The seed policy: COO threshold 5,000 USD, travel threshold 2,000 USD, cover limit 25,000 USD, split window 30 days, reminder after 24 hours, escalation after 48 hours, press-and-hold from 5,000 USD, quote required.
- The threshold applies to the **total commitment**: the full value over the contract term, in USD at the locked rate. A three-year contract at 3,000 USD a month is 108,000 USD and goes to the COO.
- A split-purchase flag marks a request when earlier live requests by the same requester, in the same category, with the same vendor or project, each under the threshold, together with this one reach it inside the split window. A request that is already over the threshold is not flagged, because the COO sees it anyway.

## Same approver in two steps

If one person is the approver in two steps (not only consecutive ones), for example Priya reports to Nadia and the COO step is Nadia, the engine marks the later step `skipped` with a reason and lists it in `covers_step_ids` on the earlier one. One approval completes both. The rail shows the skipped step.

## Reminders and escalation

Policy sets `reminder_hours` (24) and `escalation_hours` (48). Level 1 reminds the approver. Level 2 asks the approver's active delegate, or else their manager, never the requester. Level 3 asks the COO, 24 hours after level 2. If the job was down and several levels are overdue, only the highest one notifies.

## Rules that block

- A requester cannot approve their own request.
- The person who records a payment cannot be the requester.
- Reject needs a reason.
- An approval must carry the revision hash it saw.

## Changes after approval

| Change | What happens |
|---|---|
| Lower total, or a new quote at the same total | Recorded as a revision. |
| Higher total, longer term, different description | Refused (`new_request_required`). A linked new request is raised; once approved it replaces the old one. |

The comparison is in the request's currency, at the rate locked at approval.

## Delegation

A delegation names one person and a date range; the person away picks. While active, the delegate sees the approver's pending steps and decides them, except what they raised, what pays them, what comes from their own reporting line, and anything above the cover limit. Above the limit, a COO step may be decided by the Head of Finance while she is away. A delegate cannot publish a policy or change the delegation.

## Recurring spend

The full term value is approved once. A renewal date on the request creates a reminder before renewal, and the reminder opens a new request pre-filled from the old one. The new request goes through the normal route.
