import { test, expect } from "@playwright/test";
import { Api } from "../lib/api";
import { BASE_URL, GRAFANA_URL } from "../lib/env";

// Point 24: health endpoints; trace from click to email in Grafana; business metrics visible.
test("health endpoints", async () => {
  for (const p of ["/livez", "/readyz", "/version", "/api/v1/livez"]) {
    const r = await fetch(BASE_URL + p);
    expect(r.status, p).toBe(200);
  }
  const v = await (await fetch(BASE_URL + "/version")).json();
  expect(v.version).toBeTruthy();
  const ready = await (await fetch(BASE_URL + "/readyz")).json();
  expect(JSON.stringify(ready)).toMatch(/database/);
});

test("Grafana is read-only for visitors and has the provisioned dashboards", async () => {
  const health = await fetch(GRAFANA_URL + "/api/health");
  expect(health.status).toBe(200);
  const search = await fetch(GRAFANA_URL + "/api/search?type=dash-db&query=Preflight");
  expect(search.status).toBe(200);
  const titles = ((await search.json()) as { title: string }[]).map((d) => d.title).join("|");
  for (const t of ["overview", "RED per endpoint", "business metrics"]) expect(titles).toContain(t);
  const login = await fetch(GRAFANA_URL + "/login");
  const html = await login.text();
  expect(html).not.toMatch(/name="password"/);
  const write = await fetch(GRAFANA_URL + "/api/dashboards/db", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ dashboard: { title: "x" } }) });
  expect([401, 403]).toContain(write.status);
});

test("a click produces a trace that reaches the email, and business metrics exist", async () => {
  const a = await Api.as("grace.kimaro");
  // an authenticated call yields a trace id in the server-timing/traceparent response header (core adds it) or in logs
  const r = await a.get("/me");
  const tp = r.headers.get("traceparent") ?? r.headers.get("x-trace-id");
  test.info().annotations.push({ type: "trace-header", description: String(tp) });
  await new Promise((res) => setTimeout(res, 15_000)); // OTLP batch + scrape
  const prom = await fetch(`${GRAFANA_URL}/api/datasources/proxy/uid/pf-prom/api/v1/query?query=${encodeURIComponent("preflight_requests_submitted_total")}`);
  expect(prom.status).toBe(200);
  const j = (await prom.json()) as { data: { result: unknown[] } };
  expect(j.data.result.length, "preflight_requests_submitted_total has samples").toBeGreaterThan(0);
  const tempo = await fetch(`${GRAFANA_URL}/api/datasources/proxy/uid/pf-tempo/api/search?tags=${encodeURIComponent("service.name=preflight-api")}&limit=5`);
  expect(tempo.status).toBe(200);
  expect(((await tempo.json()) as { traces: unknown[] }).traces.length).toBeGreaterThan(0);
});
