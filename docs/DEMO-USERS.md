# Demo users

Preflight has no passwords of its own. Everyone signs in through Keycloak (the stand-in for Microsoft Entra in this demo).
**Every demo user has the password `preflight`.** Email is `username@orvane.example`. The sign-in page of the app also lists
these people (`GET /api/v1/demo/people`), and each row there signs in with one click.

Orvane Group is fictional: head office in Dubai (JLT), sites in Lubumbashi, Kolwezi, Dar es Salaam, Nairobi, Johannesburg and Kinshasa.
All 120 people in the directory can sign in with the same password; these are the ones worth starting with.

| Username | Name | Role in Preflight | Site | Try this |
|---|---|---|---|---|
| `nadia.frost` | Nadia Frost, COO | COO, manager, head of Executive | Dubai | Approves from 5,000 USD (travel from 2,000 USD) and every IT item. Priya reports to her, so she is never asked twice. Omar covers while she is away. |
| `tom.becker` | Tom Becker, Head of Finance | Finance, head of Finance | Dubai | Sees everything approved, invoiced and paid. Publishes month-end rates; stands in above the cover limit while the COO is away. Records payment (never on his own request). |
| `sofia.marin` | Sofia Marin, Finance Analyst | Finance | Dubai | Second payer. Raise a request as Sofia and see Tom pay it, not her. |
| `daniel.reyes` | Daniel Reyes, Technology Lead | Manager, head of Technology | Dubai | Line manager of the technology team. IT items then go to the COO. |
| `karim.saleh` | Karim Saleh, Systems Administrator | Admin | Dubai | Policy versions, categories, people and roles, who may cover for whom, dead letters, SCIM status. Demo tools: tamper with an audit row and put it back. |
| `elena.petrova` | Elena Petrova, Internal Auditor | Auditor | Dubai | Search and export the audit log, verify the hash chain. Cannot read restricted requests, only who did what and when. |
| `omar.haddad` | Omar Haddad, Chief of Staff | Manager, covering for Nadia | Dubai | Decides on Nadia's behalf while her delegation is active. The record says "on behalf of". |
| `priya.nair` | Priya Nair, Director of Operations | Manager, head of Operations | Dubai | Reports to the COO. Raise something over 5,000 USD: Nadia approves once and both steps are done. |
| `emmanuel.kabila` | Emmanuel Kabila, Site Manager, Lubumbashi | Manager | Lubumbashi | First approver for Leila and Lucas. Approve from a phone with the slide control. |
| `amara.okafor` | Amara Okafor, Site Manager, Kolwezi | Manager | Kolwezi | Raise a large trip or a plant purchase and watch it climb to the COO. |
| `leila.haddad` | Leila Haddad, Site Administrator | Requester | Lubumbashi | Pays in Congolese francs. Raise an IT request with a quote; the dollar value is locked at submission. |
| `lucas.mbeki` | Lucas Mbeki, Process Engineer | Requester | Lubumbashi | A plain requester: raise, track, record a lower amount or raise a new request after approval. |
| `grace.kimaro` | Grace Kimaro, Logistics Coordinator | Requester | Dar es Salaam | Pays in shillings. Freight and port charges. |
| `hassan.idris` | Hassan Idris, Commodity Trader | Requester | Dubai | Trips and travel. Raise two similar purchases from one vendor in a week and watch the second be flagged as a split. |
| `joseph.mwangi` | Joseph Mwangi, Country Lead Kenya | Manager, head of Trading | Nairobi | Approves the traders. Owns the Mining Indaba trip with four travellers. |
| `fatima.alzaabi` | Fatima Al Zaabi, Head of People | Manager, head of People | Dubai | Sees her department's requests and no other's. |
| `mia.fontaine` | Mia Fontaine, Compliance Officer | Manager, head of Legal and Compliance | Dubai | A second head of department, to check each head sees only their own. |

## The seeded situation

- Policy: the COO approves from 5,000 USD of total commitment, travel from 2,000 USD; nothing above an approved amount; cover limit 25,000 USD. Publish a new version as Karim and new requests follow it; old ones keep theirs.
- 58 requests in every state: draft, submitted, in review, changes requested, approved, revision pending, invoiced, paid, closed, rejected, withdrawn and cancelled.
- Worth finding: a three-year contract (36,000 USD, the monthly price is 1,000), a split purchase pair, an after-the-fact emergency repair, requests restricted before the flag was parked, recurring subscriptions with a renewal date, a revision inside tolerance waiting for Finance, one above tolerance running approval again, and the Mining Indaba trip with four travellers.
- Nadia is "away": Omar covers her for three more days, and a decision already carries "on behalf of".
- Exchange rates (USD per unit; the seeded month-end rates are demo values, not market rates): AED 0.2723, CDF 0.00035, TZS 0.00039, KES 0.00775, ZAR 0.0560.

The full list is in `docs/demo-users.csv`; the Keycloak realm (`deploy/keycloak/realm-preflight.json`) is generated from the seeded directory, so every person in it can sign in.
