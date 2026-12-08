import { test, expect } from "@playwright/test";
import { Api, mcp, type Json } from "../lib/api";
import { loadEnv, cat, uniq, USD, type Env } from "../lib/world";

// Point 22: MCP lists my pending approvals, spend summary, approve with confirmation, denies others' data.
let env: Env; let grace: Api;
test.beforeAll(async () => { grace = await Api.as("grace.kimaro"); env = await loadEnv(grace); });

const call = async (who: string, name: string, args: Json = {}) => {
  const r = await mcp(who, "tools/call", { name, arguments: args });
  return r;
};
const text = (r: Json) => (r.result?.content ?? []).map((c: Json) => c.text).join("\n");

test("MCP is protected and lists its tools", async () => {
  const noAuth = await fetch(`${process.env.BASE_URL ?? "http://localhost:8088"}/mcp`, { method: "POST", headers: { "content-type": "application/json" }, body: "{}" });
  expect(noAuth.status).toBe(401);
  expect(noAuth.headers.get("www-authenticate") ?? "").toMatch(/resource_metadata|Bearer/);
  const init = await mcp("nadia.frost", "initialize", { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "e2e", version: "1" } });
  expect(init.result?.serverInfo?.name).toBeTruthy();
  const tools = await mcp("nadia.frost", "tools/list", {}, 2);
  const names = (tools.result.tools as Json[]).map((t) => t.name);
  expect(names).toEqual(expect.arrayContaining(["my_pending_approvals", "get_request", "search_requests", "spend_summary", "approve", "reject"]));
});

test("pending approvals, spend summary, confirmed approval, and permission denied for others' data", async () => {
  const d = await grace.raise({ title: uniq("MCP approve me"), category_id: cat(env, /^Site Equipment/).id, amount: { amount_minor: USD(900), currency: "USD" }, term_months: 1, no_quote_reason: "Parts." });
  const mgrName = d.steps.find((s: Json) => s.status === "pending").approver.display_name;
  const handle = (await grace.users()).find((u) => u.display_name === mgrName)!.email.split("@")[0];

  const pending = await call(handle, "my_pending_approvals");
  expect(text(pending)).toContain(d.number);

  const summary = await call("nadia.frost", "spend_summary", { by: "project" });
  expect(summary.result?.isError).not.toBe(true);
  expect(text(summary)).toMatch(/ATLAS|project/i);

  const unconfirmed = await call(handle, "approve", { request_id: d.id });
  expect(unconfirmed.result?.isError === true || /confirm/i.test(text(unconfirmed))).toBe(true);
  expect((await grace.detail(d.id)).status).not.toBe("approved");

  const confirmed = await call(handle, "approve", { request_id: d.id, confirm: true });
  expect(confirmed.result?.isError, text(confirmed)).not.toBe(true);
  expect(["approved", "in_review"]).toContain((await grace.detail(d.id)).status);

  const denied = await call("hassan.idris", "get_request", { request_id: d.id });
  expect(denied.result?.isError === true || /not found|forbidden|denied/i.test(text(denied))).toBe(true);
  expect(text(denied)).not.toContain("MCP approve me");
  const searchOthers = await call("hassan.idris", "search_requests", { query: "MCP approve me" });
  expect(text(searchOthers)).not.toContain("MCP approve me");
});
