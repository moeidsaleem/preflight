# ADR: Once approved, it is approved

Status: accepted, 10 Dec 2026, replaces the 10 percent tolerance of 8 Dec. Scope: `apps/api/internal/domain/revision`, `apps/api/internal/domain/workflow`.

## Context

The answer to "what if the quote changes": once it is approved, it is approved; if the quote goes up they raise a new request.

## Decision

- A decrease, or a new quote at the same figure, is recorded as a revision with a side-by-side diff.
- A higher total, a longer term or a different description is refused. The requester raises a new request linked to the old one.
- The old approval stands until the new one is approved, then it is cancelled as replaced, so spend is counted once.
- Nothing above the approved amount can be paid.

## Why

One rule, no percentages to argue about, and every higher figure gets the full route at its full amount.

## Cost

A few cents of bank charges also needs a new request. This is listed in the open questions.
