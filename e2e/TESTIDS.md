# Selectors the Playwright suite relies on

Specs use `data-testid` for controls and ARIA roles and names elsewhere. These are the ids that exist in `apps/web` today and that `e2e/tests/*.ui.spec.ts` read. Keep them when refactoring.

| Area | Ids |
|---|---|
| Routes | `/sign-in`, `/inbox`, `/requests/new`, `/requests/:id`, `/dashboard`, `/finance`, `/projects`, `/delegation`, `/admin`, `/audit`, `/demo`, `/action/:token` (email link) |
| Shell | `user-menu`, `signout`, `nav-new`, `lang-toggle`, `theme-toggle` (sets `html[data-theme]`), `offline-banner`, `queued-count`, `notifications` |
| Wizard (order: category, project, quote, amount, review) | `wizard`, `wizard-category` (attr `data-code`), `#target` (project combobox), `wizard-quote-input`, `ai-prefill`, `wizard-no-quote-reason`, `wizard-title`, `wizard-amount`, `wizard-currency`, `usd-at-locked-rate`, `wizard-sensitive`, `wizard-next`, `route-preview`, `wizard-submit` |
| Request | `approval-rail`, `request-status`, `consequence-line`, `revisions-diff`, `revise-outcome`, `covering-banner` |
| Inbox | `approval-card`, `approve-button` (desktop), `hold-button` (above the hold threshold), `slide-track` (attr `data-direction`), `slide-approve` (phone), `reject-button`, `reject-reason`, `reject-reason-error`, `reject-confirm`, `undo-toast`, `all-clear` |
| Dashboard | `dashboard`, `spend-map`, `map-total`, `spend-map-table` |
| Finance | `finance-pipeline`, `mark-paid`, `invoice-ref`, `mark-paid-confirm`, `invoice-upload`, `match-confirm` |
| Audit | `audit-verify`, `chain-status`, `audit-export` |

API-level specs (`*.api.spec.ts`) use a Keycloak direct-grant token for the demo persona (client `preflight-mcp`) and call `/api/v1`, `/scim/v2` and `/mcp` directly.
