# Admin guide

You keep the rules, the lists and the directory in order. You do not approve spend because of this role.

## Policy

**Admin, Policies** lists every version of the policy. Publishing creates a new version. Old versions are never edited. The policy holds:

- the COO threshold (5,000 USD in the seed) and the travel threshold (10,000 USD),
- the revision tolerance (10 percent),
- the split-purchase window (30 days),
- reminder and escalation hours (24 and 48),
- the hold-to-confirm amount,
- whether a quote is required.

New requests use the new version. Existing requests keep the version they were routed with. Every request records its policy version.

## Categories, projects and trips

- **Categories.** Replace the list when Tom sends his. Mark which categories are IT and which need a project or a trip.
- **Projects and trips.** Create them, name an owner, set a budget.

## Users and roles

- Directory data comes from SCIM in production and from the seed in the demo.
- Change a user's roles or manager when needed. Changes are audited.
- A leaver's pending approvals and open requests are handed to their manager at deprovisioning.

## Delegation allowed list

For each person who can delegate, choose who may cover for them. "Not just anyone" is this list.

## Notifications

Set the Teams webhook and the email sender. Reminder and escalation timing follow the policy. The log shows the payload of each message, including the Teams card.

## SCIM status

Shows the last sync, joiners, leavers and any error. See [Operations](../operations.md) for setup.

## Dead letters (the Queue tab)

If a consumer fails after retries, the event lands here. Inspect it, fix the cause and **Replay**. You can also rebuild the dashboard projections from the event log.

## Questions

**Can I edit an old policy?** No. Publish a new one.

**Can I delete an audit row?** No. Nothing can.

## Screens

![Policy versions](../../apps/docs/public/screenshots/admin-policy-desktop-light.png)

*Policy versions.*

![Categories](../../apps/docs/public/screenshots/admin-categories-desktop-light.png)

*Categories.*

![SCIM status](../../apps/docs/public/screenshots/admin-scim-desktop-light.png)

*SCIM status.*

![Dead letters and queue](../../apps/docs/public/screenshots/admin-queue-desktop-light.png)

*Dead letters and queue.*

