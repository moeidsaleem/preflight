# Auditor guide

You can see who approved what and when, and prove the log has not been changed.

## What you can see

The audit log, and the request records. Sensitive requests show who acted and when. You have read-only access.

## Search

Open **Audit**. Filter by person, request, action, project or date. Each row shows the time (UTC, with your time zone on hover), the actor, the action, what changed and, for delegation, "on behalf of".

## Verify the chain

Every audit row stores a hash of its content and of the row before it. Choose **Verify hash chain**. Preflight recomputes every hash. A pass means no row was changed, removed or inserted. A failure names the first row that does not match. Treat a failure as an incident.

## Export

Choose **Export CSV**. The file lists each action with its time, actor, on-behalf-of person, request number, action and a summary of the change, plus the row hash.

## What is recorded

Every command writes its audit row in the same database transaction as the change. A change cannot commit without its record. Examples:

- submit, approve, reject, withdraw, revise, acknowledge,
- payment recorded, invoice matched,
- delegation created and ended,
- policy published, categories replaced, roles changed,
- user provisioned and deprovisioned,
- approvals made through the assistant (MCP), with the client name.

## What is not recorded

Application logs are not the audit trail. They are operational and short-lived. They never contain names or quote contents.

## Retention

Nothing deletes an audit row. How long Orvane keeps the data is a policy question. See [open questions](../open-questions.md).

## Screens

![Audit log, light](../../apps/docs/public/screenshots/auditor-audit-desktop-light.png)

*Audit log, light.*

![Audit log, dark](../../apps/docs/public/screenshots/auditor-audit-desktop-dark.png)

*Audit log, dark.*

