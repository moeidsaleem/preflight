# Design references and direction: spend-approval app (Orvane / Auremin take-home)

Researched 2026-12-08. Read-only: no sign-ups, no form submissions. Screenshots in `design/references/`.

Context that shapes the UI (from the kickoff call): Nadia (COO) approves only on her phone, between meetings and on flights; Tom (Finance) needs approved / paid / unpaid; spend tagged to **project** or **trip**; multi-currency (USD plus local at African sites, HQ on Dubai time); delegation while away; no double approval for direct reports; rejection needs a reason; amount changes after approval; recurring spend; auditors in January; SSO, "no new password"; "should look nice, not like the accounting system... something you'd actually want to open. Clean."

---

## 1. Screenshots captured

| File | What it shows | Why it matters |
|---|---|---|
| `01-linear-desktop.png` | Linear marketing hero with real app UI (1440) | Dim sidebar, warm near-black, quiet chrome, content-first |
| `02-linear-mobile.png` | Same at 390 | Big type scale collapses cleanly; product frame kept |
| `03-mercury-desktop.png` | Mercury marketing hero (1440) | Cinematic landscape, glass pill CTAs: the "brand moment" layer |
| `03-mercury-demo-dashboard-desktop.png` | Mercury public demo, Home (1440) | Superscript cents (`$5,216,471.18`), action pills, area chart, card widget |
| `04-mercury-demo-tasks-desktop.png` | Mercury demo, Tasks inbox (1440) | Approvals written as **sentences**; filter pills; Urgency / Due sort |
| `05-mercury-demo-approval-detail-desktop.png` | Mercury demo, overspend approval drawer | From→to rail, **consequence line** "$1,486.80 over if approved this month", Reassign / Approve overspend, inline comment with `@` and `Enter` hint |
| `06-mercury-demo-team-spend-desktop.png` | Mercury demo, Team Spend | "6 tasks need attention" ring, spend by category bars with 30D/90D, Budgets / Policies / Reimbursements cards |
| `07-mercury-demo-tasks-mobile.png` | Mercury demo, Tasks at 390 | **Anti-pattern**: responsive web truncates sentences and hides amounts. A COO cannot decide from this |
| `08-ramp-mobile.png` | Ramp home at 390 | Live odometer counters, dot-grid, lime accent, mono tabular figures |
| `09-ramp-expense-desktop.png` | Ramp expense page (1440) | SMS-native flow: "receipt matched, memo set, transaction complete" |
| `10-attio-desktop.png` | Attio hero with product (1440) | "Good morning, Alex" home, ask box, ⌘K Quick Actions, soft gradient wash |

The public **Mercury demo** (`demo.mercury.com`, no login) is the single most useful reference: a real, award-grade finance product with approvals, budgets and policies you can click through.

---

## 2. A note on award galleries

Awwwards / CSSDA / Godly reward **marketing sites**, not daily-use product UI. Searches for 2025-26 SOTD in "dashboard / web app / fintech" returned marketing sites only (e.g. Jeton, payments, SOTD 27 Jan 2025; Mastercard Business Outcomes, SOTD 16 Sep 2025; Breakthrough Energy by Resn, SOTD 15 Jan 2026). No product dashboard of note has won. Galleries for product UI craft are **Mobbin, Nicelydone, SaaSFrame**, plus the products themselves.

So "award-level" for this app means: marketing-site **craft** (type, motion, one memorable signature moment) applied with discipline to a tool people use daily. Put the showpiece on sign-in, empty states, inbox-zero and the dashboard hero, not on the approve button.

---

## 3. Reference teardown

### Linear: the benchmark for calm density
- **2026 refresh** ("A calmer interface for a product in motion", Mar 2026). Rule one: *"Don't compete for attention you haven't earned."* Navigation recedes and the sidebar is "a few notches dimmer". Rule two: *"Structure should be felt, not seen."* Fewer dividers, and the ones left are softened with rounded ends.
- Palette moved from cool blue-grey to a **warmer, less saturated grey**. Too warm "looked muddy", so they iterated on a hue/chroma/lightness token tool and exported the tokens to Figma as JSON.
- Smaller, fewer icons. Colored team icon backgrounds removed. A compact tab bar.
- **Mobile (Oct 2025)**: a custom "Liquid Glass" built from a blur, a gradient and a GPU specular highlight driven by a moving light source. Touch lifts an element. Variable blur at scroll edges. Refraction was dropped because it hurts legibility in dense UI. **With Increase Contrast on, glass gets solid outlines.** That is the right model: delight with an accessibility fallback.
- Keyboard-first throughout, with ⌘K, single-key actions and `J/K` navigation.
- *Take:* warm neutral greys, a dimmed nav, almost no dividers, a glass bottom bar on mobile with a contrast fallback.

### Mercury: the closest product to ours
- Custom Arcadia / Arcadia Display type at odd weights (~420-480). Purple-indigo accent, chosen to stand apart from bank blue and green. Light app, cinematic dark marketing.
- **Money typography**: cents set smaller and raised (`.18`). Balances at 28px / 500 / -0.5px tracking. Labels at 12px / 500 / +0.5px.
- **Tasks are sentences**: "Carry Beck requested that a purchase of $1,632.42 be drawn from the Software Subscriptions budget." They read like a colleague talking, not a ledger row.
- **Approval drawer**: a from→to rail (card → merchant), then the **consequence of approving** ("$1,486.80 over if approved this month"), then two buttons, then comments. The decision context sits beside the button.
- Team Spend: an attention ring, category bars with a 30D/90D toggle, and three summary cards. Approval rules: amount thresholds, department-lead steps, dual approval, and **separation of duties** (an approver already in the chain auto-fulfils their own step, which can be turned off). This is Nadia's "I'm not clicking twice."
- *Weakness:* mobile web (`07`) truncates the sentences and loses the amount. Our mobile view must put **amount + who + what + project** above the fold of every card.

### Ramp: speed as the brand
- Lime-yellow accent, TWK Lausanne (paid), a dot-grid motif, **live odometer counters** in mono numerals.
- On mobile, managers see **amount, reason and an approval recommendation**, with one-tap approve. Receipts are captured by SMS reply and matched automatically (`09`). "Ask Ramp" answers policy questions. Rules route by amount, department or vendor, and the AI Policy Agent can itself be an approver step.
- *Take:* show a **recommendation** ("Within policy · matches quote · under IT threshold") next to approve. Make receipt or quote capture conversational (email or Teams reply).

### Brex: pre-approved spend, the closest analogue to "request before you spend"
- **Spend limits** (per trip, per stipend) carry visible policy. Employees check "how much can I spend and on what" before buying, with no app switching. Tasks tab: one place for approvals and missing receipts. In-policy spend auto-approves; managers see only exceptions. Bulk approve and deny on desktop.
- *Take:* a **trip** in our app should behave like a Brex limit: one envelope, a policy summary, a live total for all travellers.

### Pleo / Spendesk / Payhawk: European spend tools
- **Pleo** merged Review into a single **To Do tab** (missing receipts, reimbursements, card activations). Budget-owner approval by cost centre. Reviewers cannot approve their own spend. Two-step team plus company review.
- **Spendesk** rebuilt mobile "from scratch" for on-the-go approve and deny of every request type, and for tracking your own claim status.
- **Payhawk** moved fund requests into the app to replace email and Slack asks. Its workflow designer routes by amount, category or org structure.
- *Take:* one **inbox** for everything that needs me. Self-approval is impossible by construction. Requesters see live status (no "did anyone see it?").

### Vercel (Geist): status, timelines, numerals
- Geist Sans and Geist Mono (OFL, on Google Fonts). Dense 12-14px UI on a 4px grid. `tabular-nums` everywhere. Hairline borders. 100ms transitions. Press feedback `scale(0.98)`. Skeleton shimmer instead of spinners.
- The **deployment timeline**: 10px status dots on a 2px connector, a duration per step, a total at the bottom, and a pulse on the active step. This maps almost one-to-one onto an **approval chain**.
- The new dashboard nav has a **floating bottom bar for one-handed mobile use**.
- *Take:* the approval rail pattern, a floating mobile bar, mono for amounts and IDs.

### Stripe: financial data display
- The chart summarizes and the table is the truth. Right-aligned tabular figures, muted gridlines, currency formatting everywhere. Lead with what needs action (revenue, success rate, disputes), not everything that exists.
- *Take:* every chart in our dashboards links to a filtered table. Amounts right-aligned, with ISO currency codes.

### Attio: modern data-heavy app that feels light
- Clean, Notion-like UI, praised for speed on large lists, a customizable data model and views, and keyboard navigation. Home is a greeting plus an ask box plus suggested prompts (`10`). ⌘K Quick Actions with visible shortcut hints. Soft gradient wash on white.
- *Take:* saved views ("IT · this quarter", "Mining conference trip") as first-class objects. Natural-language ask ("What has the finance system cost us in total?") is directly Nadia's question.

### Raycast: keyboard teaching
- A persistent bottom **action bar** shows the context's actions **with their shortcuts**, so users learn shortcuts passively. Compact Mode fades everything but the query. Consistent stroke icons. Treats >50ms as noticeable.
- *Take:* on desktop, the request drawer gets an action bar: `A` approve, `R` reject (reason required), `D` delegate, `⌘↵` comment.

### Notion Calendar (Cron): single-key speed
- Single-key commands (`C` create, `T` today), `?` opens a searchable shortcut list, works fully without a mouse.
- *Take:* `N` new request, `G then I` inbox, `?` cheat sheet.

### Family (wallet): delight budget
- Three principles: simplicity, fluidity, delight. Tokens tumble away with sound when deleted, ripple on QR screens, confetti on backup complete. (Wound down early 2026, but still the reference for mobile micro-interaction.)
- *Take:* spend the delight budget on **completion moments** (inbox zero, a request fully approved, paid), never on routine taps.

### Not reviewed in depth
Resend, Clerk (developer-tool polish, similar to Vercel), Arc (paused for Dia), Height (no longer a live reference). None changes the conclusions.

---

## 4. Approval UX patterns to adopt (from the spend tools)

1. **Inbox, not module menus.** One "Needs you" list across request types (Pleo To Do, Brex Tasks, Mercury Tasks).
2. **Card anatomy on mobile**: amount (large, tabular, local currency + USD equivalent) · requester avatar + name · what (one line) · project/trip chip · policy verdict · age/SLA. Never truncate the amount (see Mercury `07`).
3. **Decision context next to the button**: policy check, attached quote thumbnail, the consequence ("Takes *Finance System* to $212k of $250k budget"), and a recommendation (Ramp).
4. **Approval chain as a timeline** (Vercel dots): Requested → Line manager → IT (always for IT) → COO (≥ threshold) → Finance (paid). Steps auto-satisfied by separation-of-duties rules are shown as *"Skipped: Nadia already approved as line manager"* (Mercury). Delegate steps show *"Approved by Omar on behalf of Nadia (away 3-24 Jan)"*.
5. **Swipe has no standard direction.** Rydoo uses right = approve, Rindegastos uses left = approve, and Oracle customers asked for a confirm after swipe. So: use a **labelled slide-to-approve track** rather than a bare list swipe. Add **hold-to-confirm** above the COO threshold, an **undo toast** (5s), and mirror direction in RTL. Reject always opens a reason sheet with quick reasons ("Need a quote", "Wrong project", "Not now") plus free text. That covers "sometimes I just want to say no."
6. **Changes after approval**: show a diff chip ("$5,000 → $8,000 · +60%"). Above a tolerance this sends the request back into the chain, with the previous approval kept and struck through on the timeline.
7. **Notifications that can't be missed**: email/Teams with approve/reject deep links that land on the single card, already signed in through SSO.
8. **Finance view**: Approved → Invoice received → Paid as a 3-state pipeline. Unpaid ageing buckets. Mono amounts, ISO currency codes.
9. **Audit trail**: an immutable event list with actor, role, on-behalf-of, timestamp in the viewer's timezone with UTC on hover, and a field diff. Export to CSV/PDF for January.

---

## 5. Cross-cutting craft rules (any direction)

- **Numerals**: `font-variant-numeric: tabular-nums` and right alignment for amounts. Smaller cents (Mercury). Currency code before the amount in tables (`USD 4,200.00`, `NGN 1,250,000`), a symbol only in hero numbers. Odometer roll for totals that change.
- **Density**: 13-14px base in tables, 16px minimum on mobile inputs (avoids iOS zoom). 44px touch targets.
- **Motion**: 120-200ms UI, spring physics for sheets and cards (no bounce on finance data). Shared-element transition from inbox card to detail. Skeletons, not spinners. Everything honours `prefers-reduced-motion` (cross-fade fallback).
- **Light and dark**: token-based (`--bg`, `--surface`, `--text-1/2/3`, `--accent`, `--ok/warn/bad`). Status never colour-only: always icon + word.
- **RTL-ready**: CSS logical properties only (`margin-inline-start`, `inset-inline-end`). Timeline, slide-to-approve and chevrons mirror; checkmarks, charts' time axis and media controls don't. Wrap amounts and IDs in `<bdi>` / `unicode-bidi: isolate`. Western digits by default for finance, Eastern Arabic optional. Arabic font with matched x-height and weight (pairings below).
- **Accessibility**: WCAG 2.2 AA. All palettes below checked at ≥4.5:1 for text on background. Visible focus rings. Every gesture has a button equivalent. Charts carry a data table and an `aria` summary sentence.

---

## 6. Design directions

All fonts below are free: OFL, on Google Fonts. Contrast ratios computed against the page background (WCAG formula).

### Direction A: "Quiet Ledger" (Linear × Mercury lineage)

**Mood:** calm, warm, expensive-feeling restraint. A private bank's app, not an ERP. The craft is in the type, the numerals and the timing, not in decoration.

**Palette**
| Token | Light | Dark | Contrast (L / D) |
|---|---|---|---|
| bg | `#F7F6F3` warm paper | `#0E0E0C` warm ink | |
| text-1 | `#1A1A17` | `#EDECE8` | 16.1 / 16.4 |
| text-2 | `#5E5D57` | `#A3A29C` | 6.1 / 7.6 |
| accent (ink indigo) | `#2F4BC6` (white on it 7.1) | `#8EA2FF` | 6.6 / 8.1 |
| ok | `#1F7A4D` | `#4CC38A` | 4.9 / 8.7 |
| pending | `#946000` | `#E5A93B` | 4.9 / 9.3 |
| reject | `#B4232C` | `#FF7B72` | 6.0 / 7.7 |

**Type:** **Geist** (UI) + **Geist Mono** (amounts, IDs, audit), both with confirmed tabular figures. Arabic: **IBM Plex Sans Arabic**. Optional display alternative: **Inter Tight** for big hero numbers.

**Motion principles:** "felt, not seen". 150ms ease-out. Sheets on a critically damped spring. Amounts settle with a 300ms odometer roll. Nothing loops.

**Signature interaction: the Approval Rail.** A vertical timeline (Vercel dots, 2px connector) beside every request. Each approver's avatar slides into its slot as they approve, a skipped step folds away with its reason, and a delegate shows a small "on behalf of" ribbon. On mobile the rail collapses into a segmented progress pill on the inbox card ("2 of 3"). Approval completes with one satisfying motion: the rail fills to the bottom and the card lifts out of the inbox.

**Why award-level and still credible:** it is the Linear/Mercury playbook (the products designers screenshot and copy) taken further with a finance-specific signature. Nothing in it would worry an auditor. *Risk:* "too quiet", so the dashboard hero must carry the wow (see C's brief sentence or B's map as a module).

### Direction B: "Field Atlas" (the brand-native option)

**Mood:** operational, global, alive. Borrows the hiring company's own visual language: steel-blue mist, particle field, crosshair grid lines with `+` markers (see `design/auremin/home-1440-hero.png`). The app feels like it belongs to a company that moves commodities across Africa.

**Palette**
| Token | Light | Dark | Contrast (L / D) |
|---|---|---|---|
| bg | `#EEF2F5` mist | `#0B1015` night steel | |
| text-1 | `#23272B` graphite | `#E6EDF3` | 13.4 / 16.2 |
| text-2 | `#56606A` | `#9AA9B8` | 5.7 / 8.0 |
| accent (steel) | `#3B6690` | `#7FA8D1` | 5.4 / 7.7 |
| pending (sand) | `#A35A17` | `#E0A15E` | 4.6 / 8.6 |
| ok | `#2B7655` | `#5CC394` | 4.9 / 8.8 |
| reject | `#B3261E` | `#F2827A` | 5.8 / 7.5 |

**Type:** **Instrument Sans** (UI; variable width, crisp at small sizes) + **JetBrains Mono** or **IBM Plex Mono** for figures (verify Instrument Sans `tnum` before using it for amounts). Arabic: **Readex Pro** (built as a Latin+Arabic family, so weights match).

**Motion principles:** ambient, physical. A slow particle drift exists only on sign-in, empty states and the map, paused under reduced-motion. UI transitions stay short. Data points "arrive" with a short trail.

**Signature interaction: the Living Spend Map.** A dot-matrix map (HQ Dubai plus the operating sites) where each approved request pulses at its site. Projects and trips draw as **constellations**: the four travellers to the mining conference are linked dots with one total. Toggle by project, trip, department or category, with a 30/90/365-day scrubber. The `+` crosshair markers from the Auremin site become the hover reticle. Paired with an always-visible ranked table (the table is the truth, as at Stripe).

**Why award-level and still credible:** the map is genuinely useful (spend by site and currency is a real Orvane question) and it is the kind of hero Awwwards judges reward. It also shows the client their own brand language came through. *Risks:* the map must never be the only encoding (a table plus an `aria` summary are required). Keep WebGL off the approve path. Budget performance on low-end site laptops.

### Direction C: "Paper & Signal" (editorial finance)

**Mood:** an annual report you'd read for pleasure. Editorial serif numbers, generous whitespace, sentence-first UI (Mercury tasks taken further). Human and warm, the exact opposite of "the accounting system".

**Palette**
| Token | Light | Dark | Contrast (L / D) |
|---|---|---|---|
| bg | `#FBFAF7` | `#121110` | |
| text-1 | `#141414` | `#F2EFE9` | 17.7 / 16.4 |
| text-2 | `#5A5A55` | `#A8A39A` | 6.6 / 7.5 |
| signal (vermilion) | `#BF3A17` | `#FF7A55` | 5.3 / 7.3 |
| ok (deep green) | `#0F5F4A` | `#5FD1AE` | 7.3 / 10.1 |
| pending (ochre) | `#8A5A00` | `#E7B04A` | 5.7 / 9.6 |

Vermilion is used only for "needs you", never for errors. Errors use the icon + word + a darker red.

**Type:** **Instrument Serif** or **Newsreader** (display numbers and headlines; Newsreader has optical sizes) + **Inter** (UI, `tnum`, `cv11`, `ss01`) + **JetBrains Mono** (audit). Arabic: **Noto Naskh Arabic** for display, **IBM Plex Sans Arabic** for UI.

**Motion principles:** typographic. Numbers count up once on first view per day. Sentences reveal line by line (40ms stagger) on the brief only. Page transitions cross-fade like turning a page.

**Signature interaction: the Morning Brief + Swipe Deck.** Home opens with one generated sentence: *"Good morning, Nadia. 4 requests need you (USD 31,240). IT is 18% over plan on the Finance System project. Tom paid 12 invoices yesterday."* Every noun is a link to its filtered view. "Review 4" opens a full-screen **card deck**: one request per card, quote preview, policy verdict and consequence line, with a labelled slide-to-approve, hold-to-confirm above threshold, and tap-to-reject with a reason sheet. The deck ends in an inbox-zero moment: a quiet serif "All clear", plus the next item due.

**Why award-level and still credible:** editorial type on finance data is rare in product UI and memorable. The brief answers Nadia's "what is IT spending?" before she asks. The deck is the phone-between-meetings flow done properly. *Risks:* serif numerals need careful tabular use (use the serif only for hero figures, never in tables). Generated sentences must come from deterministic templates over the data, not free LLM text, for audit trust.

### Recommendation

Build **A as the system** (tokens, components, tables, approval rail) with **C's Morning Brief and Swipe Deck** as the mobile and home experience, and **B's Living Spend Map** as one dashboard module, if time allows after the first version. Each direction reads well on its own; the combination gives daily usability (A), a reason to open it (C), and a showpiece (B). For the 48-hour first version: A plus the brief sentence plus the mobile deck; the map is a v2.

---

## Sources

- Linear: [Behind the latest design refresh](https://linear.app/now/behind-the-latest-design-refresh) · [UI refresh changelog, Mar 2026](https://linear.app/changelog/2026-03-12-ui-refresh) · [Linear Liquid Glass](https://linear.app/blog/linear-liquid-glass) · [Mobile redesign, Oct 2025](https://linear.app/changelog/2025-10-16-mobile-app-redesign) · [How we redesigned the Linear UI](https://linear.app/blog/how-we-redesigned-the-linear-ui)
- Mercury: [Demo](https://demo.mercury.com) · [Navigating approvals](https://support.mercury.com/hc/en-us/articles/31277592110356-Navigating-approvals) · [Separation of duties](https://support.mercury.com/hc/en-us/articles/45985054591508) · [Bill Pay overview](https://support.mercury.com/hc/en-us/articles/28768945847316-Bill-Pay-overview) · [Design analysis (third-party)](https://blakecrosley.com/guides/design/mercury)
- Ramp: [Mobile app](https://ramp.com/mobile-app) · [Spend request approvals](https://support.ramp.com/setting-up-spend-request-approvals) · [Ramp mobile app help](https://support.ramp.com/ramp-mobile-app) · [Bakken & Bæck case](https://bakkenbaeck.com/case/ramp) · [Fonts in Use](https://fontsinuse.com/uses/56961/ramp-2023-campaign)
- Brex: [Mobile](https://www.brex.com/product/mobile) · [Expense management](https://www.brex.com/product/expense-management)
- Pleo: [Review and approval flow](https://pleohelp.freshdesk.com/en/support/solutions/articles/103000399369) · [New in Pleo, Oct](https://blog.pleo.io/en/new-in-pleo-october)
- Spendesk: [New mobile app](https://www.spendesk.com/en/blog/new-mobile-app) · Payhawk: [Multi-level approvals](https://payhawk.com/blog/introducing-multi-level-approval-flows) · [Requests and spending policies](https://payhawk.com/en-eu/blog/introducing-requests-and-spending-policies) · [Workflow designer](https://payhawk.com/blog/improve-expense-approvals-with-workflow-designer)
- Vercel: [Geist](https://vercel.com/geist) · [Dashboard navigation redesign](https://vercel.com/changelog/dashboard-navigation-redesign-rollout) · [Design analysis (third-party)](https://blakecrosley.com/guides/design/vercel)
- Raycast: [A fresh look and feel](https://raycast.com/blog/a-fresh-look-and-feel) · Notion Calendar: [Keyboard shortcuts](https://www.notion.com/help/notion-calendar-keyboard-shortcuts) · Attio: [G2 reviews](https://www.g2.com/products/attio/reviews) · Family: [UX write-up](https://news.lavx.hu/article/redefining-crypto-ux-how-family-wallet-masters-simplicity-fluidity-and-delight)
- Stripe and fintech numerals: [925 Studios Stripe breakdown](https://www.925studios.co/blog/stripe-dashboard-design-breakdown) · [Fintech dashboard examples](https://adminlte.io/blog/fintech-dashboard-design-examples/) · [Sessions 2025 updates](https://stripe.com/blog/top-product-updates-sessions-2025)
- Swipe conventions: [Rydoo](https://help.rydoo.com/hc/en-be/articles/8253765264156) · [Rindegastos](https://intercom.help/rindegastos/en/articles/12012949-app-how-to-approve-or-reject-expenses) · [Oracle community on accidental swipes](https://community.oracle.com/CustomerConnect/discussion/814338/can-you-disable-or-amend-the-swipe-feature-for-mobile-approvals)
- Awwwards: [Jeton](https://www.awwwards.com/sites/jeton) · [Digital product collection](https://www.awwwards.com/huyml/collections/digital-product/)
