import { defineConfig, devices } from "@playwright/test";

// Page-layer tests (ADR-017). `make e2e` runs the smoke project, the smoke test,
// the direct loads and approving from the inbox, against the Vite dev server, with the API stubbed; the
// self-hosted runner has no browser libraries, so they stay outside
// `make check` until it does. `make e2e-sign-in`
// runs the sign-in project on the local stack's real Keycloak, once per origin:
// AURO_E2E_ORIGIN picks it, and the registry's AURO_PUBLIC_URL must match.
const signInOrigin = process.env.AURO_E2E_ORIGIN ?? "http://127.0.0.1:8080";

export default defineConfig({
  testDir: "e2e",
  fullyParallel: true,
  reporter: "list",
  use: {
    trace: "retain-on-failure",
  },
  projects: [
    {
      name: "smoke",
      testMatch: ["smoke.spec.ts", "direct-loads.spec.ts", "approvals.spec.ts"],
      use: { ...devices["Desktop Chrome"], baseURL: "http://127.0.0.1:5173" },
    },
    {
      name: "sign-in",
      testMatch: "sign-in.spec.ts",
      use: { ...devices["Desktop Chrome"], baseURL: signInOrigin },
    },
  ],
  webServer: {
    command: "yarn dev --host 127.0.0.1 --port 5173 --strictPort",
    url: "http://127.0.0.1:5173",
    reuseExistingServer: true,
    timeout: 60_000,
  },
});
