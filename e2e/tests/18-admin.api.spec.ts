import { test, expect } from "@playwright/test";
import { Api, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, type Env } from "../lib/world";

// Points 18, 19: policy versions apply to new requests only; categories editable by admin.
let admin: Api, req: Api, env: Env;
test.beforeAll(async () => { [admin, req] = await Promise.all([Api.as("karim.saleh"), Api.as("grace.kimaro")]); env = await loadEnv(req); });

test("18. a new policy version applies to new requests only; old requests keep theirs", async () => {
  const current = ((await admin.get("/admin/policies")).body as Json[]).find((p) => p.active)!;
  const before = await req.raise({ title: uniq("Policy test A"), category_id: cat(env, /^Training/).id, amount: { amount_minor: USD(6_000), currency: "USD" }, term_months: 1, no_quote_reason: "Course fee." });
  expect(before.policy_version).toBe(current.version);
  expect(before.steps.some((s: Json) => s.kind === "coo")).toBe(true);

  const raised = { ...current.config, coo_threshold_usd_minor: USD(7_500) };
  const v = await admin.post("/admin/policies", { config: raised, note: "e2e: COO threshold to 7,500" });
  expect(v.status, JSON.stringify(v.body)).toBe(201);
  try {
    const after = await req.raise({ title: uniq("Policy test B"), category_id: cat(env, /^Training/).id, amount: { amount_minor: USD(6_000), currency: "USD" }, term_months: 1, no_quote_reason: "Course fee." });
    expect(after.policy_version).toBe(v.body.version);
    expect(after.steps.some((s: Json) => s.kind === "coo" && s.status !== "skipped")).toBe(false);
    expect((await req.detail(before.id)).policy_version).toBe(current.version);
    expect((await req.detail(before.id)).steps.some((s: Json) => s.kind === "coo")).toBe(true);
  } finally {
    const restore = await admin.post("/admin/policies", { config: current.config, note: "e2e: restore" });
    expect(restore.status).toBe(201);
  }
  expect(((await req.post("/admin/policies", { config: current.config, note: "x" })).status), "staff cannot change policy").toBe(403);
});

test("19. admin edits categories; the new one is usable", async () => {
  const list = (await admin.categories()) as Json[];
  const name = "E2E Certification " + Date.now().toString(36);
  const put = await admin.req("PUT", "/categories", { body: [...list.map((c) => ({ id: c.id, name: c.name, is_it: c.is_it, requires_project: c.requires_project, requires_trip: c.requires_trip, active: c.active ?? true })), { name, is_it: false, active: true }] });
  expect(put.status, JSON.stringify(put.body)).toBe(200);
  const fresh = (await req.categories()).find((c) => c.name === name);
  expect(fresh).toBeTruthy();
  const d = await req.raise({ title: uniq("Cert exam fee"), category_id: fresh!.id, amount: { amount_minor: USD(300), currency: "USD" }, term_months: 1, no_quote_reason: "Exam board fee." });
  expect(d.category.name).toBe(name);
  const hide = await admin.req("PUT", "/categories", { body: [...(await admin.categories()).map((c: Json) => ({ ...c, active: c.name === name ? false : c.active ?? true }))] });
  expect(hide.status).toBe(200);
  expect((await req.req("PUT", "/categories", { body: [] })).status).toBe(403);
});
