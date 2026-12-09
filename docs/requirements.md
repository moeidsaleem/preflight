# Preflight (Orvane spend approvals): requirements

Source: the kickoff call (timestamps) and the written brief. Written 8 Dec 2026.

## A. What the brief asks (hard rules)
| # | Requirement |
|---|---|
| B1 | Backend in Python, Java, C# or Go (we chose Go, Fiber v3). Everything else free choice. |
| B2 | Hosted and usable by them. Free tier is fine. |
| B3 | Built and hosted as for a real company with its own IT, security, finance and audit teams. |
| B4 | First version: link to the running system, source access, and a way to use it as different people. |
| B5 | Repo access for the reviewer (GitHub collaborator invite). |
| B6 | Final version: same as B4 plus a one-page note: built, assumed, left out and why, next. |
| B7 | Questions to Nadia allowed (the stakeholder mailbox). I worked from the call alone and wrote a default for every open question; the questions go with this version. |

They judge: turning a conversation into software, decisions nobody made for us, handling change, and whether Orvane could run and rely on it.

## B. What the call asked for
| # | Requirement | Source | Our reading |
|---|---|---|---|
| R1 | Request raised before any spend | Nadia 0:45 | Core flow: draft, submit, approve, then spend. |
| R2 | Line manager approves | Nadia 1:00 | Manager comes from the directory. |
| R3 | COO approves big ones; about 5,000, draft policy, travel differs, will change | Nadia 1:00, Tom 1:24, 1:35 | Thresholds in a versioned policy table, in USD, per category. |
| R4 | IT approves every IT item, even small | Nadia 1:05, Tom 1:10 | Ambiguous who: IT lead (Daniel) or Nadia. Default: IT approver role. |
| R5 | Finance sees everything approved, paid and unpaid; releases payment when invoice arrives | Tom 1:41 | Finance view, mark paid with invoice reference. |
| R6 | Quote attached, unless none exists (visa fee) | Tom 2:13, Nadia 2:18 | Quote required, or a "no quote" reason. |
| R7 | Dashboard: what waits for me, plus the whole picture (e.g. IT spend) | Nadia 2:29, 7:03 | Inbox plus spend overview. |
| R8 | Transparent, but some data sensitive; heads see their own | Nadia 2:37-2:45 | Role and department scoped visibility, sensitive flag. |
| R9 | Tag each request to a project (IT) or a trip (travel); total per project or trip | Nadia 2:55-3:26 | Projects and trips as managed lists with roll-ups. |
| R10 | Proper categories; Tom sends list "this week" | Tom 3:32 | Editable list, placeholder seed. Arrives later: change test. |
| R11 | Manager notified by email or Teams; "can't say they didn't see it" | Tom 3:40, Nadia 3:44 | Email (and Teams), read tracking, reminders, escalation. |
| R12 | No new password; uses normal login | Nadia 3:50 | SSO (OIDC; Microsoft Entra in production). |
| R13 | Works on the phone, between meetings | Nadia 3:59 | Mobile-first, one-tap approve from email link. |
| R14 | Cover when COO is away; "not just anyone" | Nadia 4:11 | Time-boxed delegation to an allowed list; "on behalf of" in audit. |
| R15 | Mostly USD; sites pay local currency | Tom 4:24 | Amount in local currency, USD at locked rate. |
| R16 | Whole company incl. sites, about 120, monthly joiners and leavers | Nadia 4:33, Tom 4:41 | Directory sync (SCIM), leaver handover. |
| R17 | Requester reports to COO: no double approval | Nadia 4:48-5:00 | Same approver in two steps: one click. |
| R18 | Auditors in January: who approved what and when | Tom 5:03 | Append-only, tamper-evident audit log with export. |
| R19 | Rejection needs a reason ("sometimes I just want to say no") | Tom 5:17, Nadia 5:22 | Required reason, quick preset reasons. |
| R20 | Approved amount cannot be changed silently; quotes do change | Tom 5:43-5:53 | Locked amount; revisions with tolerance and re-approval. |
| R21 | One-word name | Nadia 5:31 | Preflight. |
| R22 | Looks nice, clean, not like the accounting system | Nadia 6:13-6:22 | Modern UI. |
| R23 | See something rough this week | Nadia 5:58 | Fast first version. |

## C. Raised but left open in the call
| # | Topic | Source | Proposal |
|---|---|---|---|
| O1 | AI reads the invoice and matches it | Nadia 1:54; Daniel: "later" | Build: quote and invoice extraction plus matching. |
| O2 | Recurring subscriptions and retainers | Tom 6:27; Daniel: "come back to that" | Approve full term value once; renewal reminder creates a new request. |
| O3 | Who covers for Nadia | Nadia 4:11; "Daniel, you figure it out" | Named delegates, set dates, allowed list. |
| O4 | Policy thresholds and travel limits | Tom 1:24 | Configurable; seeded 5,000 USD, travel limit separate. |

## D. Not said, but a real company needs it
- Total commitment counts: the trigger was a three-year contract, so thresholds apply to the full contract value, not the monthly price.
- Split purchases to dodge the threshold get flagged.
- Nobody approves their own request; whoever marks it paid is not the requester.
- Any approver can be away, not only Nadia: reminders, then escalation.
- Leavers: pending approvals move to their manager; their open requests get an owner.
- Withdraw or cancel a request; spend that already happened (emergency) is flagged as after the fact.
- Exchange rate locked at approval; the paid amount may differ and is recorded.
- Org chart and managers come from the directory, not typed in.
- Data kept for audit; exports for auditors.
