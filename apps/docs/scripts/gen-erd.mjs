// ERD and column tables generated from the goose migrations (the Up sections, in order).
import path from 'node:path';
import fs from 'node:fs';
import { repoRoot, docsDir, read, writeBlock } from './lib.mjs';

export function parseSchema() {
  const dir = path.join(repoRoot, 'apps/api/db/migrations');
  const files = fs.readdirSync(dir).filter((f) => f.endsWith('.sql')).sort();
  const tables = new Map();
  const fks = [];
  for (const f of files) {
    let sql = read(path.join(dir, f));
    sql = sql.split('-- +goose Down')[0];
    sql = sql.replace(/\/\*[\s\S]*?\*\//g, '');
    const lines = sql.split('\n');
    const stripped = lines.map((l) => l.replace(/--.*$/, '')).join('\n');
    const comments = new Map();
    for (const l of lines) {
      const m = l.match(/^\s+([a-z_]+)\s+[^-]*--\s*(.+)$/);
      if (m) comments.set(m[1] + '|' + l.trim().slice(0, 12), m[2]);
    }
    for (const m of stripped.matchAll(/CREATE TABLE (?:IF NOT EXISTS )?(\w+)\s*\(([\s\S]*?)\n\);/g)) {
      const cols = [];
      const body = m[2];
      let depth = 0, cur = '';
      const parts = [];
      for (const ch of body) {
        if (ch === '(') depth++;
        if (ch === ')') depth--;
        if (ch === ',' && depth === 0) { parts.push(cur); cur = ''; } else cur += ch;
      }
      if (cur.trim()) parts.push(cur);
      for (const raw of parts) {
        const p = raw.trim().replace(/\s+/g, ' ');
        if (!p) continue;
        if (/^(PRIMARY KEY|UNIQUE|CHECK|CONSTRAINT|FOREIGN KEY)/i.test(p)) {
          const pk = p.match(/^PRIMARY KEY \(([^)]+)\)/i);
          if (pk) for (const c of pk[1].split(',').map((s) => s.trim())) cols.find((x) => x.name === c) && (cols.find((x) => x.name === c).pk = true);
          continue;
        }
        const cm = p.match(/^(\w+) (\w+(?:\(\d+(?:,\d+)?\))?(?:\[\])?)/);
        if (!cm) continue;
        const col = { name: cm[1], type: cm[2].replace(/\s/g, ''), pk: /PRIMARY KEY/i.test(p), unique: /\bUNIQUE\b/i.test(p), notnull: /NOT NULL/i.test(p) };
        const ref = p.match(/REFERENCES (\w+)\s*\((\w+)\)/i);
        if (ref) { col.fk = ref[1]; fks.push({ from: m[1], col: cm[1], to: ref[1], nullable: !col.notnull }); }
        cols.push(col);
      }
      tables.set(m[1], { name: m[1], cols });
    }
    for (const m of stripped.matchAll(/ALTER TABLE (\w+) ADD CONSTRAINT \w+ FOREIGN KEY \((\w+)\) REFERENCES (\w+)\((\w+)\)/gi)) {
      const t = tables.get(m[1]);
      const c = t?.cols.find((x) => x.name === m[2]);
      if (c) c.fk = m[3];
      fks.push({ from: m[1], col: m[2], to: m[3], nullable: c ? !c.notnull : true });
    }
    for (const m of stripped.matchAll(/ALTER TABLE (\w+) ADD COLUMN (?:IF NOT EXISTS )?(\w+) (\w+)/gi)) {
      tables.get(m[1])?.cols.push({ name: m[2], type: m[3] });
    }
  }
  return { tables, fks };
}

export function render() {
  const { tables, fks } = parseSchema();
  const out = [];
  out.push('```mermaid', 'erDiagram');
  const seen = new Set();
  for (const f of fks) {
    if (!tables.has(f.to) || f.from === f.to && false) continue;
    const key = `${f.to}|${f.from}|${f.col}`;
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(`  ${f.to} ${f.nullable ? '|o--o{' : '||--o{'} ${f.from} : "${f.col}"`);
  }
  for (const t of tables.values()) {
    out.push(`  ${t.name} {`);
    for (const c of t.cols.filter((x) => x.pk || x.fk)) {
      const type = c.type.replace(/[(),\[\]]/g, '_').replace(/_+$/, '');
      out.push(`    ${type} ${c.name}${c.pk ? ' PK' : c.fk ? ' FK' : ''}`);
    }
    out.push('  }');
  }
  out.push('```', '');
  out.push(`${tables.size} tables. The diagram shows keys only. Every column is listed below.`, '');
  for (const t of tables.values()) {
    out.push(`#### ${t.name}`, '', '| Column | Type | Notes |', '|---|---|---|');
    for (const c of t.cols) {
      const notes = [c.pk && 'primary key', c.fk && `references ${c.fk}`, c.unique && 'unique', c.notnull === false && 'nullable'].filter(Boolean).join(', ');
      out.push(`| \`${c.name}\` | \`${c.type}\` | ${notes} |`);
    }
    out.push('');
  }
  return out.join('\n');
}

export function run() {
  const changed = writeBlock(path.join(docsDir, 'architecture/data-model.md'), 'erd', render());
  console.log(`erd: ${parseSchema().tables.size} tables${changed ? ' (updated)' : ''}`);
}
if (process.argv[1]?.endsWith('gen-erd.mjs')) run();
