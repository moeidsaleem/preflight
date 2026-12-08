# Lighthouse, mobile

Run on 8 Dec 2026 against the local stack (`make dev`, `make seed`), Lighthouse 12, mobile emulation, simulated slow 4G and 4x CPU slowdown (the default mobile profile). Signed-in pages were measured as `nadia.frost` (COO) with a real Keycloak session cookie. Reports: the `.report.html` and `.report.json` files in this folder. Reproduce with `make lighthouse` (set `BASE_URL` for the live site).

| Page | Performance | Accessibility | Best practices | SEO | LCP | TBT | CLS |
|---|---|---|---|---|---|---|---|
| Sign in `/sign-in` | 91 | 100 | 100 | 100 | 3.1 s | 0 ms | 0 |
| Docs `/docs/` | 99 | 100 | 100 | 100 | 1.6 s | 0 ms | 0 |
| Home `/` | 80 | 100 | 100 | 100 | 4.4 s | 100 ms | 0.038 |
| Inbox `/inbox` | 81 | 100 | 100 | 100 | 4.3 s | 30 ms | 0 |
| Dashboard `/dashboard` | 76 | 100 | 100 | 100 | 4.1 s | 290 ms | 0.044 |
| Finance `/finance` | 79 | 100 | 100 | 100 | 4.4 s | 100 ms | 0.014 |

Reading the numbers: accessibility and best practices are 100 on every page and there are no console errors. Performance on the signed-in screens is bounded by LCP, which is the Morning Brief sentence: it renders only after the first API call returns, behind the app's JavaScript (about 370 KiB transferred in total, 74 KiB of it unused on that route). The 2.0 s LCP target in the build spec is not met on the signed-in screens under this throttling profile; the sign-in page and docs are the closest. Candidate fixes: server-side render the brief into the HTML, inline the critical route data, and split the dashboard's 3D chunk further.
