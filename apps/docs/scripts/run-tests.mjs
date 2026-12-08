// Runs the test suites that exist and records real counts in docs/testing-results.json.
// Usage: node scripts/run-tests.mjs [go] [web] [docs] [e2e]   (no args: go web docs)
// e2e needs a running app: E2E_BASE_URL=https://... node scripts/run-tests.mjs e2e
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { repoRoot, docsDir, exists, read } from './lib.mjs';

const out = path.join(docsDir, 'testing-results.json');
const prev = exists(out) ? JSON.parse(read(out)) : { suites: {} };
const commit = spawnSync('git', ['rev-parse', '--short', 'HEAD'], { cwd: repoRoot }).stdout.toString().trim();
const want = process.argv.slice(2);
const wanted = (n) => (want.length ? want.includes(n) : ['go', 'web', 'docs'].includes(n));
const run = (cmd, args, cwd, env = {}) => {
  const t = Date.now();
  const r = spawnSync(cmd, args, { cwd, env: { ...process.env, ...env }, maxBuffer: 1 << 28, encoding: 'utf8' });
  return { ...r, ms: Date.now() - t };
};
const record = (name, data) => { prev.suites[name] = { ...data, date: new Date().toISOString().slice(0, 10), commit }; };

if (wanted('go')) {
  const r = run('go', ['test', '-json', '-count=1', './...'], path.join(repoRoot, 'apps/api'));
  const c = { pass: 0, fail: 0, skip: 0 };
  const pkgs = new Set();
  const failed = [];
  for (const l of r.stdout.split('\n')) {
    try {
      const e = JSON.parse(l);
      if (e.Test && ['pass', 'fail', 'skip'].includes(e.Action)) { c[e.Action]++; if (e.Action === 'fail') failed.push(`${e.Package}.${e.Test}`); }
      if (!e.Test && e.Package && e.Action === 'pass') pkgs.add(e.Package);
    } catch {}
  }
  record('go', { name: 'Go unit and integration', command: 'cd apps/api && go test ./...', passed: c.pass, failed: c.fail, skipped: c.skip, packages: pkgs.size, seconds: Math.round(r.ms / 1000), failures: failed.slice(0, 10), note: 'Counts include table-driven subtests.' });
}
if (wanted('docs')) {
  const r = run('node', ['--test', 'scripts/'], path.join(repoRoot, 'apps/docs'));
  const n = (k) => Number((r.stdout.match(new RegExp(`ℹ ${k} (\\d+)`)) ?? [, 0])[1]);
  record('docs', { name: 'Docs build checks', command: 'cd apps/docs && pnpm test', passed: n('pass'), failed: n('fail'), skipped: n('skipped'), seconds: Math.round(r.ms / 1000) });
}
if (wanted('web')) {
  const dir = path.join(repoRoot, 'apps/web');
  if (exists(path.join(dir, 'package.json')) && /"test"/.test(read(path.join(dir, 'package.json')))) {
    const outf = path.join(os.tmpdir(), 'vt-results.json');
    const r = run('pnpm', ['exec', 'vitest', 'run', '--reporter=json', `--outputFile=${outf}`], dir);
    try {
      const j = JSON.parse(fs.readFileSync(outf, 'utf8'));
      record('web', { name: 'Web unit and component', command: 'pnpm --filter web test', passed: j.numPassedTests, failed: j.numFailedTests, skipped: j.numPendingTests, seconds: Math.round(r.ms / 1000) });
    } catch (e) { console.warn('web: could not parse vitest output'); }
  }
}
if (wanted('e2e')) {
  const dir = path.join(repoRoot, 'e2e');
  const r = run('pnpm', ['exec', 'playwright', 'test', '--reporter=json'], dir);
  try {
    const j = JSON.parse(r.stdout.slice(r.stdout.indexOf('{')));
    const s = j.stats;
    record('e2e', { name: 'Playwright end to end', command: 'make e2e', passed: s.expected, failed: s.unexpected, skipped: s.skipped, flaky: s.flaky, seconds: Math.round(r.ms / 1000), target: process.env.E2E_BASE_URL ?? 'local' });
  } catch { console.warn('e2e: could not parse playwright output'); }
}
fs.writeFileSync(out, JSON.stringify(prev, null, 2) + '\n');
console.log(Object.entries(prev.suites).map(([k, v]) => `${k}: ${v.passed} passed, ${v.failed} failed, ${v.skipped} skipped (${v.date})`).join('\n'));
