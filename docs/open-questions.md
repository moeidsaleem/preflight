# Open questions

The first version went out with questions and a default for each. Nadia has answered seven of them. Her words are quoted below, then what version 2 does with each. Anything added beyond her answer is marked **ours**.

## Answered

| # | Answered (Nadia) | What version 2 does |
|---|---|---|
| 1 Thresholds | "Yes, five thousand dollars for now. Tom will confirm, the matrix is still a draft, so just keep it easy to change. Travel is two thousand." | 5,000 USD in general, 2,000 USD for travel, held in a versioned policy that an administrator edits. |
| 3 Recurring spend | "Once for the year, with the annual total." | A subscription is judged on twelve months and approved once a year. |
| 4 Changes after approval | "Tom says once it's approved, it's approved. If the quote goes up they raise a new request." | Any increase is blocked. A new request is linked to the old one (**ours**: the link, and the old one being marked replaced). A decrease is recorded (**ours**). |
| 5 When you are away | "One person I pick, for the dates I'm away. Never delegated? Hmm, I hadn't thought about that. What do you suggest?" | One person for a date range, no allowed list. The never-delegated rules below are **our proposal** and wait for her yes. |
| 6 Who sees what | "Their department. Sensitive, park it for now." | Heads see their department. The sensitive flag is parked: gone from the screens and the API, while requests already restricted stay restricted. |
| 10 and 17 IT approver | "Me! Line manager first, then me for anything IT." | Line manager, then the COO, for every IT item. There is no separate IT approver. |
| 7 Currency | "Tom says whatever is reasonable. Month-end rate?" | **Ours**, on her suggestion: Finance publishes a month-end rate per currency and month; a request locks the latest one and shows its month. |

## Proposed, waiting for a yes

| Proposal | Default built |
|---|---|
| **Never delegated.** A person covering cannot approve what they raised, what pays them, or what comes from their own reporting line, and cannot change the policy, the thresholds or the delegation. | On. |
| **Cover limit.** Commitments above 25,000 USD wait for the person away. The COO's can also be decided by the Head of Finance while she is away. | On, 25,000 USD, editable policy data. |
| **Month-end rate.** Is month-end what Finance wants, and is it fine that a request uses last month's rate until the new one is published? | On. |

## Still open

| # | Question | Default used |
|---|---|---|
| 1 | Is the limit per request, or cumulative per supplier, project or contract? Can Tom send the matrix? | Per request on total commitment; split purchases flagged. |
| 2 | Should a multi-year contract that is not a subscription be approved on its total commitment? | Total commitment. |
| 8 | Tom's category list: which need a project or trip, which are IT, which never need a quote? | Placeholder list. Admin can replace it. |
| 9 | Who creates and closes projects and trips? One request per trip, or per traveller? | Admin and owners create them. A request covers one traveller. |
| 11 | Who approves the COO's own spend? | The Head of Finance, who covers the COO step too. |
| 12 | Email, Teams or both? Who is told when something is approved? | Both. The requester and Finance. |
| 13 | When the invoice is higher than approved by a small amount (bank charges, exchange), is it really a new request? | Yes. Nothing above the approved amount is paid. |
| 14 | What do auditors need, how long is data kept? | Read-only auditor role, CSV export, nothing deleted. |
| 15 | Is a rejection final? | They can raise a new request. |
| 16 | Which identity provider and cloud? Data residency? | Microsoft Entra. Single host in the demo. |
| 18 | Is a Teams webhook enough, or a Teams app with buttons? | A webhook. |
