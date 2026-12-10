# ADR: Subscriptions are approved once a year

Status: accepted, 10 Dec 2026, replaces "once for the term" of 8 Dec. Scope: request model, `apps/api/internal/platform` (renewal job).

## Context

"Once for the year, with the annual total."

## Decision

A request marked recurring is judged on twelve months and approved once. A scheduled job drafts next year's request before the renewal date; it goes through the normal route and thresholds.

A multi-year contract that is not a subscription still counts its full term.

## Why

Monthly approval is noise. A yearly decision on the yearly figure is a real one.

## Cost

A multi-year agreement entered as a subscription is only judged a year at a time.
