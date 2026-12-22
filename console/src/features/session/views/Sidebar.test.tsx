import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { screenGroups } from "../constants/screens";
import { Sidebar } from "./Sidebar";

function renderAdmin(currentPath = "/decisions") {
  render(<Sidebar groups={screenGroups} currentPath={currentPath} />);
  return screen.getByRole("navigation", { name: "Primary" });
}

describe("Sidebar", () => {
  it("shows an admin's four groups and sixteen items, with nine live links", () => {
    const nav = renderAdmin();

    // "the sidebar has no headings": the groups' labels name their lists.
    expect(within(nav).queryByRole("heading")).not.toBeInTheDocument();
    const lists = within(nav).getAllByRole("list");
    expect(lists).toHaveLength(4);
    for (const [index, name] of ["Platform", "Govern", "Catalogue", "Spend and proof"].entries()) {
      expect(lists[index]).toHaveAccessibleName(name);
    }
    const items = within(nav).getAllByRole("link");
    expect(items).toHaveLength(16);
    const live = items.filter((item) => item.hasAttribute("href"));
    expect(live.map((item) => item.textContent)).toEqual([
      "Overview",
      "Approvals",
      "Access control",
      "Audit trail",
      "Policies",
      "Rules",
      "Agents and MCP",
      "Microsoft",
      "Evidence",
    ]);
    const disabled = items.filter((item) => !item.hasAttribute("href"));
    expect(disabled).toHaveLength(7);
    for (const item of disabled) expect(item).toHaveAttribute("aria-disabled", "true");
  });

  it("puts each group's items in a list named by its label", () => {
    const nav = renderAdmin();

    const govern = within(nav).getByRole("list", { name: "Govern" });
    expect(
      within(govern)
        .getAllByRole("link")
        .map((item) => item.textContent),
    ).toEqual(["Policies", "Rules", "Models"]);
  });

  it("lets Tab reach only the live links, and gives a disabled item the link role", async () => {
    const user = userEvent.setup();
    renderAdmin();

    const reached: (string | null)[] = [];
    for (let i = 0; i < 9; i += 1) {
      await user.tab();
      reached.push(document.activeElement?.textContent ?? null);
    }
    await user.tab();

    expect(reached).toEqual([
      "Overview",
      "Approvals",
      "Access control",
      "Audit trail",
      "Policies",
      "Rules",
      "Agents and MCP",
      "Microsoft",
      "Evidence",
    ]);
    expect(document.activeElement).toBe(document.body);
    const insights = screen.getByRole("link", { name: "Insights" });
    expect(insights).toHaveAttribute("aria-disabled", "true");
    expect(insights).not.toHaveAttribute("href");
  });

  it("shows the waiting count beside Approvals, hidden from screen readers", () => {
    render(<Sidebar groups={screenGroups} currentPath="/decisions" waiting={3} />);

    const approvals = screen.getByRole("link", { name: "Approvals, 3 waiting" });
    expect(within(approvals).getByText("3")).toHaveAttribute("aria-hidden", "true");
  });

  it.each([undefined, 0])("shows no count when waiting is %s", (waiting) => {
    render(<Sidebar groups={screenGroups} currentPath="/decisions" waiting={waiting} />);

    expect(screen.getByRole("link", { name: "Approvals" })).toHaveTextContent(/^Approvals$/);
  });

  it("marks only the open screen as the current page", () => {
    renderAdmin("/approvals");

    expect(screen.getByRole("link", { name: "Approvals" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "Audit trail" })).not.toHaveAttribute("aria-current");
    expect(screen.getByRole("link", { name: "Evidence" })).not.toHaveAttribute("aria-current");
  });
});
