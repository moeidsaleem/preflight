import { defineConfig, devices } from "@playwright/test";

const BASE_URL = process.env.BASE_URL ?? "http://localhost:8088";

// Desktop 1440 and phone 390. API-level specs run once (project "api"); UI specs run in both viewports.
export default defineConfig({
  testDir: "./tests",
  timeout: 90_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: [["list"], ["html", { open: "never" }], ["json", { outputFile: "test-results/results.json" }]],
  use: { baseURL: BASE_URL, trace: "retain-on-failure", screenshot: "only-on-failure", ignoreHTTPSErrors: false, locale: "en-GB", timezoneId: "Asia/Dubai" },
  projects: [
    { name: "api", testMatch: /.*\.api\.spec\.ts/ },
    { name: "desktop", testMatch: /.*\.ui\.spec\.ts/, use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } } },
    { name: "mobile", testMatch: /.*\.ui\.spec\.ts/, use: { ...devices["Pixel 7"], viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true } },
  ],
});
