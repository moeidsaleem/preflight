import test from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { siteRoot, read } from './lib.mjs';
import { parseRequirements, buildTraceability } from './gen-traceability.mjs';
import { parseSchema } from './gen-erd.mjs';
import { pageSlug } from './sync.mjs';
import { SECTIONS } from './sections.mjs';

test('requirements.md yields B1-B7, R1-R23, O1-O4 and D1-D9', () => {
  const ids = parseRequirements().map((r) => r.id);
  assert.equal(ids.length, 43);
  for (const id of ['B1', 'B7', 'R1', 'R23', 'O4', 'D1', 'D9']) assert.ok(ids.includes(id), id);
});

test('every requirement row has a traceability entry with valid endpoints', () => {
  const { errors } = buildTraceability({ strict: false });
  assert.deepEqual(errors, []);
});

test('the ten required sections exist and each page is in the sidebar', () => {
  assert.equal(Object.keys(SECTIONS).length, 10);
  const cfg = read(path.join(siteRoot, 'astro.config.mjs'));
  for (const pages of Object.values(SECTIONS)) for (const p of pages) assert.ok(cfg.includes(`slug: '${p}'`), `sidebar lacks ${p}`);
});

test('page slugs: README becomes the folder index, names are lowercased', () => {
  assert.equal(pageSlug('adr/README.md'), 'adr');
  assert.equal(pageSlug('ASSUMPTIONS.md'), 'assumptions');
  assert.equal(pageSlug('DEMO-USERS.md'), 'demo-users');
  assert.equal(pageSlug('guides/line-manager.md'), 'guides/line-manager');
});

test('schema parser finds the core tables and foreign keys', () => {
  const { tables, fks } = parseSchema();
  for (const t of ['requests', 'request_revisions', 'approval_steps', 'audit_log', 'outbox']) assert.ok(tables.has(t), t);
  assert.ok(fks.some((f) => f.from === 'requests' && f.to === 'users'));
});
