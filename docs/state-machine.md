# Request state machine

Generated from `apps/api/internal/domain/workflow/machine.go` (`UPDATE_DOCS=1 go test ./internal/domain/workflow`). Do not edit by hand.

```mermaid
stateDiagram-v2
    [*] --> draft
    draft --> submitted: submit
    draft --> withdrawn: withdraw
    submitted --> in_review: open / approve_step [more steps pending]
    submitted --> approved: approve_step [last step approved]
    submitted --> rejected: reject
    submitted --> changes_requested: request_changes
    submitted --> withdrawn: withdraw
    in_review --> in_review: approve_step [more steps pending]
    in_review --> approved: approve_step [last step approved]
    in_review --> rejected: reject
    in_review --> changes_requested: request_changes
    in_review --> withdrawn: withdraw
    changes_requested --> submitted: submit
    changes_requested --> withdrawn: withdraw
    approved --> approved: revise
    approved --> invoiced: record_invoice
    approved --> cancelled: cancel / replace
    invoiced --> invoiced: record_invoice
    invoiced --> paid: mark_paid
    invoiced --> cancelled: replace
    paid --> closed: close
    closed --> [*]
    rejected --> [*]
    withdrawn --> [*]
    cancelled --> [*]
```
