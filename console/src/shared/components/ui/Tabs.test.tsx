import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { Tab, TabList, TabPanel, Tabs } from "./Tabs";

function Inbox({
  selectedKey,
  onSelectionChange,
}: {
  selectedKey: string;
  onSelectionChange: (key: string) => void;
}) {
  return (
    <Tabs selectedKey={selectedKey} onSelectionChange={onSelectionChange}>
      <header>
        <TabList aria-label="Approvals">
          <Tab id="waiting">Waiting</Tab>
          <Tab id="decided">Decided</Tab>
          <Tab id="all">All</Tab>
        </TabList>
      </header>
      <main>
        <TabPanel id={selectedKey}>The {selectedKey} list</TabPanel>
      </main>
    </Tabs>
  );
}

/** A caller that takes each change, as a route does when it writes `?tab=`. */
function Hosted() {
  const [key, setKey] = useState("waiting");
  return <Inbox selectedKey={key} onSelectionChange={setKey} />;
}

describe("Tabs", () => {
  // "arrow keys".
  it("moves focus to the next tab on the right arrow key, and reports it", async () => {
    const user = userEvent.setup();
    const onSelectionChange = vi.fn();
    render(<Inbox selectedKey="waiting" onSelectionChange={onSelectionChange} />);

    await user.tab();
    expect(screen.getByRole("tab", { name: "Waiting" })).toHaveFocus();
    await user.keyboard("{ArrowRight}");

    expect(screen.getByRole("tab", { name: "Decided" })).toHaveFocus();
    expect(onSelectionChange).toHaveBeenCalledWith("decided");
  });

  // "an enabled control".
  it("shows a pointer on each tab", () => {
    render(<Inbox selectedKey="waiting" onSelectionChange={() => {}} />);

    for (const tab of screen.getAllByRole("tab")) expect(tab).toHaveClass("cursor-pointer");
  });

  // "controlled".
  it("keeps the caller's tab selected when the caller keeps it", async () => {
    const user = userEvent.setup();
    const onSelectionChange = vi.fn();
    render(<Inbox selectedKey="waiting" onSelectionChange={onSelectionChange} />);

    await user.click(screen.getByRole("tab", { name: "Decided" }));

    expect(onSelectionChange).toHaveBeenCalledWith("decided");
    expect(screen.getByRole("tab", { name: "Waiting" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tab", { name: "Decided" })).toHaveAttribute("aria-selected", "false");
    expect(screen.getByRole("tabpanel")).toHaveTextContent("The waiting list");
  });

  it("follows the caller when it takes the change", async () => {
    const user = userEvent.setup();
    render(<Hosted />);

    await user.click(screen.getByRole("tab", { name: "All" }));

    expect(screen.getByRole("tab", { name: "All" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tabpanel")).toHaveTextContent("The all list");
  });

  // "a tab names its panel".
  it("links the selected tab and its panel across the page", () => {
    render(<Inbox selectedKey="decided" onSelectionChange={() => {}} />);

    const tab = screen.getByRole("tab", { name: "Decided" });
    const panel = screen.getByRole("tabpanel", { name: "Decided" });
    expect(tab).toHaveAttribute("aria-controls", panel.id);
    expect(panel).toHaveAttribute("aria-labelledby", tab.id);
  });

  it("takes an accessible name for a tab whose text reads badly", () => {
    render(
      <Tabs selectedKey="waiting" onSelectionChange={() => {}}>
        <TabList aria-label="Approvals">
          <Tab id="waiting" aria-label="Waiting, 2">
            Waiting 2
          </Tab>
        </TabList>
      </Tabs>,
    );

    expect(screen.getByRole("tab", { name: "Waiting, 2" })).toBeInTheDocument();
  });
});
