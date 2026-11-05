import { expect, test } from "@playwright/test";

// The console renders only for a signed-in person, and the dev server has no
// Go server behind it here, so /api/v1/me is answered in the browser.
test.beforeEach(async ({ page }) => {
  await page.route("**/api/v1/me", (route) =>
    route.fulfill({ json: { displayName: "Maya Chen", roles: ["admin"] } }),
  );
});

test("the console loads at /", async ({ page }) => {
  await page.goto("/");

  await expect(page.getByRole("heading", { name: "Nothing to show yet" })).toBeVisible();
  await expect(page.getByText("Maya Chen")).toBeVisible();
  await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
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
