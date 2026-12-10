# Preflight: the one-page note

For Nadia and Tom. Version 2: the first version was built from the seven-minute call, and this one applies Nadia's answers. Orvane and every person, site, supplier and document in it are invented.

## What I built

A system where anyone asks before they spend and the right people approve.

- **Request and route.** Category, project or trip, amount in local currency with USD at a locked month-end rate, a quote or a reason there is none. The line manager approves. The COO approves at 5,000 USD of total commitment (2,000 for travel) and every IT item. A subscription is approved once a year on the annual total. If the same person is due twice, one approval covers both.
- **Change.** Once approved, it is approved. A lower figure is recorded. Anything higher is a new request linked to the old one, and nothing above the approved amount is paid.
- **Away.** The person away picks one deputy for set dates. Our proposal for what is never delegated is built in and waits for a yes.
- **People.** Single sign-on (Keycloak in the demo, Entra in production), SCIM joiners and leavers, roles and visibility enforced in the API. The sensitive flag is parked.
- **Money.** Finance sees approved, invoiced and paid, matches invoices, records payment.
- **Audit.** Append-only, hash-chained, verifiable, exportable.
- **Reach.** Email and Teams, reminders and escalation, phone-first approval, an assistant (MCP) that can read and, after a confirmation, approve.
- **AI.** Reads quotes and invoices and proposes matches. It never approves or pays.
- **Running it.** Go, Postgres, NATS, one binary, traces and dashboards in Grafana, tests at every layer.

## What I assumed

The main ones:

- The limits are on the full commitment of one request.
- A subscription is what is marked recurring; a multi-year contract still counts in full.
- Never delegated: your own requests, what pays you, your own reporting line, anything above 25,000 USD, and the rules themselves.
- Month-end rate, published by Finance, locked when the request is submitted.

All of them are in `docs/ASSUMPTIONS.md`; answers, proposals and what is still open are in `docs/open-questions.md`.

## What I left out, and why

<!-- left-out:start -->
Every requirement row is built.
<!-- left-out:end -->

Also not done, on purpose:

- **Real identity and Teams.** Entra, SCIM from Entra and a live Teams channel were not connected. The demo uses Keycloak, SCIM tested with a bearer token, and the Teams card is stored and shown in Admin.
- **Arabic.** Navigation, status words and the main approval screens are translated. The rest falls back to English.
- **Scale.** The live-update stream (SSE) assumes one app instance. Uploads sit on a local volume. Offsite backups are not set up.
- **Load and security testing.** No load test and no penetration test were run.
- **Policy.** The thresholds and the cover limit stand until Tom confirms the authority matrix.

## What I would do next

1. Confirm the proposed never-delegated rules, the cover limit and the month-end rate.
2. Load Tom's category list and the authority matrix.
3. Connect Entra and SCIM to the real tenant and review the roles.
4. Move uploads to object storage with malware scanning, and add offsite backups.
5. Add a Teams app with approve buttons if the webhook card is not enough.
6. Run a short pilot with one site and measure time to approve.

## How to try it

Sign in at the demo URL as any person in `docs/DEMO-USERS.md`. The ten-minute script in `docs/demo.md` shows every requirement.
