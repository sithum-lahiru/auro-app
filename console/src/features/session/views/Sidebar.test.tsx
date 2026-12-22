import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { type Screen, screens } from "../constants/screens";
import { Sidebar } from "./Sidebar";

const all = ["Overview", "Access control", "Audit trail", "Policies", "Inventory", "Evidence"];
// Set aside for now, so they show but can't be opened.
const setAside = ["Audit trail", "Evidence"];
const live = all.filter((label) => !setAside.includes(label));

function renderAdmin(currentPath = "/decisions") {
  render(<Sidebar screens={screens} currentPath={currentPath} />);
  return screen.getByRole("navigation", { name: "Primary" });
}

describe("Sidebar", () => {
  it("shows an admin's six items in one list, with only the live ones clickable", () => {
    const nav = renderAdmin();

    expect(within(nav).queryByRole("heading")).not.toBeInTheDocument();
    expect(within(nav).getAllByRole("list")).toHaveLength(1);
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

  it("lets Tab reach only the live links, and gives a disabled item the link role", async () => {
    const user = userEvent.setup();
    const more: Screen[] = [...screens, { label: "Insights", icon: "insights", roles: ["admin"] }];
    render(<Sidebar screens={more} currentPath="/decisions" />);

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
    render(<Sidebar screens={screens} currentPath="/decisions" waiting={3} />);

    const access = screen.getByRole("link", { name: "Access control, 3 waiting" });
    expect(within(access).getByText("3")).toHaveAttribute("aria-hidden", "true");
  });

  it.each([undefined, 0])("shows no count when waiting is %s", (waiting) => {
    render(<Sidebar screens={screens} currentPath="/decisions" waiting={waiting} />);

    expect(screen.getByRole("link", { name: "Access control" })).toHaveTextContent(
      /^Access control$/,
    );
  });

  it("keeps every item's name when collapsed, and shows it as a tooltip", async () => {
    const user = userEvent.setup();
    render(<Sidebar screens={screens} currentPath="/decisions" waiting={3} isCollapsed />);

    expect(screen.getAllByRole("link")).toHaveLength(all.length);
    expect(screen.getByRole("link", { name: "Access control, 3 waiting" })).toBeInTheDocument();

    await user.tab();

    expect(await screen.findByRole("tooltip")).toHaveTextContent("Overview");
  });

  it("marks only the open screen as the current page", () => {
    renderAdmin("/access");

    const current = screen
      .getAllByRole("link")
      .filter((link) => link.getAttribute("aria-current") === "page");
    expect(current.map((link) => link.textContent)).toEqual(["Access control"]);
  });
});
