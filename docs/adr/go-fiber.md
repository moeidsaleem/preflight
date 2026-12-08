# ADR: Go with Fiber v3 for the API

Status: accepted, 8 Dec 2026. Scope: `apps/api`.

## Context

The brief allows Python, Java, C# or Go for the backend. The system is small, must be easy to run, and handles money and approvals, so correctness and a simple deployment matter more than framework features.

## Decision

Go, with Fiber v3 for HTTP, `pgx` for Postgres, goose for migrations, River for background jobs and `log/slog` for logs. Domain rules are plain Go packages with no HTTP or database imports, so they are tested with tables and property tests.

## Why

- A static binary with a small memory footprint. The app container has a 256 MB limit.
- Strong typing for money and states. Integer minor units, no floats.
- Fast tests. The approval engine and state machine run in milliseconds.
- One language for API, workers, SCIM and MCP.
- Fiber v3 gives a small, fast router and middleware, and Go's `net/http` adapter lets the MCP SDK mount on it.

## Cost

Fiber is not `net/http` native, so some libraries need an adapter. The web team does not share the language with the API, so types cross the boundary through the OpenAPI contract.
