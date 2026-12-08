import { visit } from 'unist-util-visit';
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { fileURLToPath } from 'node:url';

const cacheDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../mermaid-cache');
const THEME_VERSION = 'v1';
// Rendered SVGs are cached by content hash and committed, so a build in a container with no
// browser (the Docker image) works. MERMAID_CACHE_ONLY=1 turns a cache miss into an error.
const key = (src, theme) => crypto.createHash('sha256').update(`${THEME_VERSION}\n${theme}\n${src}`).digest('hex').slice(0, 24);
const cached = (src, theme) => { const f = path.join(cacheDir, `${key(src, theme)}.svg`); return fs.existsSync(f) ? fs.readFileSync(f, 'utf8') : null; };
const store = (src, theme, svg) => { fs.mkdirSync(cacheDir, { recursive: true }); fs.writeFileSync(path.join(cacheDir, `${key(src, theme)}.svg`), svg); };

// Mermaid diagrams are rendered at build time (headless Chromium via Playwright).
// Each diagram is rendered twice (light and dark) and CSS picks one from data-theme.
// A remark step hides the fence from Expressive Code; a rehype step renders it.

export function remarkMermaidSource() {
  return (tree) => {
    visit(tree, 'code', (node, index, parent) => {
      if (node.lang !== 'mermaid' || !parent) return;
      parent.children[index] = {
        type: 'mermaidSource',
        data: { hName: 'pre', hProperties: { className: ['mermaid-src'] }, hChildren: [{ type: 'text', value: node.value }] },
      };
    });
  };
}

const base = {
  fontFamily: 'Switzer, ui-sans-serif, system-ui, sans-serif',
  fontSize: '14px',
};
const light = {
  ...base,
  background: '#ffffff', primaryColor: '#e6edf2', primaryTextColor: '#2c2d32', primaryBorderColor: '#2d5167',
  lineColor: '#524b44', secondaryColor: '#f4f0ea', tertiaryColor: '#faf8f4', textColor: '#2c2d32',
  noteBkgColor: '#f3e9d6', noteTextColor: '#2c2d32', noteBorderColor: '#b1a9a0', edgeLabelBackground: '#ffffff',
  clusterBkg: '#faf8f4', clusterBorder: '#d3cfcb', actorBkg: '#e6edf2', actorBorder: '#2d5167', actorTextColor: '#2c2d32',
  signalColor: '#524b44', signalTextColor: '#2c2d32', labelBoxBkgColor: '#f4f0ea', labelTextColor: '#2c2d32',
  attributeBackgroundColorOdd: '#ffffff', attributeBackgroundColorEven: '#faf8f4',
};
const dark = {
  ...base,
  background: '#1f2024', primaryColor: '#1d2a33', primaryTextColor: '#f1ede6', primaryBorderColor: '#7fa6c1',
  lineColor: '#c9c2b8', secondaryColor: '#232428', tertiaryColor: '#17171a', textColor: '#f1ede6',
  noteBkgColor: '#2c2417', noteTextColor: '#f1ede6', noteBorderColor: '#4a4b51', edgeLabelBackground: '#1f2024',
  clusterBkg: '#232428', clusterBorder: '#34353a', actorBkg: '#1d2a33', actorBorder: '#7fa6c1', actorTextColor: '#f1ede6',
  signalColor: '#c9c2b8', signalTextColor: '#f1ede6', labelBoxBkgColor: '#232428', labelTextColor: '#f1ede6',
  attributeBackgroundColorOdd: '#1f2024', attributeBackgroundColorEven: '#232428',
};

let renderer;
let counter = 0;

export function rehypeMermaidRender() {
  return async (tree) => {
    const found = [];
    visit(tree, 'element', (node, index, parent) => {
      if (node.tagName === 'pre' && node.properties?.className?.includes('mermaid-src')) {
        found.push({ node, index, parent, src: node.children.map((c) => c.value ?? '').join('') });
      }
    });
    if (!found.length) return;
    const out = found.map((f) => ({ light: cached(f.src, 'light'), dark: cached(f.src, 'dark') }));
    const todo = found.map((f, i) => i).filter((i) => !out[i].light || !out[i].dark);
    if (todo.length) {
      if (process.env.MERMAID_CACHE_ONLY === '1') throw new Error(`Mermaid cache miss for ${todo.length} diagram(s); run pnpm build locally and commit apps/docs/mermaid-cache`);
      const { createMermaidRenderer } = await import('mermaid-isomorphic');
      renderer ??= createMermaidRenderer();
      const sources = todo.map((i) => found[i].src);
      const run = (theme, vars) =>
        renderer(sources, {
          prefix: `mm${counter++}`,
          mermaidConfig: { theme: 'base', themeVariables: { ...vars, darkMode: theme === 'dark' }, securityLevel: 'strict' },
        });
      const [l, d] = [await run('light', light), await run('dark', dark)];
      todo.forEach((i, j) => {
        for (const [theme, res] of [['light', l[j]], ['dark', d[j]]]) {
          if (res.status !== 'fulfilled') throw new Error(`Mermaid render failed: ${res.reason?.message ?? res.reason}\n---\n${found[i].src}`);
          out[i][theme] = res.value.svg;
          store(found[i].src, theme, res.value.svg);
        }
      });
    }
    const svgToHast = async (svg) => {
      const { fromHtml } = await import('hast-util-from-html');
      return fromHtml(svg, { fragment: true, space: 'svg' }).children;
    };
    for (let i = 0; i < found.length; i++) {
      const { node } = found[i];
      node.tagName = 'figure';
      node.properties = { className: ['mermaid-fig'], role: 'img', ariaLabel: 'Diagram. The text of the diagram is in the page source.' };
      node.children = [
        { type: 'element', tagName: 'div', properties: { className: ['mm-light'] }, children: await svgToHast(out[i].light) },
        { type: 'element', tagName: 'div', properties: { className: ['mm-dark'] }, children: await svgToHast(out[i].dark) },
      ];
    }
  };
}

// Wraps every table in a scrollable container so wide tables work on a phone.
export function rehypeWrapTables() {
  return (tree) => {
    visit(tree, 'element', (node, index, parent) => {
      if (node.tagName !== 'table' || !parent || parent.properties?.className?.includes('table-wrap')) return;
      parent.children[index] = { type: 'element', tagName: 'div', properties: { className: ['table-wrap'], tabIndex: 0, role: 'region', ariaLabel: 'Table, scrolls sideways' }, children: [node] };
      return 'skip';
    });
  };
}
