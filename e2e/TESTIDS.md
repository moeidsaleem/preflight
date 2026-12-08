# data-testid contract between apps/web and e2e/

If a name here is wrong or missing in apps/web, tell infra (or edit the spec). Selectors never use CSS classes or copy text except where noted.

| Area | test ids |
|---|---|
| Routes | `/sign-in`, `/inbox` (approvals), `/requests/new` (wizard), `/requests/:id`, `/dashboard`, `/finance`, `/projects`, `/delegation`, `/admin`, `/audit`, `/demo`, `/approve/:token` (email link) |
| Shell | `user-menu`, `signout`, `nav-home`, `nav-new`, `nav-inbox`, `nav-dashboard`, `theme-toggle` (sets `html[data-theme]`), `lang-toggle` (options role=option), `offline-banner`, `queued-count` (text = count; absent at 0) |
| Wizard | `wizard`, `wizard-category`, `wizard-title`, `wizard-amount`, `wizard-currency`, `wizard-quote-input` (file input), `wizard-no-quote-reason`, `wizard-sensitive`, `wizard-next`, `wizard-submit`, `ai-prefill`, `usd-at-locked-rate`, `route-preview` |
| Request | `approval-rail`, `rail-step` (attr `data-status`: waiting/pending/approved/rejected/skipped), `request-status`, `consequence-line`, `revisions-diff` |
| Approvals | `approval-card`, `slide-track` (attr `data-direction` ltr/rtl), `slide-approve` (drag handle), `approve-button` (desktop), `reject-button`, `reject-reason`, `reject-reason-error`, `reject-confirm`, `undo-toast`, `all-clear` |
| Dashboard | `dashboard`, `spend-map` (attrs `data-total-usd-minor`, `data-motion`=reduced|full), `spend-map-table` (attr `data-total-usd-minor`) |
| Finance | `finance-pipeline`, `finance-row`, `mark-paid`, `invoice-ref`, `mark-paid-confirm`, `invoice-upload`, `match-confirm` |
| Audit | `audit-row`, `audit-verify`, `chain-status`, `audit-export` |
