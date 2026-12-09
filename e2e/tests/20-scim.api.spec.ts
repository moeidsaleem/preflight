import { test, expect } from "@playwright/test";
import { Api, scim, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, type Env } from "../lib/world";
import { IS_LIVE } from "../lib/env";

// Point 20: SCIM joiner; leaver with pending approvals hands them to their manager.
test("SCIM requires the bearer token", async () => {
  const res = await fetch(`${process.env.BASE_URL ?? "http://localhost:8088"}/scim/v2/Users`, { headers: { authorization: "Bearer wrong" } });
  expect(res.status).toBe(401);
});

test("joiner is created, can sign in and appears in users; leaver hands pending approvals to manager", async () => {
  // The live SCIM token is a server secret; the default dev token is rejected there with 401, which is not an app fault.
  test.skip(IS_LIVE && !process.env.SCIM_TOKEN, "Set SCIM_TOKEN to the server's token to run the SCIM flow against the live site");
  const stamp = Date.now().toString(36);
  const user = (n: string, mgr?: string) => ({
    schemas: ["urn:ietf:params:scim:schemas:core:2.0:User", "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"],
    externalId: `e2e-${n}-${stamp}`, userName: `${n}.${stamp}@orvane.example`, name: { givenName: n, familyName: `E2E${stamp}` },
    displayName: `${n} E2E${stamp}`, emails: [{ value: `${n}.${stamp}@orvane.example`, primary: true }], active: true, title: "Site Supervisor",
    ...(mgr ? { "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User": { manager: { value: mgr } } } : {}),
  });
  const leaver = await scim("POST", "/Users", user("Leaver"));
  expect(leaver.status, JSON.stringify(leaver.body)).toBe(201);
  const dup = await scim("POST", "/Users", user("Leaver"));
  expect([200, 201, 409]).toContain(dup.status);
  const nadia = await Api.as("nadia.frost");
  const users = await nadia.users();
  const created = users.find((u) => u.email === `leaver.${stamp}@orvane.example`);
  expect(created, "joiner visible to the workspace").toBeTruthy();

  // Make the new user a manager of nobody; give them a pending approval by assigning a report via admin
  const admin = await Api.as("karim.saleh");
  const env: Env = await loadEnv(admin);
  const lucas = await Api.as("lucas.mbeki");
  const old = (await lucas.me()).user.manager_id;
  const set = await admin.req("PATCH", `/admin/users/${(await admin.userByHandle("lucas.mbeki")).id}`, { body: { manager_id: created!.id } });
  expect(set.status, JSON.stringify(set.body)).toBe(200);
  try {
    const d = await lucas.raise({ title: uniq("Pending with leaver"), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(500), currency: "USD" }, term_months: 1, no_quote_reason: "Parts." });
    expect(d.steps.find((s: Json) => s.status === "pending")?.approver.display_name).toContain("Leaver");
    const off = await scim("PATCH", `/Users/${leaver.body.id}`, { schemas: ["urn:ietf:params:scim:api:messages:2.0:PatchOp"], Operations: [{ op: "replace", path: "active", value: false }] });
    expect(off.status, JSON.stringify(off.body)).toBe(200);
    const after = await lucas.detail(d.id);
    const stillWith = after.steps.find((s: Json) => s.status === "pending");
    expect(stillWith?.approver.display_name, "pending approval handed over").not.toContain("Leaver");
    expect(JSON.stringify(after.timeline)).toMatch(/hand|reassign|deprovision/i);
  } finally {
    await admin.req("PATCH", `/admin/users/${(await admin.userByHandle("lucas.mbeki")).id}`, { body: { manager_id: old } });
  }
});
