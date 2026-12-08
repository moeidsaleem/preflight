# ADR: Delegation is time-boxed, to an allowed list, and audited

Status: accepted, 8 Dec 2026. Scope: `apps/api/internal/domain/delegation`.

## Context

Nadia: "when I'm away it can't all just stop. Someone needs to, but not just anyone."

## Decision

- An approver names a delegate and a date range. The delegate must be on the allowed list that Admin keeps for that approver.
- The allowed list is checked again at decision time, so removing someone takes effect at once.
- While active, the delegate sees the approver's pending steps and can decide them. The audit row records the delegate as actor and the approver as `on_behalf_of`.
- The effect ends at the end date, or earlier if revoked. No job needs to run for it to stop.
- A delegate cannot decide their own request, and the rule about self-approval still applies.

## Why

Operations keep moving, only named people can cover, and the record shows who really decided.

## Cost

Admin must keep the allowed lists current. The seed lists Nadia's as Omar Haddad and Priya Nair.
