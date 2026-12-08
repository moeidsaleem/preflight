// Builds apps/docs/src/content/docs from docs/ (the single source of truth) and runs the generators.
// Nothing under src/content, src/styles/generated or public/api is committed.
import fs from 'node:fs';
import path from 'node:path';
import GithubSlugger from 'github-slugger';
import { siteRoot, repoRoot, docsDir, read, exists, walk, REPO_URL } from './lib.mjs';
import { run as genTrace } from './gen-traceability.mjs';
import { run as genErd } from './gen-erd.mjs';
import { run as genRef } from './gen-reference.mjs';
import { run as genState } from './gen-state.mjs';

const outDir = path.join(siteRoot, 'src/content/docs');
const BASE = '/docs';
const slugger = new GithubSlugger();
const slugSeg = (s) => { slugger.reset(); return slugger.slug(s.replace(/\.md$/, '')); };

const EXCLUDE = [/^state-machine\.md$/, /^inputs\//, /^BUILD\.md$/, /^README\.md$/, /^design-.*\.md$/, /^traceability\.yaml$/];
const sidebarSlugs = [
  'overview', 'tour', 'traceability', 'guides/requester', 'guides/line-manager', 'guides/it-approver', 'guides/coo',
  'guides/finance', 'guides/admin', 'guides/auditor', 'architecture', 'architecture/system', 'architecture/state-machine',
  'architecture/approval-engine', 'architecture/events', 'architecture/data-model', 'architecture/security',
  'architecture/idempotency', 'architecture/observability', 'api-reference', 'events-reference', 'mcp', 'ai', 'operations', 'runbook',
  'testing', 'adr', 'assumptions', 'open-questions', 'note', 'changelog', 'demo', 'demo-users',
];

export function pageSlug(relPath) {
  let p = relPath.replace(/\\/g, '/');
  p = p.replace(/\/README\.md$/i, '/index.md').replace(/\.md$/, '');
  const segs = p.split('/').map(slugSeg);
  if (segs[segs.length - 1] === 'index') segs.pop();
  return segs.join('/');
}

function rewriteLinks(body, fromRel) {
  const fromDir = path.dirname(path.join(docsDir, fromRel));
  return body.replace(/(!?\[[^\]]*\]\()([^)\s]+)((?:\s+"[^"]*")?\))/g, (all, pre, href, post) => {
    if (/^(https?:|mailto:|#|\/)/.test(href)) return all;
    const [target, hash = ''] = href.split('#');
    if (!target) return all;
    const abs = path.resolve(fromDir, target);
    const relRepo = path.relative(repoRoot, abs);
    const h = hash ? `#${hash}` : '';
    if (abs.startsWith(docsDir + path.sep) && abs.endsWith('.md')) {
      const r = path.relative(docsDir, abs);
      if (!EXCLUDE.some((x) => x.test(r))) return `${pre}${BASE}/${pageSlug(r)}/${h}${post}`;
    }
    const pub = path.join(siteRoot, 'public');
    if (abs.startsWith(pub + path.sep)) return `${pre}${BASE}/${path.relative(pub, abs)}${post}`;
    const kind = exists(abs) && fs.statSync(abs).isDirectory() ? 'tree' : 'blob';
    return `${pre}${REPO_URL}/${kind}/main/${relRepo}${h}${post}`;
  });
}

function toPage(relPath) {
  const src = read(path.join(docsDir, relPath));
  let fm = {};
  let body = src;
  const m = src.match(/^---\n([\s\S]*?)\n---\n/);
  if (m) { body = src.slice(m[0].length); for (const l of m[1].split('\n')) { const k = l.match(/^(\w+):\s*(.*)$/); if (k) fm[k[1]] = k[2]; } }
  if (!fm.title) {
    const h1 = body.match(/^#\s+(.+)$/m);
    fm.title = JSON.stringify(h1 ? h1[1].trim() : path.basename(relPath, '.md'));
    if (h1) body = body.replace(/^#\s+.+\n+/m, '');
  }
  fm.editUrl = `${REPO_URL}/edit/main/docs/${relPath}`;
  const head = Object.entries(fm).map(([k, v]) => `${k}: ${v}`).join('\n');
  return `---\n${head}\n---\n\n${rewriteLinks(body, relPath)}`;
}

export function sync({ generate = true } = {}) {
  if (generate) {
    genTrace();
    genErd();
    genRef();
    genState();
  }
  fs.rmSync(outDir, { recursive: true, force: true });
  fs.mkdirSync(outDir, { recursive: true });
  const written = new Set();
  for (const f of walk(docsDir, (p) => p.endsWith('.md'))) {
    const r = path.relative(docsDir, f);
    if (EXCLUDE.some((x) => x.test(r))) continue;
    const slug = pageSlug(r);
    const dest = path.join(outDir, slug === '' ? 'index.md' : `${slug}.md`);
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    fs.writeFileSync(dest, toPage(r));
    written.add(slug);
  }
  const missing = [];
  for (const s of sidebarSlugs) {
    if (written.has(s)) continue;
    missing.push(s);
    const dest = path.join(outDir, `${s}.md`);
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    fs.writeFileSync(dest, `---\ntitle: ${JSON.stringify(s)}\n---\n\nThis page has not been written yet.\n`);
  }
  fs.writeFileSync(path.join(outDir, 'index.mdx'), read(path.join(siteRoot, 'src/home.mdx')));
  fs.writeFileSync(path.join(siteRoot, 'src/.missing-pages.json'), JSON.stringify(missing));
  // tokens and fonts from the shared package
  const gen = path.join(siteRoot, 'src/styles/generated');
  fs.rmSync(gen, { recursive: true, force: true });
  fs.mkdirSync(gen, { recursive: true });
  const tokDir = path.join(repoRoot, 'packages/tokens');
  fs.copyFileSync(path.join(tokDir, 'tokens.css'), path.join(gen, 'tokens.css'));
  fs.cpSync(path.join(tokDir, 'fonts'), path.join(gen, 'fonts'), { recursive: true });
  // API assets: contract files and Scalar standalone, served at /docs/api/ (static)
  const apiOut = path.join(siteRoot, 'public/api');
  fs.rmSync(apiOut, { recursive: true, force: true });
  fs.mkdirSync(apiOut, { recursive: true });
  for (const f of ['openapi.yaml', 'asyncapi.yaml']) fs.copyFileSync(path.join(repoRoot, 'packages/contract', f), path.join(apiOut, f));
  const scalar = path.join(siteRoot, 'node_modules/@scalar/api-reference/dist/browser/standalone.js');
  fs.copyFileSync(scalar, path.join(apiOut, 'scalar.js'));
  fs.writeFileSync(path.join(apiOut, 'index.html'), read(path.join(siteRoot, 'src/scalar.html')));
  console.log(`sync: ${written.size} pages from docs/, ${missing.length} placeholder page(s): ${missing.join(', ') || 'none'}`);
}
if (process.argv[1]?.endsWith('sync.mjs')) sync({ generate: !process.argv.includes('--no-gen') });
