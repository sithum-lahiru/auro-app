import { expect, test } from "@playwright/test";
import type { ApprovalSummary, Me } from "../src/shared/api/model";

// Jordan approves scene 4's approval in its panel beside the inbox (AURO-132,
// AURO-40). The dev server has no Go server behind it, so the API is answered
// in the browser with a fictional Northwind approval, which leaves the pending
// list once approved.

const jordan = {
  id: "7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d",
  type: "person",
  displayName: "Jordan Blake",
} as const;

const scene4: ApprovalSummary = {
  id: "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
  status: "pending",
  requestedAt: "2026-11-12T09:00:00Z",
  // Far ahead, since the panel hides the buttons once the clock passes it.
  expiresAt: "2099-11-13T09:00:00Z",
  actor: {
    id: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a12",
    type: "agent",
    displayName: "Applicant helper",
  },
  onBehalfOf: {
    id: "2b3c4d5e-6f70-4182-93a4-b5c6d7e8f901",
    type: "person",
    displayName: "Megan Carter",
  },
  action: "call",
  resource: {
    id: "4d5e6f70-8192-43a4-b5c6-d7e8f90a1b23",
    type: "tool",
    displayName: "Update a case",
  },
  approverGroup: {
    id: "5e6f7081-92a3-44b5-c6d7-e8f90a1b2c34",
    key: "finance-leads",
    displayName: "Finance leads",
  },
  // Jordan is in Finance leads, so the panel offers the buttons.
  canDecide: true,
};

test("an approver approves in the panel, and the row leaves the pending list", async ({ page }) => {
  let approved = false;
  const bodies: unknown[] = [];
  await page.route("**/api/v1/me", (route) =>
    route.fulfill({ json: { displayName: "Jordan Blake", roles: ["approver"] } satisfies Me }),
  );
  await page.route(
    (url) => url.pathname === "/api/v1/approvals",
    (route) => route.fulfill({ json: { items: approved ? [] : [scene4] } }),
  );
  await page.route(`**/api/v1/approvals/${scene4.id}/approve`, (route) => {
    bodies.push(route.request().postDataJSON());
    approved = true;
    return route.fulfill({
      json: {
        ...scene4,
        status: "approved",
        decidedAt: "2026-11-12T09:05:00Z",
        decidedBy: jordan,
      } satisfies ApprovalSummary,
    });
  });

  await page.goto("/approvals");
  const approvals = page.getByRole("grid", { name: "Approvals" });
  await expect(approvals.getByText("Applicant helper")).toBeVisible();
  // The table has no buttons: a row opens in the panel, where it's decided.
  await expect(approvals.getByRole("button")).toHaveCount(0);

  await approvals.getByText("Applicant helper").click();
  const panel = page.getByRole("region", { name: "Update a case" });
  await expect(panel).toBeVisible();
  await expect(page).toHaveURL(`/approvals?approval=${scene4.id}`);
  await panel.getByRole("button", { name: "Approve" }).click();

  await expect(panel).toBeHidden();
  await expect(page).toHaveURL("/approvals");
  await expect(page.getByRole("heading", { name: "No pending approvals" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "No pending approvals" })).toBeFocused();
  expect(bodies).toEqual([{}]);
});

// AURO-192: the inbox refreshes every 10 seconds. The clock is installed before
// the page loads, so TanStack's interval runs on it.
test("the approval leaves the inbox in the browser when it's decided elsewhere", async ({
  page,
}) => {
  let listed = true;
  await page.clock.install();
  await page.route("**/api/v1/me", (route) =>
    route.fulfill({ json: { displayName: "Jordan Blake", roles: ["approver"] } satisfies Me }),
  );
  await page.route(
    (url) => url.pathname === "/api/v1/approvals",
    (route) => route.fulfill({ json: { items: listed ? [scene4] : [] } }),
  );

  await page.goto("/approvals");
  const approvals = page.getByRole("grid", { name: "Approvals" });
  await expect(approvals.getByText("Applicant helper")).toBeVisible();
  const focused = () =>
    page.evaluate(() => `${document.activeElement?.tagName}#${document.activeElement?.id}`);
  const before = await focused();

  listed = false;
  await page.clock.runFor(10_000);

  await expect(page.getByRole("heading", { name: "No pending approvals" })).toBeVisible();
  await expect(page).toHaveURL("/approvals");
  expect(await focused()).toBe(before);
});
