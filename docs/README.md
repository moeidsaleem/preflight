# Preflight documentation

This folder is the single source of truth for the docs. GitHub renders it as plain Markdown. The site at https://preflight.atrix.dev/docs is built from the same files by `apps/docs` (Astro Starlight). There are no copies.

## Sections

1. [Overview](overview.md) and the [60-second tour](tour.md)
2. [Requirements traceability](traceability.md)
3. User guides: [requester](guides/requester.md), [line manager](guides/line-manager.md), [IT approvals](guides/it-approver.md), [COO](guides/coo.md), [Finance](guides/finance.md), [admin](guides/admin.md), [auditor](guides/auditor.md)
4. [Architecture](architecture.md)
5. [API reference](api-reference.md), [events reference](events-reference.md), [MCP tools](mcp.md)
6. [AI](ai.md)
7. [Operations](operations.md) and the [runbook](runbook.md)
8. [Testing](testing.md)
9. [ADRs](adr/README.md), [assumptions](ASSUMPTIONS.md), [open questions](open-questions.md), [the one-page note](note.md), [changelog](changelog.md)
10. [Demo guide](demo.md) and [demo users](DEMO-USERS.md)

## Build the site

```bash
cd apps/docs
pnpm install --ignore-workspace
npx playwright install chromium     # needed once, Mermaid diagrams render at build time
pnpm build                          # sync, generate, astro build, post-build checks
pnpm check                          # link check, section check, traceability check
pnpm preview                        # http://localhost:4321/docs/
```

`apps/docs` is its own pnpm project and is not part of the root workspace.

## What is generated

Do not edit the blocks between `<!-- name:start -->` and `<!-- name:end -->` markers. `pnpm build` rewrites them.

| Block | Source |
|---|---|
| Requirements table | `docs/requirements.md`, `docs/traceability.yaml`, OpenAPI, test names |
| ERD and column tables | `apps/api/db/migrations/*.sql` |
| API operations table | `packages/contract/openapi.yaml` |
| Events tables | `packages/contract/asyncapi.yaml` |
| Environment variable table | `deploy/.env.example` |
| ADR index | `docs/adr/*.md` |
| Test results | `docs/testing-results.json` |

## Serving the built site (for the Dockerfile)

The build output is `apps/docs/dist`, built with `base: '/docs'`. Every file in it is served under `/docs/` on the app host, so `dist/overview/index.html` is `https://preflight.atrix.dev/docs/overview/`. `dist/api/index.html` is the interactive API reference. The Go binary or the image must serve `apps/docs/dist` under `/docs`. The image build copies a prebuilt `apps/docs/dist` (made by `make docs`) to `/srv/docs`, and the app serves it at `/docs` (`DOCS_DIR`).

## Writing rules

Short plain sentences. No marketing words. No em dashes. Say what is built. Say what is left out and why.
