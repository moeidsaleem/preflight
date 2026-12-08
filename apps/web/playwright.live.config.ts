import { defineConfig } from '@playwright/test'

/** Runs the specs under e2e/live against a real API (default: the local dev stack on :8088 through the Vite proxy). */
export default defineConfig({
  testDir: './e2e/live',
  timeout: 90_000,
  workers: 1,
  reporter: [['list']],
  globalSetup: './e2e/live/setup.ts',
  use: { baseURL: process.env.LIVE_WEB ?? 'http://localhost:5173', trace: 'retain-on-failure', viewport: { width: 1440, height: 900 } },
})
