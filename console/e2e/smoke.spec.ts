import { expect, test } from "@playwright/test";

// The console renders only for a signed-in person, and the dev server has no
// Go server behind it here, so the API is answered in the browser. / lands an
// admin on /overview, whose lists are answered empty.
const emptySummary = {
  decisions: { all: 0, blocked: 0, rerouted: 0, flagged: 0, pending: 0 },
  approvalsWaiting: 0,
  aiInUse: { apps: 0, agents: 0, vendorAgents: 0 },
  policies: { activeAuroDefault: 0, activeCustom: 0, notApplied: 0, rulesInUse: 0, rulesShared: 0 },
};

test.beforeEach(async ({ page }) => {
  await page.route("**/api/v1/me", (route) =>
    route.fulfill({ json: { displayName: "Megan Carter", roles: ["admin"] } }),
  );
  await page.route("**/api/v1/deployment", (route) => route.fulfill({ json: {} }));
  await page.route(
    (url) => url.pathname === "/api/v1/summary",
    (route) => route.fulfill({ json: emptySummary }),
  );
  for (const list of ["decisions", "approvals", "policies", "evidence-packs"]) {
    await page.route(
      (url) => url.pathname === `/api/v1/${list}`,
      (route) => route.fulfill({ json: { items: [] } }),
    );
  }
});

// Disabled sidebar items still have the link role, so the live links are the
// ones Playwright doesn't count as disabled (aria-disabled).
test("the console loads at / and lands an admin on the Overview", async ({ page }) => {
  await page.goto("/");

  await page.waitForURL("**/overview");
  await expect(page.getByRole("heading", { name: "Overview", exact: true })).toBeVisible();
  const primary = page.getByRole("navigation", { name: "Primary" });
  await expect(primary.getByRole("link", { disabled: false })).toHaveText([
    "Overview",
    "Access control",
    "Audit trail",
    "Policies",
    "Inventory",
    "Evidence",
  ]);
  await expect(page.getByText("Megan Carter")).toBeVisible();
  await page.getByRole("button", { name: "Megan Carter" }).click();
  await expect(page.getByRole("menuitem", { name: "Log out" })).toBeVisible();
});

test("an approver with no other role lands on approvals", async ({ page }) => {
  await page.route("**/api/v1/me", (route) =>
    route.fulfill({ json: { displayName: "Jordan Blake", roles: ["approver"] } }),
  );

  await page.goto("/");

  await page.waitForURL("**/approvals");
  const primary = page.getByRole("navigation", { name: "Primary" });
  await expect(primary.getByRole("link", { disabled: false })).toHaveText(["Access control"]);
});

test("without a session, the console sends the browser to sign in and back", async ({ page }) => {
  await page.route("**/api/v1/me", (route) =>
    route.fulfill({
      status: 401,
      contentType: "application/problem+json",
      body: JSON.stringify({ type: "no-session", status: 401, title: "Sign in to use Auro." }),
    }),
  );
  await page.route("**/auth/login?*", (route) =>
    route.fulfill({ contentType: "text/html", body: "<h1>The issuer</h1>" }),
  );

  await page.goto("/decisions?status=denied&page=2");

  await page.waitForURL("**/auth/login?*");
  expect(new URL(page.url()).searchParams.get("return_to")).toBe("/decisions?status=denied&page=2");
});

// The Auro tokens and fonts. Computed colours come back as rgb(). The console is
// light only, so a device set to dark sees the same page.
for (const scheme of ["light", "dark"] as const) {
  test.describe(`on a device set to ${scheme}`, () => {
    test.use({ colorScheme: scheme });

    for (const path of ["/overview", "/access"]) {
      test(`${path} is light: white under Midnight`, async ({ page }) => {
        await page.goto(path);
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();

        const body = page.locator("body");
        await expect(body).toHaveCSS("background-color", "rgb(255, 255, 255)");
        await expect(body).toHaveCSS("color", "rgb(5, 0, 6)");
        await expect(page.locator(":root")).toHaveCSS("color-scheme", "light");
      });
    }
  });
}

test("the fonts load from the console's own origin, and nothing else does", async ({
  page,
  baseURL,
}) => {
  const origin = new URL(baseURL ?? "").origin;
  const offOrigin: string[] = [];
  page.on("request", (request) => {
    const url = request.url();
    if (!url.startsWith("data:") && new URL(url).origin !== origin) offOrigin.push(url);
  });

  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Overview", exact: true })).toBeVisible();

  await expect(page.locator("body")).toHaveCSS("font-family", /^"Funnel Display"/);
  // fonts.check() is also true when no face for the family exists at all, so
  // this looks for a loaded one.
  const loaded = await page.evaluate(async () => {
    await document.fonts.ready;
    return [...document.fonts].some(
      (face) => face.family.replaceAll('"', "") === "Funnel Display" && face.status === "loaded",
    );
  });
  expect(loaded).toBe(true);
  expect(offOrigin).toEqual([]);
});
