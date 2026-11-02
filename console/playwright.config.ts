import { defineConfig, devices } from "@playwright/test";

// Page-layer tests (ADR-017). `make e2e` runs them locally against the Vite
// dev server; the self-hosted runner has no browser libraries, so they stay
// outside `make check` until it does.
export default defineConfig({
  testDir: "e2e",
  fullyParallel: true,
  reporter: "list",
  use: {
    baseURL: "http://127.0.0.1:5173",
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "yarn dev --host 127.0.0.1 --port 5173 --strictPort",
    url: "http://127.0.0.1:5173",
    reuseExistingServer: true,
    timeout: 60_000,
  },
});
