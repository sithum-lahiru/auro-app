import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactElement } from "react";
import { describe, expect, it } from "vitest";
import { Button } from "./Button";
import { Link } from "./Link";
import { Menu } from "./Menu";
import { Select } from "./Select";
import { Table } from "./Table";
import { Tab, TabList, Tabs } from "./Tabs";
import { TextArea } from "./TextArea";

type Decision = { id: string; agent: string; result: string };

const decisions: Decision[] = [
  { id: "dec-0041", agent: "Tenancy assistant", result: "Allowed" },
  { id: "dec-0042", agent: "Repairs triage", result: "Blocked" },
];

const table = (
  <Table<Decision>
    aria-label="Decisions"
    columns={[
      { id: "agent", name: "Agent", isRowHeader: true },
      { id: "result", name: "Result" },
    ]}
    rows={decisions}
    rowKey={(row) => row.id}
    renderCell={(row, columnId) => (columnId === "agent" ? row.agent : row.result)}
    onRowAction={() => {}}
  />
);

const select = (
  <Select
    label="Result"
    options={[
      { id: "all", label: "All results" },
      { id: "allowed", label: "Allowed" },
    ]}
    value="all"
    onChange={() => {}}
  />
);

const menu = (
  <Menu
    label="Your account"
    options={[{ id: "log-out", label: "Log out", icon: "log-out", onAction: () => {} }]}
  >
    Megan Carter
  </Menu>
);

const tabs = (
  <Tabs selectedKey="waiting" onSelectionChange={() => {}}>
    <TabList aria-label="Approvals">
      <Tab id="waiting">Waiting</Tab>
      <Tab id="decided">Decided</Tab>
    </TabList>
  </Tabs>
);

// Each case is a keyboard path to one interactive primitive's focusable part.
const cases: [string, ReactElement, string, string][] = [
  ["a Button", <Button key="b">Approve</Button>, "{Tab}", "button"],
  [
    "a Link",
    <Link key="l" href="/approvals">
      Approvals
    </Link>,
    "{Tab}",
    "link",
  ],
  ["a Select's trigger", select, "{Tab}", "button"],
  ["a Select's option", select, "{Tab}{Enter}{ArrowDown}", "option"],
  ["a Menu's button", menu, "{Tab}", "button"],
  ["a Menu's item", menu, "{Tab}{Enter}", "menuitem"],
  ["a Tab", tabs, "{Tab}", "tab"],
  ["a Table's column header", table, "{Tab}{ArrowRight}{ArrowUp}", "columnheader"],
  [
    "a TextArea",
    <TextArea key="t" label="Note" value="" onChange={() => {}} />,
    "{Tab}",
    "textbox",
  ],
];

describe("the keyboard focus ring", () => {
  it.each(cases)("is in the focus token on %s", async (_, ui, keys, role) => {
    const user = userEvent.setup();
    render(ui);

    await user.keyboard(keys);

    const focused = document.activeElement as HTMLElement;
    expect(focused).toHaveRole(role);
    expect(focused).toHaveAttribute("data-focus-visible", "true");
    expect(focused).toHaveClass("data-focus-visible:ring-focus");
  });

  // A row's ring is an outline, because WebKit paints no box shadow on a table row (AURO-189).
  it("is in the focus token on a Table's row", async () => {
    const user = userEvent.setup();
    render(table);

    await user.keyboard("{Tab}");

    const row = document.activeElement as HTMLElement;
    expect(row).toHaveRole("row");
    expect(row).toHaveAttribute("data-focus-visible", "true");
    expect(row).toHaveClass("data-focus-visible:outline-focus");
  });

  // A focused cell has no ring of its own: its row draws it (AURO-189).
  it("is in the focus token on the row of a Table's focused cell", async () => {
    const user = userEvent.setup();
    render(table);

    await user.keyboard("{Tab}{ArrowRight}");

    const cell = document.activeElement as HTMLElement;
    expect(cell).toHaveRole("rowheader");
    expect(cell.className).not.toContain("ring-");
    const row = cell.closest("tr") as HTMLElement;
    expect(row).toHaveAttribute("data-focus-visible-within", "true");
    expect(row).toHaveClass("data-focus-visible-within:outline-focus");
  });
});
