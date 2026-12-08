// Builds the requirements traceability table from docs/requirements.md,
// docs/traceability.yaml, packages/contract/openapi.yaml and the test names found in the repo.
// Fails when a requirement row has no entry, an endpoint is not in the OpenAPI file, or a left-out row has no reason.
// With DOCS_STRICT=1 it also fails when a named test phrase matches no test.
import fs from 'node:fs';
import path from 'node:path';
import { docsDir, repoRoot, read, readYaml, walk, writeBlock, mdEscape, rel, exists } from './lib.mjs';

// The public site must not name the client or its people. The source list keeps the real words.
export const scrub = (t) => String(t ?? '')
  .replace(/reviewer@example\.invalid/gi, 'the reviewer')
  .replace(/stakeholder@example\.invalid/gi, 'the stakeholder mailbox')
  .replace(/auremin/gi, 'the client');

export function parseRequirements() {
  const lines = read(path.join(docsDir, 'requirements.md')).split('\n');
  const rows = [];
  let section = '';
  let d = 0;
  for (const line of lines) {
    if (line.startsWith('## ')) section = line.slice(3).trim()[0];
    const m = line.match(/^\|\s*((?:B|R|O)\d+)\s*\|\s*(.*?)\s*\|(.*)$/);
    if (m) {
      const cells = [m[2], ...m[3].split('|').map((c) => c.trim())].filter((c, i, a) => !(i === a.length - 1 && c === ''));
      rows.push({ id: m[1], text: scrub(m[2].trim()), source: section === 'B' ? cells[1] ?? '' : '' });
      continue;
    }
    if (section === 'D' && line.startsWith('- ')) {
      d += 1;
      rows.push({ id: `D${d}`, text: scrub(line.slice(2).trim()), source: '' });
    }
  }
  return rows;
}

export function collectTests() {
  const files = walk(repoRoot, (p) => /(_test\.go|\.test\.[tj]sx?|\.spec\.[tj]sx?)$/.test(p) && !p.includes('/node_modules/'));
  const tests = [];
  for (const f of files) {
    const src = read(f);
    const add = (name) => tests.push({ name, file: rel(f) });
    for (const m of src.matchAll(/func (Test\w+)\(/g)) add(m[1]);
    for (const m of src.matchAll(/t\.Run\(\s*"((?:[^"\\]|\\.)*)"/g)) add(m[1]);
    if (f.endsWith('_test.go')) {
      for (const m of src.matchAll(/name:\s*"((?:[^"\\]|\\.)*)"/g)) add(m[1]);
      for (const m of src.matchAll(/^\s*\{"((?:[^"\\]|\\.)*)",/gm)) add(m[1]);
    }
    for (const m of src.matchAll(/\b(?:test|it|describe)(?:\.\w+)*\(\s*(['"`])((?:(?!\1).)+)\1/g)) add(m[2]);
  }
  return tests;
}

export function collectOperations() {
  const api = readYaml(path.join(repoRoot, 'packages/contract/openapi.yaml'));
  const ops = new Set();
  for (const [p, o] of Object.entries(api.paths)) for (const m of Object.keys(o)) if (['get', 'post', 'put', 'patch', 'delete'].includes(m)) ops.add(`${m.toUpperCase()} ${p}`);
  return ops;
}

export function buildTraceability({ strict = process.env.DOCS_STRICT === '1' } = {}) {
  const reqs = parseRequirements();
  const map = readYaml(path.join(docsDir, 'traceability.yaml'));
  const ops = collectOperations();
  const tests = collectTests();
  const errors = [];
  const warnings = [];
  const ids = new Set(reqs.map((r) => r.id));
  for (const id of Object.keys(map)) if (!ids.has(id)) errors.push(`traceability.yaml has ${id} but requirements.md does not`);
  const rows = reqs.map((r) => {
    const e = map[r.id];
    if (!e) {
      errors.push(`${r.id}: no entry in docs/traceability.yaml`);
      return { ...r, status: 'pending', where: '', endpoints: [], tests: [] };
    }
    if (!['built', 'partial', 'left-out'].includes(e.status)) errors.push(`${r.id}: bad status ${e.status}`);
    if (e.status === 'left-out' && !e.reason) errors.push(`${r.id}: left-out needs a reason`);
    if (e.status !== 'left-out' && !e.where) errors.push(`${r.id}: needs where`);
    const endpoints = (e.endpoints ?? []).map((ep) => {
      if (!ops.has(ep)) errors.push(`${r.id}: endpoint "${ep}" is not in openapi.yaml`);
      return ep;
    });
    const found = [];
    const missing = [];
    for (const phrase of e.tests ?? []) {
      const hit = tests.filter((t) => t.name.toLowerCase().includes(phrase.toLowerCase()));
      if (hit.length) found.push(...hit.slice(0, 2).map((h) => ({ phrase, ...h })));
      else missing.push(phrase);
    }
    if (missing.length) (strict ? errors : warnings).push(`${r.id}: no test matches ${missing.map((m) => `"${m}"`).join(', ')}`);
    return { ...r, ...e, endpoints, other: e.other_endpoints ?? [], found, missing };
  });
  return { rows, errors, warnings, testCount: tests.length };
}

const badge = (s) => `<span class="status ${s}">${s}</span>`;

export function renderTable(rows) {
  const out = [];
  const groups = [
    ['B', 'A. Brief rules'],
    ['R', 'B. What the call asked for'],
    ['O', 'C. Raised but left open in the call'],
    ['D', 'D. Not said, but a real company needs it'],
  ];
  for (const [p, title] of groups) {
    const g = rows.filter((r) => r.id.startsWith(p));
    out.push(`### ${title}\n`);
    out.push('| Id | Requirement | Status | Where it is built | Screens | Endpoints | Tests |');
    out.push('|---|---|---|---|---|---|---|');
    for (const r of g) {
      const where = r.status === 'left-out' ? `Left out: ${r.reason}` : r.where;
      const eps = [...(r.endpoints ?? []), ...(r.other ?? [])].map((e) => `\`${e}\``).join('<br>');
      const ts = (r.found ?? []).map((t) => `\`${mdEscape(t.name)}\` (${t.file})`).join('<br>') || (r.tests?.length ? 'not yet found' : 'n/a');
      out.push(`| ${r.id} | ${mdEscape(r.text)} | ${badge(r.status)} | ${mdEscape(where)} | ${mdEscape((r.screens ?? []).join(', '))} | ${eps} | ${ts} |`);
    }
    out.push('');
  }
  const c = (s) => rows.filter((r) => r.status === s).length;
  out.unshift(`**${rows.length} rows.** Built: ${c('built')}. Partial: ${c('partial')}. Left out: ${c('left-out')}. Generated from \`docs/traceability.yaml\`, \`packages/contract/openapi.yaml\` and the test sources by \`apps/docs/scripts/gen-traceability.mjs\`. Do not edit by hand.\n`);
  return out.join('\n');
}

export function run() {
  const { rows, errors, warnings, testCount } = buildTraceability();
  writeBlock(path.join(docsDir, 'requirements.md'), 'traceability', renderTable(rows));
  const notBuilt = rows.filter((r) => r.status !== 'built');
  writeBlock(path.join(docsDir, 'note.md'), 'left-out', notBuilt.length
    ? notBuilt.map((r) => `- **${r.id}** (${r.status}): ${mdEscape(r.text)} ${mdEscape(r.reason ?? r.where)}`).join('\n')
    : 'Every requirement row is built.');
  for (const w of warnings) console.warn(`traceability warning: ${w}`);
  if (errors.length) {
    for (const e of errors) console.error(`traceability error: ${e}`);
    throw new Error(`traceability: ${errors.length} error(s)`);
  }
  console.log(`traceability: ${rows.length} rows, ${testCount} tests scanned, ${warnings.length} test phrases not found yet`);
}
if (process.argv[1] && process.argv[1].endsWith('gen-traceability.mjs')) run();
