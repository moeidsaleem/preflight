# Overview

Preflight is a spend-approval system for Orvane Group, a fictional commodities and mineral processing company with a head office in Dubai and sites in Central and East Africa. People ask before they spend. The right people approve. Finance sees what is approved, invoiced and paid. Auditors can see who approved what and when.

## The problem from the call

Last week the COO, Nadia Frost, found out that Orvane had signed a three-year software contract. She had not seen it. The Head of Finance, Tom Becker, had not seen it. The invoice arrived and that was how they found out. Nadia said:

> "So that can't happen. So what I want is just something really simple where before anybody spends anything they put it in, and it gets approved, and then we all know. That's it."

The call was seven minutes long. The transcript is the only specification. Preflight turns it into software, and fills the gaps nobody decided with written assumptions.

## What Preflight does

- A request is raised before any spend, with a quote or a reason there is none.
- The line manager approves. The COO approves large amounts. IT approves every IT item, whatever the size.
- If the same person would approve twice, one approval covers both.
- Managers are told by email and by a Teams message, and they cannot say they did not see it.
- The approved amount is locked. A changed quote creates a revision with a side-by-side diff. Small increases need a Finance acknowledgement. Large increases are approved again.
- Finance sees approved, invoiced, paid and unpaid, and records payment against an invoice reference.
- Every action goes into an append-only audit log with a hash chain. Auditors can verify it and export it.
- It works on a phone, and signs in with the company login, so nobody gets a new password.

## Who uses it

| Role | What they do |
|---|---|
| Requester | Raises requests, attaches quotes, tracks them, revises them. |
| Line manager | Approves the requests of their team. |
| IT approver | Reviews every IT request. |
| COO | Approves large requests. Names a delegate when away. |
| Finance | Acknowledges small revisions, matches invoices, records payment. |
| Admin | Edits policy thresholds, categories, projects and users. Watches SCIM and dead letters. |
| Auditor | Searches the audit log, verifies the chain, exports CSV. |

Guides for each role are in section 3.

## How it is built

A single Go binary (Fiber v3) serves the API, the SCIM and MCP endpoints and the React app. Postgres holds the data and the outbox. NATS JetStream carries domain events to consumers. Keycloak stands in for Microsoft Entra in the demo. The whole stack runs from one compose file. See [Architecture](../architecture.md).

## Where to go next

- The 60-second tour: [Tour](tour.md).
- The 10-minute script for reviewers: [Demo guide](demo.md).
- Every requirement and where it is built: [Requirements](traceability.md).
- What was built, assumed and left out: [The one-page note](note.md).
