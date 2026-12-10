# Security model

## Sign-in

- Preflight stores no passwords. Sign-in is OpenID Connect with PKCE. In the demo the identity provider is Keycloak (realm `preflight`). In production it is Microsoft Entra. Only the issuer and client settings change.
- The server completes the code exchange and sets a signed, httpOnly session cookie, `pf_session`. The web app never holds a token.
- A user must already exist in the directory. The first sign-in matches by email and stores the OIDC subject. An unknown email gets 403.
- MCP clients and other integrations use bearer access tokens issued by the same provider. The API accepts them on `/api/v1` and `/mcp`.

```mermaid
flowchart TD
  A[Request arrives with session cookie or bearer token] --> B{Valid token from the issuer?}
  B -- no --> X[401]
  B -- yes --> C{User exists in the directory?}
  C -- no --> Y[403]
  C -- yes --> D[Resolve roles and active delegations]
  D --> E{Allowed to call this operation?}
  E -- no --> Z[403 forbidden]
  E -- yes --> F[Query with the visibility filter in SQL]
  F --> G{Sensitive request?}
  G -- yes --> H[Only requester, approvers, Finance, COO]
  G -- no --> I[Own, team, department or all by role]
  H --> R[Response]
  I --> R
```

## Roles

Roles are attributes on the user: manager, department head, COO, finance, admin, auditor. Every person is also a requester. Roles come from the directory (SCIM groups in production, seed in the demo). They are checked on the server for every call. Hiding a button in the UI is never the control.

## Visibility

| Viewer | Sees |
|---|---|
| Requester | Their own requests. |
| Manager | Their team's requests. |
| Department head | Their department. |
| COO, Finance, Admin | Everything, except that sensitive requests follow the rule below. |
| Auditor | Audit log and request records, read-only. |

The sensitive flag is **parked**: no screen or API field sets or shows it. Requests restricted before are still visible only to the requester, their approvers, Finance and the COO. The filter is applied in the database query, so lists, search, the dashboard totals, exports and MCP all follow it. The tests check the API, not just the UI.

## Audit chain

Each audit row is hashed with sha256 over the canonical JSON of its fields plus the previous row's hash. `GET /audit/verify` walks the chain and reports the first row that does not match. Editing or deleting a row breaks every hash after it. The log is written inside the command transaction, so a business change without an audit row cannot commit. CSV export is for auditors.

## Email and Teams

Links in email and Teams cards carry a single-use token bound to the request revision. `GET /action-links/{token}` only resolves the link to the approval card. The user then signs in and confirms. A scanner that opens the link changes nothing.

## SCIM

`/scim/v2` accepts Users and Groups from the identity provider with a bearer token (`SCIM_TOKEN`). Upserts use `externalId`. Deprovisioning marks the user inactive, hands their pending approvals and open requests to their manager, and writes an audit record.

## Other controls

- Files: uploads limited to PDF and images, 10 MB. Stored outside the web root with a SHA-256 hash.
- Logs: structured, with actor ids only. No names, emails, quote contents or tokens.
- Secrets live in the server environment, never in the repository.
- Rate limits and body size limits are set on the HTTP layer.
- Demo mode (`DEMO_MODE=true`) enables the person switcher. It must be off in a real deployment.
