#!/usr/bin/env node
// Prints a compact failure list from e2e/test-results/results.json (JSON reporter).
import { readFileSync } from "node:fs";
const r = JSON.parse(readFileSync(new URL("../e2e/test-results/results.json", import.meta.url)));
let pass = 0, fail = 0, skip = 0;
const strip = (s) => s.replace(/\x1b\[[0-9;]*m/g, "");
const walk = (s) => {
  for (const sp of s.specs ?? []) for (const t of sp.tests) {
    const res = t.results.at(-1);
    if (res.status === "passed") pass++; else if (res.status === "skipped") skip++;
    else { fail++; console.log(`- [${t.projectName}] ${sp.file} :: ${sp.title}\n    ${strip(res.error?.message ?? "").slice(0, 380).replace(/\n/g, " | ")}`); }
  }
  (s.suites ?? []).forEach(walk);
};
r.suites.forEach(walk);
console.log(`\npassed ${pass}  failed ${fail}  skipped ${skip}`);
