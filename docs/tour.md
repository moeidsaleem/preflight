# 60-second tour

1. **Sign in.** Open the app. The sign-in goes to Keycloak, which stands in for Microsoft Entra. Pick any demo person from the switcher. All demo passwords are `preflight`. See [Demo users](DEMO-USERS.md).
2. **Raise a request.** Sign in as a requester, such as Leila Haddad at Lubumbashi. Choose a category, a project or trip, enter an amount in Congolese francs, and attach a quote. The AI reads the quote and fills in supplier, amount and currency. USD is shown at the locked rate.
3. **See the route.** The Approval Rail shows the steps this request needs, and why. An IT request always has an IT step. A request above the threshold has a COO step.
4. **Approve on a phone.** The manager gets an email in Mailpit and a Teams payload. The email link opens a confirm screen. It never acts on its own. Slide to approve, with a five-second undo.
5. **Watch it move.** The rail fills as steps complete. If Priya, who reports to the COO, raises a request, Nadia approves once and both steps are done.
6. **Finance.** Tom or Sofia sees the request as approved, matches the invoice, and marks it paid with the invoice reference.
7. **Audit.** Elena opens Audit, verifies the hash chain, and exports CSV.

The full script with expected results for each step is the [Demo guide](demo.md).

## Screens

![Sign-in](../apps/docs/public/screenshots/signin-desktop-light.png)

*Sign-in.*

![Demo switcher](../apps/docs/public/screenshots/demo-switcher-desktop-light.png)

*Demo switcher.*
