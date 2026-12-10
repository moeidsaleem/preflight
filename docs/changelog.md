# Changelog

## v2: what changed after Nadia's answers

**Rules**
- Limits: 5,000 USD in general, travel 2,000 USD (was 10,000). Versioned policy data.
- Subscriptions are approved once a year on the annual total.
- No tolerance after approval. The 10 percent and Finance acknowledgement path is gone. Increases need a new linked request; decreases are recorded. Nothing above the approved amount is paid.
- Cover: one person for a date range, no allowed list. Proposed never-delegated rules and a 25,000 USD cover limit.
- IT: line manager, then the COO. No separate IT approver.
- Month-end exchange rates published by Finance; the request shows which month.
- The sensitive flag is parked. Requests already restricted stay restricted.

**Upgrading a running version 1**

Stop version 1 first, then start version 2 on the same database. Schema migrations run, then a one-time upgrade writes through the audit chain:

| What | What happens |
|---|---|
| Policy | A new version with the new limits and the cover limit. |
| Decided requests | Not changed. The no-increase rule applies to them from now on. |
| In review | Keep the policy version and the rate they were submitted under, so a trip between 2,000 and 10,000 USD already in review does not gain a COO step. Withdraw and resubmit to apply the new limits. |
| Open IT approvals | Move to the COO, who is told. If she already approves in that route, she is asked once. |
| Revisions waiting for Finance or approvers | Closed. The approved amount stands; a higher figure needs a new linked request. |
| Drafts and sent-back requests | New rules when submitted. |
| Cover | Kept if it was valid. Cover that the old allowed list had switched off, or a second one over the same dates, is ended. |
| Exchange rates | The latest daily rate of the last ended month on file becomes that month's rate. Finance then publishes last month's. |
| Renewals of subscriptions | Drafted for one year. |

## Unreleased before v2

- AI reads are capped per UTC day, 20 per person and 200 for everyone (`AI_READS_PER_USER_PER_DAY`, `AI_READS_GLOBAL_PER_DAY`). Over a cap the API answers 429 with `Retry-After`, the web app says so in a sentence, and the first refusal of the day per person is audited. See docs/ai.md.

## 0.1.0 (8 December 2026)

First version, built in one working day from the kickoff call.

**Requests and approval**
- Request wizard with quote reading, no-quote reason, project or trip tag, local currency with a locked USD rate, sensitive flag and recurring renewal date.
- Approval engine: line manager, IT at any amount, COO on total commitment, one approval for repeated approvers, no self-approval, reasons on rejection, split-purchase flag, after-the-fact flag.
- Revisions with tolerance, Finance acknowledgement, stale-version protection and side-by-side diff.
- Time-boxed delegation to an allowed list with "on behalf of" in the audit.
- Reminders, escalation ladder, read receipts, email and Teams cards.

**Finance and audit**
- Finance pipeline, invoice reading and matching, payment with invoice reference.
- Hash-chained audit log with verification, tamper demo and CSV export.

**People and access**
- OIDC sign-in (Keycloak in the demo, Entra in production), SCIM joiners and leavers, roles, visibility and sensitive requests enforced in the API.
- MCP server with approve and reject behind a confirmation token.

**Platform**
- Go API and workers, Postgres, transactional outbox into NATS JetStream, River jobs.
- Web app with the Approval Rail, mobile deck, slide to approve, spend map, command palette, light and dark, Arabic in part, offline queue.
- Traces, metrics and alerts in Grafana. Docker compose deployment with a runbook.

**Documentation**
- This site at `/docs`: ten sections, generated traceability table, API and events references, ADRs and the one-page note.
