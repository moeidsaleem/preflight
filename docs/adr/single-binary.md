# ADR: One binary serves the API, SCIM, MCP and the web app

Status: accepted, 8 Dec 2026. Scope: `apps/api`, `deploy/Dockerfile`.

## Context

Orvane has a small IT team. Every extra service is something to deploy, version, secure and monitor.

## Decision

The built React app is embedded into the Go binary with `go:embed`. The same process serves `/api/v1`, `/scim/v2`, `/mcp`, the health endpoints and the app, with a single-page-app fallback. The documentation site is built separately and served from `/docs` out of a directory in the image.

## Why

- The API and the UI are always the same version.
- Same origin, so no CORS and no cookie configuration across hosts.
- One image, one health check, one thing to roll back.

## Cost

The web app cannot scale apart from the API. For about 120 users this does not matter. If it ever does, the static files can move to a CDN without changing the API.
