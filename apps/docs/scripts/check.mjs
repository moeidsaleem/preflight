// Checks the built site: every required section page exists, no placeholder pages, no broken internal
// links or anchors, no em dashes in the Markdown sources, traceability complete.
// DOCS_STRICT=1 turns warnings (placeholder pages, unmatched test phrases) into failures.
import fs from 'node:fs';
import path from 'node:path';
import { siteRoot, docsDir, read, walk, exists } from './lib.mjs';
import { buildTraceability } from './gen-traceability.mjs';
import { SECTIONS } from './sections.mjs';

const dist = path.join(siteRoot, 'dist');
const strict = process.env.DOCS_STRICT === '1';
const errors = [];
const warnings = [];

if (!exists(dist)) { console.error('dist/ not found. Run pnpm build first.'); process.exit(2); }

// 1. sections
for (const [name, pages] of Object.entries(SECTIONS)) {
  for (const p of pages) {
    const f = path.join(dist, p, 'index.html');
    if (!exists(f)) { errors.push(`section "${name}": missing page /docs/${p}/`); continue; }
    if (/This page has not been written yet/.test(read(f))) (strict ? errors : warnings).push(`section "${name}": /docs/${p}/ is a placeholder`);
  }
}
for (const extra of ['api/index.html', 'api/openapi.yaml', 'api/asyncapi.yaml']) if (!exists(path.join(dist, extra))) errors.push(`missing /docs/${extra}`);

// 2. links
const htmlFiles = walk(dist, (p) => p.endsWith('.html'));
const idCache = new Map();
const idsOf = (file) => {
  if (!idCache.has(file)) idCache.set(file, new Set([...read(file).matchAll(/\sid="([^"]+)"/g)].map((m) => m[1])));
  return idCache.get(file);
};
const resolve = (urlPath) => {
  let p = decodeURIComponent(urlPath).replace(/^\/docs\/?/, '');
  const cand = [path.join(dist, p), path.join(dist, p, 'index.html'), path.join(dist, `${p}.html`)];
  return cand.find((c) => exists(c) && fs.statSync(c).isFile());
};
let linkCount = 0;
for (const f of htmlFiles) {
  if (f.includes(`${path.sep}pagefind${path.sep}`)) continue;
  const html = read(f);
  const pageUrl = '/docs/' + path.relative(dist, f).replace(/index\.html$/, '').replace(/\\/g, '/');
  for (const m of html.matchAll(/\s(?:href|src)="([^"]+)"/g)) {
    let u = m[1];
    if (/^(https?:|mailto:|tel:|data:|javascript:)/.test(u)) continue;
    linkCount++;
    const [pathPart, hash] = u.split('#');
    let target;
    if (!pathPart) target = f;
    else {
      const abs = pathPart.startsWith('/') ? pathPart : new URL(pathPart, 'http://x' + pageUrl).pathname;
      if (!abs.startsWith('/docs')) { errors.push(`${pageUrl}: link outside /docs: ${u}`); continue; }
      target = resolve(abs);
      if (!target) { errors.push(`${pageUrl}: broken link ${u}`); continue; }
    }
    if (hash && target.endsWith('.html') && !idsOf(target).has(decodeURIComponent(hash))) errors.push(`${pageUrl}: missing anchor ${u}`);
  }
}

// 3. style: no em dashes in sources we own
for (const f of walk(docsDir, (p) => p.endsWith('.md') && !p.includes(`${path.sep}inputs${path.sep}`) && !/design-/.test(p))) {
  const src = read(f);
  const hit = src.split('\n').findIndex((l) => l.includes('—'));
  if (hit >= 0) errors.push(`${path.relative(docsDir, f)}:${hit + 1}: em dash`);
}

// 3b. the public site must not name the client
for (const f of htmlFiles) {
  if (f.includes(`${path.sep}pagefind${path.sep}`)) continue;
  const m = read(f).match(/auremin\.com/i);
  if (m) errors.push(`${path.relative(dist, f)}: names the client ("${m[0]}")`);
}

// 4. traceability
const t = buildTraceability({ strict });
errors.push(...t.errors);
warnings.push(...t.warnings);

for (const w of warnings) console.warn('warning:', w);
for (const e of errors) console.error('error:', e);
console.log(`check: ${htmlFiles.length} pages, ${linkCount} internal links checked, ${t.rows.length} requirement rows, ${errors.length} error(s), ${warnings.length} warning(s)${strict ? ' (strict)' : ''}`);
process.exit(errors.length ? 1 : 0);
