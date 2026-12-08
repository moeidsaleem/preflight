# ADR: Contract first, OpenAPI for HTTP and AsyncAPI for events

Status: accepted, 8 Dec 2026. Scope: `packages/contract`.

## Context

Several people built the server, the web app, the MCP tools and the docs at the same time. They need one thing to agree on.

## Decision

`packages/contract/openapi.yaml` (OpenAPI 3.1) describes every HTTP operation, and `asyncapi.yaml` (AsyncAPI 3) describes the domain events as CloudEvents. The web client types are generated from the OpenAPI file. The Go handlers are written by hand, and every response in the tests is validated against it, because the code generators do not cover OpenAPI 3.1 well. The API reference and the events reference in these docs are generated from the same files. Changes to the contract are additive once others depend on them.

## Why

- Both sides can work from day one. The web app does not wait for the server.
- Drift is a build error, not a surprise in production. The docs build fails when a requirement names an endpoint that is not in the contract.
- Auditors and integrators can read the contract without reading code.

## Cost

Someone must keep the file honest. Response validation in tests catches handlers that stray from it.
