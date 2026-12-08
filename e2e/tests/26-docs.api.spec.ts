import { test, expect } from "@playwright/test";
import { BASE_URL } from "../lib/env";

// Point 26: docs site at /docs: every section present, links work, traceability table complete.
const SECTIONS = [/overview|introduction/i, /architecture/i, /api|reference/i, /runbook|operat/i, /security/i, /decision|adr/i, /trace/i];

test("docs index lists every section and every internal link resolves", async () => {
  const idx = await fetch(`${BASE_URL}/docs/`);
  expect(idx.status).toBe(200);
  const html = await idx.text();
  for (const s of SECTIONS) expect(html, `section ${s}`).toMatch(s);
  const seen = new Set<string>(); const queue = ["/docs/"]; const bad: string[] = [];
  while (queue.length && seen.size < 150) {
    const path = queue.shift()!;
    if (seen.has(path)) continue;
    seen.add(path);
    const r = await fetch(BASE_URL + path);
    if (!r.ok) { bad.push(`${r.status} ${path}`); continue; }
    if (!(r.headers.get("content-type") ?? "").includes("html")) continue;
    for (const m of (await r.text()).matchAll(/href="([^"#?]+)[^"]*"/g)) {
      let href = m[1];
      if (/^(https?:|mailto:|tel:)/.test(href)) { if (!href.startsWith(BASE_URL)) continue; href = href.slice(BASE_URL.length); }
      if (!href.startsWith("/")) href = new URL(href, BASE_URL + path).pathname;
      if (href.startsWith("/docs") && !/\.(png|svg|ico|woff2?|css|js|json|xml|txt)$/.test(href) && !seen.has(href)) queue.push(href);
    }
  }
  expect(bad, "broken docs links").toEqual([]);
  expect(seen.size).toBeGreaterThan(8);
});

test("traceability table covers every requirement row", async () => {
  const r = await fetch(`${BASE_URL}/docs/traceability/`);
  expect(r.status).toBe(200);
  const html = await r.text();
  const ids = new Set([...html.matchAll(/\bR(\d{1,2})\b/g)].map((m) => Number(m[1])));
  const missing = Array.from({ length: 22 }, (_, i) => i + 1).filter((n) => !ids.has(n));
  expect(missing, "requirements R1..R22 absent from the traceability table").toEqual([]);
});
