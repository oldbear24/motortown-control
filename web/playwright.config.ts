import { defineConfig, devices } from "@playwright/test";

const port = Number(process.env.E2E_PORT ?? 8097);

export default defineConfig({
  testDir: "e2e",
  timeout: 90_000,
  expect: { timeout: 15_000 },
  workers: 1, // the tests share one server and build on each other
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: { baseURL: `http://localhost:${port}`, channel: "chrome", trace: "retain-on-failure", screenshot: "only-on-failure" },
  projects: [{ name: "desktop", use: { ...devices["Desktop Chrome"], channel: "chrome", viewport: { width: 1360, height: 860 } } }],
  webServer: { command: "node e2e/server.mjs", url: `http://localhost:${port}/api/fleet/v1/health`, env: { E2E_PORT: String(port) }, timeout: 60_000, reuseExistingServer: false, gracefulShutdown: { signal: "SIGTERM", timeout: 5000 } },
});
