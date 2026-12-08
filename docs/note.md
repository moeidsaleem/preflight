# Preflight: the one-page note

For Nadia and Tom. Built from the seven-minute call in about one working day. Orvane and every person, site, supplier and document in it are invented.

## What I built

A system where anyone asks before they spend and the right people approve.

- **Request and route.** Category, project or trip, amount in local currency with USD at a locked rate, a quote or a reason there is none. The line manager approves. The COO approves at 5,000 USD of total commitment (10,000 for travel). IT approves every IT item. If the same person is due twice, one approval covers both.
- **Change.** Approved amounts are locked. A revision up to 10 percent needs Finance only. A bigger one is approved again. Every version is kept with a diff.
- **Away.** Time-boxed delegation to people on an allowed list. The audit says "on behalf of".
- **People.** Single sign-on (Keycloak in the demo, Entra in production), SCIM joiners and leavers, roles and visibility enforced in the API, a sensitive flag.
- **Money.** Finance sees approved, invoiced and paid, matches invoices, records payment.
- **Audit.** Append-only, hash-chained, verifiable, exportable.
- **Reach.** Email and Teams, reminders and escalation, phone-first approval, an assistant (MCP) that can read and, after a confirmation, approve.
- **AI.** Reads quotes and invoices and proposes matches. It never approves or pays.
- **Running it.** Go, Postgres, NATS, one binary, traces and dashboards in Grafana, tests at every layer.

## What I assumed

Nobody could be asked, so every gap has a written default. The main ones:

- The thresholds are on the full contract value, not the monthly price.
- IT approval is a role (seed: Daniel Reyes), not the COO.
- Recurring spend is approved once for the term, with a renewal reminder.
- "Heads see their own" means their department.
- Rates are illustrative and locked per revision.

All of them are in `docs/ASSUMPTIONS.md`, with eighteen open questions in `docs/open-questions.md`.

## What I left out, and why

<!-- left-out:start -->
- **B5** (left-out): Repo access for the reviewer (GitHub collaborator invite). The repository invitation is sent by the owner, not by the build. Nothing was sent to anyone outside the team.
- **B7** (left-out): Questions to Nadia allowed (the stakeholder mailbox). I worked from the call alone and wrote a default for every open question (docs/ASSUMPTIONS.md, docs/open-questions.md); I am sending the questions with this version. No questions were sent. Each open question is listed in docs/open-questions.md and has a written assumption in docs/ASSUMPTIONS.md.
<!-- left-out:end -->

Also not done, on purpose:

- **Real identity and Teams.** Entra, SCIM from Entra and a live Teams channel were not connected. The demo uses Keycloak, SCIM tested with a bearer token, and the Teams card is stored and shown in Admin.
- **Arabic.** Navigation, status words and the main approval screens are translated. The rest falls back to English.
- **Scale.** The live-update stream (SSE) assumes one app instance. Uploads sit on a local volume. Offsite backups are not set up.
- **Load and security testing.** No load test and no penetration test were run.
- **Policy.** Thresholds, the revision tolerance and the cover lists are guesses until Tom sends the authority matrix.

## What I would do next

1. Ask the open questions, starting with the thresholds and who sees what.
2. Load Tom's category list and the authority matrix.
3. Connect Entra and SCIM to the real tenant and review the roles.
4. Move uploads to object storage with malware scanning, and add offsite backups.
5. Add a Teams app with approve buttons if the webhook card is not enough.
6. Run a short pilot with one site and measure time to approve.

## How to try it

Sign in at the demo URL as any person in `docs/DEMO-USERS.md`. The ten-minute script in `docs/demo.md` shows every requirement.
