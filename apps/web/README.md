# apps/web

Vite + React 19 + TypeScript (strict), TanStack Router and Query, XState (request wizard), Tailwind 4 on the shared tokens in `packages/tokens`, Radix primitives restyled, Motion, React Three Fiber (lazy).

```bash
pnpm install
pnpm --filter @preflight/web dev            # http://localhost:5173, proxies /api to API_URL (default :8080)
VITE_MOCK=1 pnpm --filter @preflight/web dev  # no server needed: typed in-memory API with the Orvane demo data
pnpm --filter @preflight/web build          # dist/ is embedded by the Go binary
pnpm --filter @preflight/web test           # Vitest and Testing Library
pnpm --filter @preflight/web e2e:shots      # Playwright against mock mode: flows, axe, overflow, screenshots
pnpm --filter @preflight/web gen:api        # regenerate src/api/schema.d.ts from packages/contract
```

Live checks against a running stack (`make dev`, app on :8088): `API_URL=http://localhost:8088 pnpm --filter @preflight/web dev`, then `pnpm --filter @preflight/web exec playwright test -c playwright.live.config.ts`.

Screenshots for review are written to `docs/screenshots/web/` (`SHOTS_DIR` overrides).
