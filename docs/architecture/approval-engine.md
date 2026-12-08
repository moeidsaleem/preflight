# Approval engine

The engine builds the route for a request when it is submitted, and rebuilds it when a revision needs approval again. It is a pure function of the request, the policy version and the directory, so it can be tested with tables.

## Route

The route is built from three rules, in this order.

| Step kind | When it is added | Approver |
|---|---|---|
| `line_manager` | Always | The requester's manager from the directory. If there is none, the fallback approver (the Head of Finance in the seed). |
| `it` | The category is an IT category, any amount | The IT approver. |
| `coo` | Total commitment is at or above the COO threshold, or the travel threshold for a trip | The COO. |

A fourth kind, `finance_ack`, is added when an approved request is revised upward within tolerance. The kind `dept_head` exists in the schema for later policy rules. The engine does not add it to a route today.

The request page shows the route as the Approval Rail, with the reason for each step. `POST /requests/{id}/preview-route` returns the same route while the request is still a draft.

If a named approver is the requester (the COO raising her own request), the engine walks up the reporting line to the next person. When nobody is above, the fallback approver takes the step, and the same person covers the COO step too. If no approver can be found, submission is refused with `no_route`.

## Thresholds

- The policy is a versioned table. Editing creates a new version. A request records the version it was routed with, so changing the policy never rewrites history.
- The seed policy v1: COO threshold 5,000 USD, travel threshold 10,000 USD, revision tolerance 10 percent, split window 30 days, reminder after 24 hours, escalation after 48 hours, hold-to-confirm at 5,000 USD.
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

## Revisions after approval

| Change | Result |
|---|---|
| Decrease | Recorded. No new approval. |
| Increase within tolerance (default 10 percent) | Finance acknowledgement step only, by any Finance user other than the requester. |
| Increase above tolerance | The route runs again from the start. |

The comparison uses total commitment in USD at the rate locked at approval, so exchange rate moves never count as a change. An increase of exactly the tolerance is still within it. While a revision waits, the request is in `revision_pending` and the earlier approval stays on record. Every revision is kept with its content hash. `GET /requests/{id}/revisions/diff` returns the side-by-side diff.

## Delegation

A delegation names a delegate and a date range. The delegate must be on the allowed list that Admin keeps for the delegator. While active, the delegate sees the delegator's pending steps and can decide them. The audit log shows the delegate as actor and the delegator as `on_behalf_of`. When the end date passes, the effect stops. Nothing needs to be switched off.

## Recurring spend

The full term value is approved once. A renewal date on the request creates a reminder before renewal, and the reminder opens a new request pre-filled from the old one. The new request goes through the normal route.
