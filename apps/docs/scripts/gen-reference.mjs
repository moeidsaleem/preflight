// API endpoint index (docs/api.md), events reference (docs/events-reference.md), env table, ADR index.
import path from 'node:path';
import fs from 'node:fs';
import { repoRoot, docsDir, read, readYaml, exists, writeBlock, mdEscape, walk } from './lib.mjs';

export function apiTable() {
  const api = readYaml(path.join(repoRoot, 'packages/contract/openapi.yaml'));
  const rows = [];
  for (const [p, o] of Object.entries(api.paths)) {
    for (const [m, op] of Object.entries(o)) {
      if (!['get', 'post', 'put', 'patch', 'delete'].includes(m)) continue;
      const needsIdem = m !== 'get';
      rows.push(`| \`${m.toUpperCase()}\` | \`/api/v1${p}\` | ${(op.tags ?? []).join(', ')} | \`${op.operationId}\` | ${mdEscape((op.summary ?? '').split('. ')[0])}${needsIdem && !p.startsWith('/livez') ? '' : ''} |`);
    }
  }
  return [`${rows.length} operations in OpenAPI ${api.openapi}, version ${api.info.version}.`, '', '| Method | Path | Tag | Operation | Summary |', '|---|---|---|---|---|', ...rows].join('\n');
}

export function eventsTable() {
  const api = readYaml(path.join(repoRoot, 'packages/contract/asyncapi.yaml'));
  const out = [];
  out.push(`AsyncAPI ${api.asyncapi}, version ${api.info.version}. Content type \`${api.defaultContentType}\`.`, '');
  out.push('### Channels', '', '| Channel | Subject | Messages |', '|---|---|---|');
  for (const [name, ch] of Object.entries(api.channels)) {
    out.push(`| \`${name}\` | \`${ch.address}\` | ${Object.values(ch.messages).map((m) => `\`${api.components.messages[m.$ref.split('/').pop()].name.split('.').slice(3).join('.')}\``).join(', ')} |`);
  }
  out.push('', '### Consumers and publishers', '', '| Operation | Action | Channel | What it does |', '|---|---|---|---|');
  for (const [name, op] of Object.entries(api.operations)) out.push(`| \`${name}\` | ${op.action} | \`${op.channel.$ref.split('/').pop()}\` | ${mdEscape(op.summary ?? '')} |`);
  const flat = (s) => {
    if (!s) return [];
    if (s.allOf) return s.allOf.flatMap(flat);
    if (s.$ref) return flat(api.components.schemas[s.$ref.split('/').pop()]);
    return Object.entries(s.properties ?? {}).map(([k, v]) => `${k}${(s.required ?? []).includes(k) ? '' : '?'}: ${v.type ?? v.const ?? 'any'}`);
  };
  out.push('', '### Messages', '');
  for (const [key, m] of Object.entries(api.components.messages)) {
    out.push(`#### ${key}`, '', `Type \`${m.name}\`.`, '', 'Data fields: ' + flat(m.payload).map((f) => `\`${f}\``).join(', '), '');
  }
  const env = api.components.schemas.Envelope;
  out.push('### Envelope', '', 'Every event is a CloudEvents 1.0 structured JSON object with these attributes: ' + Object.keys(env.properties).map((k) => `\`${k}\``).join(', ') + '.', '');
  return out.join('\n');
}

export function envTable() {
  const candidates = ['deploy/.env.example', '.env.example'].map((p) => path.join(repoRoot, p)).filter(exists);
  const rows = [];
  if (candidates.length) {
    const lines = read(candidates[0]).split('\n');
    let note = '';
    for (const l of lines) {
      if (l.startsWith('#')) { note = l.replace(/^#+\s*/, ''); continue; }
      const m = l.match(/^([A-Z][A-Z0-9_]*)=(.*)$/);
      if (m) { rows.push(`| \`${m[1]}\` | ${m[2] ? `\`${mdEscape(m[2])}\`` : ''} | ${mdEscape(note)} |`); note = ''; }
    }
    return [`From \`${path.relative(repoRoot, candidates[0])}\`.`, '', '| Variable | Example or default | Notes |', '|---|---|---|', ...rows].join('\n');
  }
  const build = read(path.join(docsDir, 'BUILD.md'));
  const m = build.match(/Env vars[^\n]*\n(.+)/);
  const names = m ? [...m[1].matchAll(/`([A-Z_]+)(?:=([^`]*))?`/g)] : [];
  for (const n of names) rows.push(`| \`${n[1]}\` | ${n[2] ? `\`${n[2]}\`` : ''} | |`);
  return ['From docs/BUILD.md (deploy/.env.example was not found).', '', '| Variable | Default | Notes |', '|---|---|---|', ...rows].join('\n');
}

export function adrIndex() {
  const files = walk(path.join(docsDir, 'adr'), (p) => p.endsWith('.md') && !p.endsWith('/README.md')).sort();
  const rows = files.map((f) => {
    const src = read(f);
    const title = (src.match(/^#\s+(.+)$/m) ?? [, path.basename(f)])[1];
    const status = (src.match(/^\s*(?:\*\*)?Status(?:\*\*)?:?\s*(.+)$/im) ?? [, ''])[1].replace(/\*+/g, '').trim();
    const short = status.split('. ')[0].replace(/\.$/, '');
    return `| [${mdEscape(title)}](${path.basename(f)}) | ${mdEscape(short)} |`;
  });
  return ['| Decision | Status |', '|---|---|', ...rows].join('\n');
}

export function testResults() {
  const f = path.join(docsDir, 'testing-results.json');
  if (!exists(f)) return 'No results recorded yet. Run `node apps/docs/scripts/run-tests.mjs`.';
  const j = JSON.parse(read(f));
  const rows = Object.values(j.suites).map((s) => `| ${s.name} | \`${s.command}\` | ${s.passed} | ${s.failed} | ${s.skipped ?? 0} | ${s.date} | \`${s.commit}\` |`);
  const total = Object.values(j.suites).reduce((a, s) => ({ p: a.p + s.passed, f: a.f + s.failed }), { p: 0, f: 0 });
  return ['| Suite | Command | Passed | Failed | Skipped | Date | Commit |', '|---|---|---|---|---|---|---|', ...rows, '', `Total: ${total.p} passed, ${total.f} failed.`].join('\n');
}

export function run() {
  const w = (file, name, body) => writeBlock(path.join(docsDir, file), name, body);
  w('api-reference.md', 'api-table', apiTable());
  w('events-reference.md', 'events-table', eventsTable());
  w('operations.md', 'env-table', envTable());
  w('testing.md', 'test-results', testResults());
  const adrReadme = path.join(docsDir, 'adr/README.md');
  fs.mkdirSync(path.dirname(adrReadme), { recursive: true });
  if (!exists(adrReadme)) fs.writeFileSync(adrReadme, '# Architecture decision records\n\nEach record states the context, the decision and the cost. Records are numbered in the order they were taken.\n\n<!-- adr-index:start -->\n<!-- adr-index:end -->\n');
  w('adr/README.md', 'adr-index', adrIndex());
  console.log('reference: api, events, env, adr index written');
}
if (process.argv[1]?.endsWith('gen-reference.mjs')) run();
