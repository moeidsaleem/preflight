import { fileURLToPath, URL } from 'node:url'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  cacheDir: process.env.VITE_CACHE ?? 'node_modules/.vite',
  plugins: [react(), tailwindcss()],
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
