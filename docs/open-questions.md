# Open questions

Questions for Nadia and Tom that the call left open. These are the questions I am sending with this version; each has a default in [ASSUMPTIONS.md](ASSUMPTIONS.md). The most important are first.

| # | Question | Default used |
|---|---|---|
| 1 | **Thresholds.** Is 5,000 right, in which currency, and what is the travel number? Is it per request or cumulative per supplier, project or contract? Can Tom send the draft authority matrix? | 5,000 USD per request on total commitment, 10,000 USD for travel, split purchases flagged. |
| 2 | **Contracts.** Should approval be on the total commitment, not the annual value? | Total commitment. |
| 3 | **Recurring spend.** Approve once for the term, or monthly? Who notices a renewal? | Approve once. A renewal reminder opens a new request. |
| 4 | **Changes after approval.** Re-approve always, or only above a tolerance or a threshold? | Within 10 percent needs Finance acknowledgement. Above that, approval runs again. |
| 5 | **When you are away.** Who may stand in, for how long, with what limit? Should some approvals never be delegated? | Named delegate from an allowed list, for set dates, no limit. |
| 6 | **Who sees what.** "Heads see their own": by department, site or reporting line? What is sensitive? | Department. A sensitive flag limits to requester, approvers, Finance and the COO. |
| 7 | **Currency.** Which rate: day of request, day of invoice, or Finance's monthly rate? Where does the rate table come from? | Rate locked on the revision. Demo rates are invented. |
| 8 | **Categories.** Tom's list, which need a project or trip, which always need IT, which never need a quote? | Placeholder list. Admin can replace it. |
| 9 | **Projects and trips.** Who creates and closes them? One request per trip, or per traveller? | Admin and owners create them. A request covers one traveller. The trip rolls them up. |
| 10 | **IT approver.** One person or a team? A backup when they are away? | One person. Delegation covers absence. |
| 11 | **No manager above.** Who approves the COO's own spend? | The Head of Finance approves in their place, and covers the COO step too. |
| 12 | **Notifications.** Email, Teams or both? Who is told when something is approved? | Both. The requester and Finance are told. |
| 13 | **After approval.** Does the requester come back when the invoice arrives? What tolerance for matching? | No. Finance matches the invoice. Matching tolerates 5 percent. |
| 14 | **Auditors.** What do they need, how long is data kept, do they get read-only access? | An auditor role with read-only access. CSV export. Nothing is deleted. |
| 15 | **Rejected means final?** Can the requester resubmit, and does it link to the old one? | They can raise a new request. The link is not automatic. |
| 16 | **Hosting.** Which identity provider and cloud? Data residency for the sites abroad? | Microsoft Entra. Single host in the demo. |
| 17 | **Who is the IT approver?** The call said "IT always" and then looked at Tom. | An IT approver role, not the COO. |
| 18 | **Teams.** Is a webhook enough, or does Orvane want a Teams app with buttons? | A webhook. The card links to the confirm screen. |
