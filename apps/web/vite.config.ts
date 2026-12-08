import { fileURLToPath, URL } from 'node:url'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vitest/config'
import type { Plugin } from 'vite'

/** Inlines the stylesheet into index.html so first paint needs no extra round trip (style-src allows inline). */
function inlineCss(): Plugin {
  return {
    name: 'pf-inline-css',
    enforce: 'post',
    transformIndexHtml: {
      order: 'post',
      handler(html, ctx) {
        if (!ctx.bundle) return html
        return html.replace(/<link rel="stylesheet"[^>]*href="\/([^"]+\.css)"[^>]*>/g, (m, file: string) => {
          const asset = ctx.bundle?.[file]
          if (!asset || asset.type !== 'asset') return m
          const css = String(asset.source)
          delete ctx.bundle![file]
          return `<style>${css}</style>`
        })
      },
    },
  }
}

export default defineConfig({
  cacheDir: process.env.VITE_CACHE ?? 'node_modules/.vite',
  plugins: [react(), tailwindcss(), inlineCss()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  build: {
    target: 'es2022',
    chunkSizeWarningLimit: 1000,
    rollupOptions: {
      output: {
        manualChunks(id: string) {
          if (id.includes('preload-helper') || id.includes('commonjsHelpers') || id.startsWith('\0')) return 'react'
          if (!id.includes('node_modules')) return undefined
          if (/node_modules\/(\.pnpm\/[^/]+\/node_modules\/)?(react|react-dom|scheduler)\//.test(id)) return 'react'
          if (/@tanstack\//.test(id)) return 'tanstack'
          if (/\/three\/|@react-three|its-fine|react-reconciler|zustand|suspend-react|troika|meshline|maath|camera-controls|detect-gpu|three-mesh-bvh|three-stdlib|potpack|tunnel-rat|stats-gl|hls\.js|use-sync-external-store/.test(id)) return 'three'
          return undefined
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: { '/api': { target: process.env.API_URL ?? 'http://localhost:8080', changeOrigin: false } },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    css: false,
  },
})
