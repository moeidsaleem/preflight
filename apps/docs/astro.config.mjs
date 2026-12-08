import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import { remarkMermaidSource, rehypeMermaidRender, rehypeWrapTables } from './plugins/mermaid.mjs';

const section = (label, items) => ({ label, items });

export default defineConfig({
  site: 'https://preflight.atrix.dev',
  base: '/docs',
  outDir: 'dist',
  trailingSlash: 'always',
  markdown: {
    remarkPlugins: [remarkMermaidSource],
    rehypePlugins: [rehypeMermaidRender, rehypeWrapTables],
  },
  integrations: [
    starlight({
      title: 'Preflight docs',
      description: 'Spend approvals for Orvane Group. Product, architecture, API, operations and tests.',
      logo: { src: './src/assets/mark.svg', alt: 'Preflight' },
      favicon: '/favicon.svg',
      customCss: ['./src/styles/generated/tokens.css', './src/styles/theme.css'],
      editLink: { baseUrl: 'https://github.com/moeidsaleem/preflight/edit/main/docs/' },
      lastUpdated: false,
      pagination: true,
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/moeidsaleem/preflight' }],
      sidebar: [
        section('1. Overview', [{ slug: 'overview' }, { slug: 'tour' }]),
        section('2. Requirements', [{ slug: 'traceability', label: 'Requirements traceability' }]),
        section('3. User guides', [
          { slug: 'guides/requester' }, { slug: 'guides/line-manager' }, { slug: 'guides/it-approver' },
          { slug: 'guides/coo' }, { slug: 'guides/finance' }, { slug: 'guides/admin' }, { slug: 'guides/auditor' },
        ]),
        section('4. Architecture', [
          { slug: 'architecture' }, { slug: 'architecture/system' }, { slug: 'architecture/state-machine' },
          { slug: 'architecture/approval-engine' }, { slug: 'architecture/events' }, { slug: 'architecture/data-model' },
          { slug: 'architecture/security' }, { slug: 'architecture/idempotency' }, { slug: 'architecture/observability' },
        ]),
        section('5. API and MCP', [
          { slug: 'api-reference', label: 'API reference' }, { slug: 'events-reference' }, { slug: 'mcp', label: 'MCP tools' },
        ]),
        section('6. AI', [{ slug: 'ai' }]),
        section('7. Operations', [{ slug: 'operations' }, { slug: 'runbook' }]),
        section('8. Testing', [{ slug: 'testing' }]),
        section('9. Decisions and notes', [
          { slug: 'adr' }, { slug: 'assumptions' }, { slug: 'open-questions' }, { slug: 'note' }, { slug: 'changelog' },
        ]),
        section('10. Demo guide', [{ slug: 'demo' }, { slug: 'demo-users' }]),
      ],
    }),
  ],
});
