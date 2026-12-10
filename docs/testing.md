# Testing

Tests are part of the product. The approval engine and the state machine were written test first. This page says how to run each suite, what it covers and what the latest run found.

## Latest results

<!-- test-results:start -->
| Suite | Command | Passed | Failed | Skipped | Date | Commit |
|---|---|---|---|---|---|---|
| Go unit and integration | `cd apps/api && go test ./...` | 378 | 0 | 1 | 2026-12-10 | `4108d66` |
| Docs build checks | `cd apps/docs && pnpm test` | 5 | 0 | 0 | 2026-12-10 | `4108d66` |
| Web unit and component | `pnpm --filter web test` | 41 | 0 | 0 | 2026-12-10 | `4108d66` |

Total: 424 passed, 0 failed.
<!-- test-results:end -->

Numbers are real counts from `apps/docs/scripts/run-tests.mjs`, which runs each suite and writes `docs/testing-results.json`. Go counts include table-driven subtests. A skipped test is one that needs a live external service, such as the real Claude API.

## Suites

| Suite | Command | What it covers |
|---|---|---|
| Go unit tests | `cd apps/api && go test ./...` | Money, approval engine routing, access rules, delegation, revisions, workflow table, AI validation and matching, MCP tools. |
| Go property tests | part of the above | `pgregory.net/rapid` on money (addition, allocation, conversion) and on route invariants. |
| Go integration tests | part of the above, needs Docker | Real Postgres 16 in a container (`testcontainers-go`) with the goose migrations applied: outbox relay, NATS delivery, dead letters, idempotency, audit chain, SCIM. |
| Contract checks | in the Go suite | Responses validated against `packages/contract/openapi.yaml`. |
| Web tests | `pnpm --filter web test` | Components and hooks. |
| End to end | `make e2e` | Playwright, the 26-point plan, as several roles at 1440 px and 390 px, light and dark. Runs against a local stack or `E2E_BASE_URL`. |
| Docs checks | `cd apps/docs && pnpm verify` | Markdown lint, spelling, traceability completeness, link check over the built site, sections present. |

## What the tests are named after

Engine tests carry the words from the call. Examples:

- `Priya: COO not asked twice (Priya reports to Nadia, 12,000 USD)`
- `Tom: five thousand exactly counts as big`
- `Tom: one cent under five thousand does not`
- `Nadia: not just anyone, Daniel is not on my list`
- `Tom: nobody approves their own request`

The [requirements table](traceability.md) links each requirement to the test names that prove it.

## State machine tests

The transition table in `apps/api/internal/domain/workflow/machine.go` is the only place that decides what may happen next. Tests generated from it try every state with every command. They check that terminal states have no exit, that every state is reachable from draft, and that the Mermaid diagram in `docs/state-machine.md` matches the table.

## Run order for a change

1. `go vet ./... && go test ./...` in `apps/api`.
2. `pnpm typecheck && pnpm test` at the root.
3. `make e2e` against the local stack.
4. `cd apps/docs && pnpm verify` when docs or the contract changed.

## Lighthouse (mobile)

Run on 8 December against the local stack with the default mobile profile (slow 4G, 4x CPU slowdown). Full table and reports: [docs/lighthouse](../docs/lighthouse/SUMMARY.md).

| Page | Performance | Accessibility | Best practices | LCP |
|---|---|---|---|---|
| Sign in | 91 | 100 | 100 | 3.1 s |
| Docs | 99 | 100 | 100 | 1.6 s |
| Home | 80 | 100 | 100 | 4.4 s |
| Inbox | 81 | 100 | 100 | 4.3 s |
| Dashboard | 76 | 100 | 100 | 4.1 s |
| Finance | 79 | 100 | 100 | 4.4 s |

Accessibility and best practices are 100 everywhere and there are no console errors. The 2.0 s LCP target is not met on the signed-in screens under this throttling. The cause and the candidate fixes are in the summary.

## What was not verified

See the list at the end of the [one-page note](note.md). Load tests were not run. The Lighthouse numbers above come from the local stack, not the live host.
