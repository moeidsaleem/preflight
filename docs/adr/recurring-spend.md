# ADR: Recurring spend is approved once for the term

Status: accepted, 8 Dec 2026. Scope: `apps/api/internal/platform` (renewal job), request model.

## Context

Tom asked whether subscriptions and retainers are put in every month. Nobody knew. Daniel said to come back to it.

## Decision

Approve the full term value once. A request may carry a renewal date. A scheduled job creates a reminder before the renewal date, and the reminder opens a new request pre-filled from the old one. The new request goes through the normal route and thresholds.

## Why

- Monthly approval is noise, and people stop reading it.
- Thresholds apply to total commitment, so a three-year contract is judged on its full value from the start.
- A renewal is a decision point, so it creates a new request rather than renewing silently.

## Cost

A contract that auto-renews without a reminder is not caught unless the requester enters the renewal date. The wizard asks for it on recurring items.
