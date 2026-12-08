// Pulls the Mermaid diagram that core generates from the Go transition table (docs/state-machine.md)
// and builds a transition table by parsing apps/api/internal/domain/workflow/machine.go.
import path from 'node:path';
import { docsDir, repoRoot, read, exists, writeBlock, mdEscape } from './lib.mjs';

function parseMachine(src) {
  const consts = new Map();
  for (const m of src.matchAll(/^\s+(\w+)\s+(?:State|Command|Guard|Actor)?\s*=\s*"([^"]*)"/gm)) consts.set(m[1], m[2]);
  const rows = [];
  const tbl = src.slice(src.indexOf('var Table'));
  for (const line of tbl.split('\n')) {
    const m = line.match(/^\s*\{(\w+), (\w+), \[\]Actor\{([^}]*)\}, \[\]Outcome\{(.*)\}\},?\s*$/);
    if (!m) continue;
    const name = (k) => consts.get(k) ?? k;
    const outcomes = [...m[4].matchAll(/\b([og])\(([^()]*)\)/g)].map((o) => {
      const parts = o[2].split(',').map((s) => s.trim());
      if (o[1] === 'o') return { guard: '', to: name(parts[0]), fx: parts.slice(1).map(name) };
      return { guard: name(parts[0]), to: name(parts[1]), fx: parts.slice(2).map(name) };
    });
    rows.push({ from: name(m[1]), cmd: name(m[2]), who: m[3].split(',').map((s) => name(s.trim())).join(', '), outcomes });
  }
  return rows;
}

export function run() {
  const diagram = path.join(docsDir, 'state-machine.md');
  const mach = path.join(repoRoot, 'apps/api/internal/domain/workflow/machine.go');
  const page = path.join(docsDir, 'architecture/state-machine.md');
  if (exists(diagram)) {
    const m = read(diagram).match(/```mermaid\n[\s\S]*?```/);
    if (!m) throw new Error('docs/state-machine.md has no mermaid block');
    writeBlock(page, 'state-machine', m[0]);
  } else console.warn('state machine: docs/state-machine.md not found');
  if (exists(mach)) {
    const rows = parseMachine(read(mach));
    const out = ['| From | Command | Who | Guard | To | Events |', '|---|---|---|---|---|---|'];
    for (const r of rows) for (const o of r.outcomes) out.push(`| \`${r.from}\` | \`${r.cmd}\` | ${r.who} | ${mdEscape(o.guard)} | \`${o.to}\` | ${o.fx.map((e) => `\`${e}\``).join(', ')} |`);
    writeBlock(page, 'transition-table', `${rows.length} transitions from \`apps/api/internal/domain/workflow/machine.go\`.\n\n${out.join('\n')}`);
    console.log(`state machine: ${rows.length} transitions`);
  }
}
if (process.argv[1]?.endsWith('gen-state.mjs')) run();
