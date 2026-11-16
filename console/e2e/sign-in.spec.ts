import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { type BrowserContext, expect, type Page, test } from "@playwright/test";

// The sign-in walkthrough (AURO-71) on the local stack's real Keycloak. It needs
// make up, make db-reset, and the registry running with AURO_PUBLIC_URL set to
// this run's origin. make e2e-sign-in runs it once per origin: 8080 is Go's gate,
// and 5173 is the console's own 401 path, with Vite proxying to the registry.

// The realm's fictional Northwind users all share this password (config/keycloak).
const password = "northwind-dev";

test.beforeAll(async ({ request, baseURL }) => {
  const login = await request.get("/auth/login", { maxRedirects: 0 });
  const redirectURI = new URL(login.headers().location ?? "", baseURL).searchParams.get(
    "redirect_uri",
  );
  expect(
    redirectURI,
    `the registry signs in for another origin: run it with AURO_PUBLIC_URL=${baseURL}`,
  ).toBe(`${baseURL}/auth/callback`);
});

async function signIn(page: Page, user: string) {
  await page.locator("#username").fill(user);
  await page.locator("#password").fill(password);
  await page.locator("#kc-login").click();
}

// sessionCookie is the session cookie's value, which the page itself can't read.
async function sessionCookie(context: BrowserContext) {
  const cookie = (await context.cookies()).find((c) => c.name.endsWith("auro_session"));
  expect(cookie, "no session cookie").toBeDefined();
  return cookie?.value ?? "";
}

// endSession deletes the session's row, as an administrator or the idle rule would.
function endSession(cookie: string) {
  expect(cookie).toMatch(/^[A-Za-z0-9_-]{43}$/);
  const id = createHash("sha256").update(cookie).digest("hex");
  execFileSync("docker", [
    ...["compose", "--env-file", "../.env", "-f", "../deploy/compose/compose.yaml"],
    ...["exec", "-T", "postgres", "sh", "-c"],
    `psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "DELETE FROM auth.session WHERE id = decode('${id}', 'hex')"`,
  ]);
}

test("a pasted link survives sign-in", async ({ page, baseURL }) => {
  const pasted = "/decisions?entryPoint=hook&result=deny";
  await page.goto(pasted);
  await signIn(page, "maya.chen");

  await page.waitForURL(`${baseURL}${pasted}`);
  await expect(page.getByText("Maya Chen")).toBeVisible();
  await expect(page.getByText("admin", { exact: true })).toBeVisible();
});

for (const { user, role } of [
  { user: "jordan.blake", role: "approver" },
  { user: "priya.nair", role: "auditor" },
]) {
  test(`each role: ${user}`, async ({ page }) => {
    await page.goto("/");
    await signIn(page, user);

    await expect(page.getByText(role, { exact: true })).toBeVisible();
  });
}

test("a session ending mid-use", async ({ page, context, baseURL }) => {
  await page.goto("/");
  await signIn(page, "maya.chen");
  await expect(page.getByText("Maya Chen")).toBeVisible();
  endSession(await sessionCookie(context));

  let logins = 0;
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/auth/login") logins++;
  });
  const next = "/decisions?result=allow";
  await page.goto(next);

  // Keycloak still has its own session, so it sends the browser straight back.
  await page.waitForURL(`${baseURL}${next}`);
  await expect(page.getByText("Maya Chen")).toBeVisible();
  expect(logins, "the browser went to sign in more than once").toBe(1);
});

test("signing out", async ({ page }) => {
  await page.goto("/");
  await signIn(page, "maya.chen");
  await page.getByRole("button", { name: "Sign out" }).click();

  // We keep no ID token to send back, so Keycloak asks before ending its session.
  await page.locator("#kc-logout").click();

  await expect(page.locator("#username")).toBeVisible();
});

test("no token in the browser", async ({ page, context }) => {
  await page.goto("/");
  await signIn(page, "maya.chen");
  await expect(page.getByText("Maya Chen")).toBeVisible();

  const cookie = await sessionCookie(context);
  const visible = await page.evaluate(() =>
    [document.cookie, JSON.stringify(localStorage), JSON.stringify(sessionStorage)].join("\n"),
  );
  expect(visible).not.toContain(cookie);
  expect(visible, "a JWT is visible to the page").not.toMatch(/eyJ[\w-]+\.[\w-]+\./);
});
