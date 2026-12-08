# Approval engine

The engine builds the route for a request when it is submitted, and rebuilds it when a revision needs approval again. It is a pure function of the request, the policy version and the directory, so it can be tested with tables.

## Route

| Step kind | When it is added | Approver |
|---|---|---|
| `line_manager` | Always | The requester's manager from the directory. |
| `dept_head` | When the policy requires it for the category | The head of the requester's department. |
| `it` | The category is an IT category, any amount | The IT approver. |
| `coo` | Total commitment is at or above the COO threshold, or the travel threshold for travel | The COO. |
| `finance_ack` | An increase within tolerance after approval | Finance. |

The request page shows the route as the Approval Rail, with the reason for each step. `POST /requests/{id}/preview-route` returns the same route while the request is still a draft.

## Thresholds

- The policy is a versioned table. Editing creates a new version. A request records the version it was routed with, so changing the policy never rewrites history.
- The seed policy v1: COO threshold 5,000 USD, travel threshold 10,000 USD, revision tolerance 10 percent, split window 30 days, reminder after 24 hours, escalation after 48 hours, hold-to-confirm at 5,000 USD.
- The threshold applies to the **total commitment**: the full value over the contract term, in USD at the locked rate. A three-year contract at 3,000 USD a month is 108,000 USD and goes to the COO.
- A split-purchase flag marks requests by the same requester, in the same category, that together pass the threshold inside the split window.

## Same approver in two steps

If one person is the approver in consecutive steps, for example Priya reports to Nadia and the COO step is Nadia, the engine marks the later step `skipped` with a reason and lists it in `covers_step_ids` on the earlier one. One approval completes both. The rail shows the skipped step.

## Rules that block

- A requester cannot approve their own request.
- The person who records a payment cannot be the requester.
- Reject needs a reason.
- An approval must carry the revision hash it saw.

## Revisions after approval

| Change | Result |
|---|---|
| Decrease | Recorded. No new approval. |
| Increase within tolerance (default 10 percent) | Finance acknowledgement step only. |
| Increase above tolerance | The route runs again from the start. |

Every revision is kept with its content hash. `GET /requests/{id}/revisions/diff` returns the side-by-side diff.

## Delegation

A delegation names a delegate and a date range. The delegate must be on the allowed list that Admin keeps for the delegator. While active, the delegate sees the delegator's pending steps and can decide them. The audit log shows the delegate as actor and the delegator as `on_behalf_of`. When the end date passes, the effect stops. Nothing needs to be switched off.

## Recurring spend

The full term value is approved once. A renewal date on the request creates a reminder before renewal, and the reminder opens a new request pre-filled from the old one. The new request goes through the normal route.
