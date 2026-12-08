import { test } from "@playwright/test";
import { Api } from "../lib/api";
import { loadEnv, cat, USD } from "../lib/world";
import { BASE_URL, GRAFANA_URL } from "../lib/env";
test("x", async () => {
  const lead = await Api.as("joseph.mwangi"); const env = await loadEnv(lead);
  const trip = await lead.post("/projects", { kind: "trip", code: "X" + Date.now().toString(36), name: "probe trip", budget_usd_minor: USD(40000) });
  const out: any[] = [];
  for (const h of ["hassan.idris", "grace.kimaro", "lucas.mbeki", "leila.haddad"]) {
    const t = await Api.as(h);
    const d = await t.raise({ title: "probe " + h + Date.now(), category_id: cat(env, /^Travel/).id, project_id: trip.body.id, amount: { amount_minor: USD(3100), currency: "USD" }, term_months: 1, no_quote_reason: "x" });
    const pr = (await lead.get(`/projects/${trip.body.id}`)).body;
    out.push([h, d.status, d.total_usd_minor, pr.committed_usd_minor, pr.approved_usd_minor]);
  }
  console.log(JSON.stringify(out));
  const pr = (await lead.get(`/projects/${trip.body.id}`)).body; console.log(Object.keys(pr).join(","), JSON.stringify(pr).slice(0, 600));
  const docs = await fetch(BASE_URL + "/docs/"); const html = await docs.text(); const links = [...html.matchAll(/href="([^"#?]+)[^"]*"/g)].map(m => m[1]); console.log("docs", docs.status, links.slice(0, 15).join(" "));
  for (const l of links.filter(x => x.startsWith("/docs")).slice(0, 40)) { try { const r = await fetch(BASE_URL + l); if (!r.ok) console.log("BAD", r.status, l); } catch (e) { console.log("FETCHFAIL", l, String(e)); } }
  const tempo = await fetch(`${GRAFANA_URL}/api/datasources/proxy/uid/pf-tempo/api/search?limit=5`); console.log("tempo", tempo.status, (await tempo.text()).slice(0, 300));
  const tags = await fetch(`${GRAFANA_URL}/api/datasources/proxy/uid/pf-prom/api/v1/label/__name__/values`); const names = ((await tags.json()) as any).data.filter((n: string) => /preflight|http_server|db_client/.test(n)); console.log("metrics", names.join(" "));
});
