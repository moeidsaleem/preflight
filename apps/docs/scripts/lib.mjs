import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import YAML from 'yaml';

export const here = path.dirname(fileURLToPath(import.meta.url));
export const siteRoot = path.resolve(here, '..');
export const repoRoot = path.resolve(siteRoot, '../..');
export const docsDir = path.join(repoRoot, 'docs');
export const REPO_URL = 'https://github.com/moeidsaleem/preflight';

export const read = (p) => fs.readFileSync(p, 'utf8');
export const exists = (p) => fs.existsSync(p);
export const readYaml = (p) => YAML.parse(read(p));

export function walk(dir, filter = () => true, out = []) {
  if (!exists(dir)) return out;
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', '.git', 'dist', '.turbo', 'vendor'].includes(e.name)) continue;
    const p = path.join(dir, e.name);
    if (e.isDirectory()) walk(p, filter, out);
    else if (filter(p)) out.push(p);
  }
  return out;
}

/** Replace the text between `<!-- name:start -->` and `<!-- name:end -->` in a file. Returns true if changed. */
export function writeBlock(file, name, body) {
  const start = `<!-- ${name}:start -->`;
  const end = `<!-- ${name}:end -->`;
  const src = read(file);
  const a = src.indexOf(start);
  const b = src.indexOf(end);
  if (a < 0 || b < 0) throw new Error(`${file}: missing markers for ${name}`);
  const next = `${src.slice(0, a + start.length)}\n${body.trim()}\n${src.slice(b)}`;
  if (next === src) return false;
  fs.writeFileSync(file, next);
  return true;
}

export const mdEscape = (s) => String(s ?? '').replace(/\|/g, '\\|').replace(/\n+/g, ' ').trim();
export const rel = (p) => path.relative(repoRoot, p);
