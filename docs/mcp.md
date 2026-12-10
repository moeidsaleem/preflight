# Preflight MCP server

Preflight exposes approvals to AI assistants over the Model Context Protocol. An assistant acts as the signed-in person: it sees what that person may see and can approve or reject only what is waiting for them, after an explicit confirmation.

- Endpoint: `https://preflight.atrix.dev/mcp` (streamable HTTP, JSON responses, stateless; local: `http://localhost:8080/mcp`)
- Auth: OAuth 2.1 bearer token issued by the same Keycloak realm as the web app (client `preflight-mcp`, public, PKCE). The server validates the token with the same OIDC verifier as `/api/v1`, then maps it to a user by email. Unknown email: no access.
- Discovery: `GET /.well-known/oauth-protected-resource` (RFC 9728) names the issuer, so clients start the sign-in on their own. An unauthenticated call gets `401` with a `WWW-Authenticate: Bearer resource_metadata=...` challenge.
- SDK: the official Go SDK, `github.com/modelcontextprotocol/go-sdk`. Code: `apps/api/internal/mcp`.

## Tools

| Tool | Kind | Input | Returns |
|---|---|---|---|
| `my_pending_approvals` | read | `limit?` | Requests waiting for me (including those I cover by delegation), oldest first |
| `get_request` | read | `request_id` (id or number such as `PF-2026-0142`) | The request, its approval steps, revision count |
| `search_requests` | read | `query?`, `status?`, `project?`, `department?`, `mine_only?`, `limit?` | Requests I may see |
| `spend_summary` | read | `group_by` = `project` \| `trip` \| `department`; `name_contains?`, `from?`, `to?` | Approved, pending, paid in US dollar cents per row, plus the approved total |
| `approve` | write, two steps | `request_id`, `confirm_token?` | Step 1: preview and `confirm_token`. Step 2: the decision |
| `reject` | write, two steps | `request_id`, `reason`, `confirm_token?` | Same; a reason is required and is shown to the requester |

Amounts are integer minor units (`amount_minor`) with an ISO currency; `*_usd_minor` fields are US dollar cents. No tool takes a user id: identity comes only from the token.

## How approve and reject stay safe

1. **Preview, no effect.** `approve {request_id}` returns the request, the consequence line ("Takes IT spend on Project Atlas to $84,200 of $90,000") and a `confirm_token` valid for 5 minutes. Nothing has changed. The server instructions tell the assistant to show this to the person and only continue on a clear yes.
2. **Confirm.** `approve {request_id, confirm_token}` acts. The token is an HMAC-signed claim bound to the user, the request, the decision, the exact `version` and `revision_hash` previewed and, for reject, the reason. A token from another user, another request, the other decision, a changed reason, or an expired one is refused before the service layer is called.
3. **Same rules as the web app.** The decision goes through the same service layer as REST: current-approver check, self-approval block, reason required, `If-Match` version and revision hash (a request revised since the preview fails with `stale_revision`), audit row written in the transaction with channel `mcp` and the client name.
4. **Idempotent.** The token's nonce is the idempotency key (`mcp-<nonce>`). Calling again with the same token returns the stored result with `replayed: true` and acts once.
5. **No leaks.** A restricted request you may not see answers `not_found`, exactly like a request that does not exist, in `get_request`, `search_requests`, `spend_summary` and the approve/reject preview.

Tool errors carry a stable code: `not_found`, `forbidden`, `not_current_approver`, `self_approval`, `stale_revision`, `reason_required`, `invalid_state`, `invalid_confirmation`, `confirmation_expired`, `idempotency_conflict`, `invalid_input`, `unauthenticated`.

## Connect Claude Code

```bash
claude mcp add --transport http preflight https://preflight.atrix.dev/mcp
# then, inside Claude Code:
/mcp          # choose preflight, Authenticate: a browser opens on the Preflight sign-in (Keycloak)
```

Sign in as a demo person (password `preflight`; see the demo switcher page for the list), for example `nadia.frost` (COO) or `tom.becker` (Finance). The token is stored by the client and refreshed.

## Connect Claude Desktop

Settings, Connectors, Add custom connector, URL `https://preflight.atrix.dev/mcp`, then sign in when prompted. For a client that only speaks stdio, bridge it:

```json
{
  "mcpServers": {
    "preflight": { "command": "npx", "args": ["-y", "mcp-remote", "https://preflight.atrix.dev/mcp"] }
  }
}
```

## Try it with curl (token from the demo realm)

```bash
TOKEN=...   # an access token for the preflight-mcp client
curl -s https://preflight.atrix.dev/mcp \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"my_pending_approvals","arguments":{}}}'
```

## Sample session

Signed in as the COO (illustrative data from the seed):

> **You:** What is waiting for me?
>
> *Claude calls `my_pending_approvals`* and answers: three requests. "ATLAS implementation partner, USD 40,000, from Daniel Reyes, waiting 2 days", and two more.
>
> **You:** What has the finance system cost us in total?
>
> *Claude calls `spend_summary {group_by: "project", name_contains: "Finance System"}`*: ATLAS Finance System, approved USD 212,400.00, pending USD 38,000.00, budget USD 250,000.00.
>
> **You:** Approve the partner request.
>
> *Claude calls `approve {request_id: "PF-2026-0142"}`* and shows: "Approve ATLAS implementation partner, USD 40,000, requested by Daniel Reyes. Takes ATLAS Finance System to USD 252,400 of 250,000 (over budget by USD 2,400). Nothing has changed yet. Confirm?"
>
> **You:** Yes, approve it.
>
> *Claude calls `approve {request_id: "PF-2026-0142", confirm_token: "..."}`*: done, status approved. The audit log shows "approved via MCP (Claude)" for Nadia Frost.
>
> **You (as someone else):** Show PF-2026-0097 (a restricted People request) answers `not_found`, the same as a request that does not exist.

## Run and test

```bash
cd apps/api
go test ./internal/mcp           # schema, permission, confirmation, idempotency, auth tests
```

The server is wired in `cmd/api` by `mcp.New(mcp.Config{Backend, Authenticator, ...}).Handler()` mounted at `/mcp` through Fiber's net/http adaptor, with `MetadataHandler()` at `/.well-known/oauth-protected-resource`. `Backend` is implemented over the service layer; `Authenticator` wraps the API's OIDC verifier.

Environment: `MCP_RESOURCE_URL` (public URL of `/mcp`, advertised in the metadata), `OIDC_ISSUER`, optional `MCP_CONFIRM_KEY` (32+ bytes; a random key per process is used when empty, so confirmation tokens do not survive a restart, which only means asking again).

## Example prompts

Prompts that work well once the server is connected. Each maps to one or two tools.

| Prompt | Tools used |
|---|---|
| "What is waiting for me?" | `my_pending_approvals` |
| "Show me PF-2026-0142 and who still has to approve it." | `get_request` |
| "Find requests from the Technology department that are still pending." | `search_requests` |
| "What has the finance system cost us in total?" | `spend_summary` with `group_by: project` |
| "How much did we spend on the Mining Indaba trip?" | `spend_summary` with `group_by: trip` |
| "Break down spend by department." | `spend_summary` with `group_by: department` |
| "Approve the partner request." | `approve` (preview, your yes, then confirm) |
| "Reject PF-2026-0150 because the quote has expired." | `reject` with a reason (preview, your yes, then confirm) |
| "Show me the request from the People team about restructuring." | `search_requests` and `get_request`. A restricted request you may not see is reported as not found. |
