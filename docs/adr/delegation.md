# ADR: Delegation is one named person for set dates

Status: accepted, 10 Dec 2026, replaces the allowed-list version of 8 Dec. Scope: `apps/api/internal/domain/delegation`, `apps/api/internal/domain/approval`.

## Context

Nadia, on who stands in: "One person I pick, for the dates I'm away." On what is never delegated she asked for a suggestion.

## Decision

- The person away picks one deputy and a date range. No allowed list. One at a time, at most 90 days.
- While active, the deputy sees the approver's pending steps and decides them. The audit row records the deputy as actor and the approver as `on_behalf_of`.
- Proposed, awaiting confirmation. A deputy never approves what they raised, what pays them, or what comes from their own reporting line; never above the cover limit (25,000 USD, policy data); and cannot change the policy or the delegation. Above the limit the step waits, and for the COO the Head of Finance may decide while she is away.

## Why

The person who is away knows who should stand in. The limits keep a deputy out of conflicts of interest and large commitments without an admin-kept list.

## Cost

"Pays them" is a match on the supplier name, because there is no payee field.
