# Seed data (single source for API seed, Keycloak realm, e2e and screenshots)

All demo passwords: `preflight`. Handles `first.last` (e.g. nadia.frost), emails `first.last@orvane.example`. Keycloak realm `preflight`, clients `preflight-web` (public, PKCE) and `preflight-mcp`. Demo users also listed in docs/DEMO-USERS.md and docs/demo-users.csv (core owns).
Orvane Group: HQ Dubai (JLT), ~120 people (seed ~40 named users + SCIM-created extras), commodities trading and mineral processing, DRC and Central/East Africa.

## Sites (code, city, country, currency, lat, lon)
DXB Dubai HQ AE AED 25.07 55.14 (is_hq) · LUB Lubumbashi CD CDF -11.66 27.48 · KWZ Kolwezi CD CDF -10.71 25.47 · DAR Dar es Salaam TZ TZS -6.79 39.21 · NBO Nairobi KE KES -1.29 36.82 · JNB Johannesburg ZA ZAR -26.20 28.05 · KIN Kinshasa CD CDF -4.44 15.27

## Departments
Executive, Finance, Technology, Operations, Trading, People, Legal and Compliance

## People (role keys per openapi Role)
| Name | Title | Dept | Site | Manager | Roles |
|---|---|---|---|---|---|
| Nadia Frost | COO | Executive | DXB | (none; CEO not modelled) | coo, manager, dept_head |
| Tom Becker | Head of Finance | Finance | DXB | Nadia | finance, dept_head, manager |
| Daniel Reyes | Technology Lead | Technology | DXB | Nadia | dept_head, manager |
| Omar Haddad | Chief of Staff | Executive | DXB | Nadia | manager (allowed delegate for Nadia) |
| Priya Nair | Director of Operations | Operations | DXB | Nadia | manager, dept_head (reports to the COO: the "COO not asked twice" case) |
| Sofia Marin | Finance Analyst | Finance | DXB | Tom | finance |
| Karim Saleh | Systems Administrator | Technology | DXB | Daniel | admin |
| Elena Petrova | Internal Auditor | Legal and Compliance | DXB | Nadia | auditor |
| Fatima Al Zaabi | Head of People | People | DXB | Nadia | manager, dept_head |
| Amara Okafor | Site Manager, Kolwezi | Operations | KWZ | Priya | manager |
| Joseph Mwangi | Country Lead, Kenya | Trading | NBO | Nadia | manager, dept_head |
| Lucas Mbeki | Process Engineer | Operations | LUB | Amara | (requester) |
| Grace Kimaro | Logistics Coordinator | Operations | DAR | Priya | (requester) |
| Hassan Idris | Commodity Trader | Trading | DXB | Joseph | (requester) |
| Mia Fontaine | Compliance Officer | Legal and Compliance | DXB | Nadia | manager |
| plus ~25 more requesters across sites (generated, deterministic) | | | | | |

Delegation: one active seed delegation, Nadia away with Omar covering (ends in 3 days), so "on behalf of" is visible.

## Categories (placeholder: Tom sends the real list; admin can replace it)
IT and Software (is_it, requires project) · IT Hardware (is_it) · Travel (requires trip) · Professional Services · Site Equipment · Logistics and Freight · Training · Facilities · Marketing and Events · Other

## Projects / trips
Projects: ATLAS Finance System (Technology, budget 250,000) · KOLWEZI Plant Connectivity (Technology, 90,000) · LUB Tailings Reprocessing Study (Operations, 400,000) · PEOPLE HRIS Replacement (People, 60,000)
Trips: Mining Indaba Cape Town (Joseph) · Kolwezi Site Visit Q1 (Amara) · DXB to NBO Trading Mission (Hassan)

## Policy v1 (seed)
coo_threshold_usd_minor 500000, travel_threshold_usd_minor 200000, delegate_cap_usd_minor 2500000, split_window_days 30, reminder_hours 24, escalation_hours 48, hold_to_confirm_usd_minor 500000, quote_required true. Policy v2 seeded later by the e2e "change test" (COO threshold to 7,500).

## FX (usd_per_unit, demo values)

The seed publishes these as month-end rates for the months before the day it runs. They are demo values, not market rates.
AED 0.2723 · CDF 0.00035 · TZS 0.00039 · KES 0.00775 · ZAR 0.0560 · USD 1

## Requests
~45 requests across all states, deterministic (seeded RNG), including: a three-year IT contract (monthly price under threshold, total over it), a split-purchase pair, an after-the-fact emergency, a sensitive request (People), a recurring SaaS with renewal date, an amount revision inside tolerance (Finance ack) and above tolerance (re-run), a rejected one with reason, a paid one with invoice ref, a Priya request (manager is COO: skipped step), and requests from every site in local currency.
Seed writes through the same domain commands as the API (so audit chain and events are real), with a fixed clock.
