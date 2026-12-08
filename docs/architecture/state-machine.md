# Request state machine

The lifecycle is a table in code. Each row says which state, which command, who may issue it, what guard applies and which events are written. Tests are generated from the same table: every state against every command.

<!-- state-machine:start -->
```mermaid
stateDiagram-v2
  [*] --> draft
  draft --> submitted: submit
  draft --> withdrawn: withdraw
  submitted --> in_review: route built
  in_review --> approved: last step approved
  in_review --> rejected: step rejected
  in_review --> changes_requested: changes requested
  in_review --> withdrawn: withdraw
  changes_requested --> submitted: resubmit
  approved --> revision_pending: revise above tolerance
  revision_pending --> approved: re-approved
  revision_pending --> rejected: step rejected
  approved --> invoiced: invoice attached
  invoiced --> paid: payment recorded
  paid --> closed: close
  approved --> cancelled: cancel
```
<!-- state-machine:end -->

The diagram above is the design as written in the architecture notes. It is replaced by the diagram generated from the transition table in `apps/api` when the generator lands (see the status line at the end of this page).

## Approval steps

Each step in the route has its own small machine.

```mermaid
stateDiagram-v2
  [*] --> waiting
  waiting --> pending: previous step approved
  pending --> approved: approve
  pending --> rejected: reject with reason
  pending --> skipped: same approver as an earlier step
  waiting --> skipped: same approver as an earlier step
  pending --> superseded: revision above tolerance
  waiting --> superseded: revision above tolerance
```

A step records who decided, on whose behalf, when, and the revision hash it applies to. Delegation does not add a state: the decision is recorded with `on_behalf_of` set.

## Rules worth knowing

- **Rejection needs a reason.** The command fails without one.
- **Approvals bind to a revision.** Approving a revision that has since changed fails with HTTP 412 and the code `stale_revision`.
- **No self-approval.** A person cannot approve their own request, even if they are the COO.
- **Same approver twice.** The later step becomes `skipped` and the earlier step lists it in `covers_step_ids`.
