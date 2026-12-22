import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { type ScreenGroup, screenGroups } from "../constants/screens";
import { Sidebar } from "./Sidebar";

const all = ["Overview", "Access control", "Audit trail", "Policies", "Inventory", "Evidence"];
// Set aside for now, so they show but can't be opened.
const setAside = ["Audit trail", "Evidence"];
const live = all.filter((label) => !setAside.includes(label));

function renderAdmin(currentPath = "/decisions") {
  render(<Sidebar groups={screenGroups} currentPath={currentPath} />);
  return screen.getByRole("navigation", { name: "Primary" });
}

describe("Sidebar", () => {
  it("shows an admin's four groups and six items, with only the live ones clickable", () => {
    const nav = renderAdmin();

    // "the sidebar has no headings": the groups' labels name their lists.
    expect(within(nav).queryByRole("heading")).not.toBeInTheDocument();
    const lists = within(nav).getAllByRole("list");
    expect(lists).toHaveLength(4);
    for (const [index, name] of ["Platform", "Govern", "Catalogue", "Spend and proof"].entries()) {
      expect(lists[index]).toHaveAccessibleName(name);
    }
    const items = within(nav).getAllByRole("link");
    expect(items.map((item) => item.textContent)).toEqual(all);
    for (const item of items) {
      if (setAside.includes(item.textContent ?? "")) {
        expect(item).toHaveAttribute("aria-disabled", "true");
        expect(item).not.toHaveAttribute("href");
      } else {
        expect(item).toHaveAttribute("href");
      }
    }
  });

  it("puts each group's items in a list named by its label", () => {
    const nav = renderAdmin();

    const platform = within(nav).getByRole("list", { name: "Platform" });
    expect(
      within(platform)
        .getAllByRole("link")
        .map((item) => item.textContent),
    ).toEqual(["Overview", "Access control", "Audit trail"]);
  });

  it("lets Tab reach only the live links, and gives a disabled item the link role", async () => {
    const user = userEvent.setup();
    const groups: ScreenGroup[] = [
      ...screenGroups,
      { label: "Later", screens: [{ label: "Insights", icon: "insights", roles: ["admin"] }] },
    ];
    render(<Sidebar groups={groups} currentPath="/decisions" />);

    const reached: (string | null)[] = [];
    for (const _ of live) {
      await user.tab();
      reached.push(document.activeElement?.textContent ?? null);
    }
    await user.tab();

    expect(reached).toEqual(live);
    expect(document.activeElement).toBe(document.body);
    const insights = screen.getByRole("link", { name: "Insights" });
    expect(insights).toHaveAttribute("aria-disabled", "true");
    expect(insights).not.toHaveAttribute("href");
  });

  it("shows the waiting count beside Access control, hidden from screen readers", () => {
    render(<Sidebar groups={screenGroups} currentPath="/decisions" waiting={3} />);

    const access = screen.getByRole("link", { name: "Access control, 3 waiting for you" });
    expect(within(access).getByText("3")).toHaveAttribute("aria-hidden", "true");
  });

  it.each([undefined, 0])("shows no count when waiting is %s", (waiting) => {
    render(<Sidebar groups={screenGroups} currentPath="/decisions" waiting={waiting} />);

    expect(screen.getByRole("link", { name: "Access control" })).toHaveTextContent(
      /^Access control$/,
    );
  });

  it("marks only the open screen as the current page", () => {
    renderAdmin("/access");

    const current = screen
      .getAllByRole("link")
      .filter((link) => link.getAttribute("aria-current") === "page");
    expect(current.map((link) => link.textContent)).toEqual(["Access control"]);
  });
});
