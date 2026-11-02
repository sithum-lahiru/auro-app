import { expect, test } from "@playwright/test";

test("the console loads at /", async ({ page }) => {
  await page.goto("/");

  await expect(page.getByRole("heading", { name: "Nothing to show yet" })).toBeVisible();
});
