# ADR: OpenID Connect, Keycloak for the demo and Microsoft Entra for production

Status: accepted, 8 Dec 2026. Scope: `apps/api` auth, `deploy/keycloak`.

## Context

Nadia: "please don't give me another password. It should just know who I am." Orvane is a company with its own IT, so single sign-on through its directory is the baseline. Reviewers also need to sign in as different people without a tenant.

## Decision

- Preflight speaks OpenID Connect with the authorization code flow and PKCE. It stores no passwords.
- Keycloak runs in the demo, with one seeded user per person and role. The realm is generated from `docs/demo-users.csv`.
- Production points `OIDC_ISSUER` at Microsoft Entra. Nothing else in the code changes.
- Sessions are a signed httpOnly cookie. API clients and MCP use bearer access tokens from the same issuer.
- A user must exist in Preflight before first sign-in. SCIM from Entra creates, updates and deprovisions them.

## Why not build sign-in

A password system is a liability for a finance tool. OIDC gives multi-factor authentication, conditional access and leaver handling from the directory Orvane already runs.

## Cost

Keycloak adds a container and about 90 seconds to a cold start. Demo passwords are all `preflight` and demo mode must be off in a real deployment.
