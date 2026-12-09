# Changelog

## Unreleased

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
