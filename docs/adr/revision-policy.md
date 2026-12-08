# ADR: Revisions after approval

Status: accepted, 8 Dec 2026. Scope: `apps/api/internal/domain/revision`, `apps/api/internal/domain/workflow`.

## Context

Tom asked what happens if a request is approved for 5,000 and someone makes it 8,000. Daniel said they should not be able to. Tom: "quotes do change."

## Decision

The approved amount is locked. A change is a new revision.

- A decrease is recorded and needs nothing.
- An increase up to the tolerance (default 10 percent, in the policy) needs a Finance acknowledgement only.
- A larger increase runs the approval route again.
- Comparison uses total commitment in USD at the rate locked at approval, so exchange rate moves do not count.
- Each approval stores the revision hash. Approving a revision that has changed fails with `stale_revision`.
- Every revision is kept and the UI shows a side-by-side diff.

## Why

It stops silent changes, keeps small quote drift cheap, and sends big changes back to the people who approved the original.

## Cost

The tolerance is a guess and sits in the policy table so Orvane can change it. Percentages near a threshold can still push a request over the COO limit: the route is rebuilt on a revision above tolerance, so it reaches the COO then.
