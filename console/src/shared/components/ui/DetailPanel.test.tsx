import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { DetailPanel } from "./DetailPanel";
import { Select } from "./Select";
import { Table } from "./Table";

type Decision = { id: string; agent: string };
const decisions: Decision[] = [
  { id: "dec-0041", agent: "Tenancy assistant" },
  { id: "dec-0042", agent: "Repairs triage" },
];

// Stands in for a Page: the selected key is what the URL would hold. `go` changes
// it from outside the table, as the browser's Back button would.
let go: (key: string | null) => void = () => {};
function TableWithPanel() {
  const [selected, setSelected] = useState<string | null>(null);
  go = setSelected;
  return (
    <>
      <Table<Decision>
        aria-label="Decisions"
        columns={[{ id: "agent", name: "Agent", isRowHeader: true }]}
        rows={decisions}
        rowKey={(row) => row.id}
        renderCell={(row) => row.agent}
        selectedKey={selected}
        onRowAction={setSelected}
      />
      {selected ? (
        <DetailPanel
          title={`Decision ${selected}`}
          itemKey={selected}
          onClose={() => setSelected(null)}
        >
          Details
        </DetailPanel>
      ) : null}
    </>
  );
}

describe("DetailPanel", () => {
  it("moves focus to its heading on open, and again when the decision changes", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={() => {}}>
        Tenancy assistant
      </DetailPanel>,
    );

    expect(screen.getByRole("heading", { name: "Decision dec-0041" })).toHaveFocus();

    await user.tab();
    expect(screen.getByRole("button", { name: "Close" })).toHaveFocus();

    rerender(
      <DetailPanel title="Decision dec-0042" itemKey="dec-0042" onClose={() => {}}>
        Repairs triage
      </DetailPanel>,
    );

    expect(screen.getByRole("heading", { name: "Decision dec-0042" })).toHaveFocus();
  });

  it("keeps focus where it is when it rerenders for the same decision", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={() => {}}>
        Tenancy assistant
      </DetailPanel>,
    );

    await user.tab();
    rerender(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={() => {}}>
        Tenancy assistant, updated
      </DetailPanel>,
    );

    expect(screen.getByRole("button", { name: "Close" })).toHaveFocus();
  });

  it("closes with Escape", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={onClose}>
        Tenancy assistant
      </DetailPanel>,
    );

    await user.keyboard("{Escape}");

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("lets Escape close a select's list inside it without closing the panel", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={onClose}>
        <Select
          label="Result"
          options={[
            { id: "allow", label: "Allowed" },
            { id: "deny", label: "Blocked" },
          ]}
          value="allow"
          onChange={() => {}}
        />
      </DetailPanel>,
    );

    await user.click(screen.getByRole("button", { name: /Result/ }));
    expect(screen.getByRole("listbox")).toBeInTheDocument();
    await user.keyboard("{Escape}");

    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("closes with its close button", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={onClose}>
        Tenancy assistant
      </DetailPanel>,
    );

    await user.click(screen.getByRole("button", { name: "Close" }));

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("returns focus to the row that opened it when it closes", async () => {
    const user = userEvent.setup();
    render(<TableWithPanel />);

    await user.tab();
    await user.keyboard("{ArrowDown}{Enter}");
    expect(screen.getByRole("heading", { name: "Decision dec-0042" })).toHaveFocus();

    await user.keyboard("{Escape}");

    expect(screen.queryByRole("region")).not.toBeInTheDocument();
    expect(document.activeElement).toHaveTextContent("Repairs triage");
    expect(document.activeElement).toHaveAttribute("role", "row");
  });

  it("returns focus to the last row that opened it", async () => {
    const user = userEvent.setup();
    render(<TableWithPanel />);

    await user.tab();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("heading", { name: "Decision dec-0041" })).toHaveFocus();
    await user.tab({ shift: true });
    await user.keyboard("{ArrowDown}{Enter}");
    expect(screen.getByRole("heading", { name: "Decision dec-0042" })).toHaveFocus();

    await user.keyboard("{Escape}");

    expect(document.activeElement).toHaveTextContent("Repairs triage");
    expect(document.activeElement).toHaveAttribute("role", "row");
  });

  it("returns focus to the row, not the body, after Back to another record", async () => {
    const user = userEvent.setup();
    render(<TableWithPanel />);

    await user.tab();
    await user.keyboard("{ArrowDown}{Enter}");
    act(() => go("dec-0041"));
    expect(screen.getByRole("heading", { name: "Decision dec-0041" })).toHaveFocus();

    await user.keyboard("{Escape}");

    expect(screen.queryByRole("region")).not.toBeInTheDocument();
    expect(document.activeElement).toHaveTextContent("Repairs triage");
    expect(document.activeElement).toHaveAttribute("role", "row");
  });

  it("adds a layout className", () => {
    render(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={() => {}} className="w-96">
        Tenancy assistant
      </DetailPanel>,
    );

    expect(screen.getByRole("region", { name: "Decision dec-0041" })).toHaveClass(
      "bg-surface",
      "rounded-panel",
      "w-96",
    );
  });

  it("takes no style prop", () => {
    render(
      <DetailPanel
        title="Decision dec-0041"
        itemKey="dec-0041"
        onClose={() => {}}
        // @ts-expect-error style is banned (ADR-016)
        style={{ color: "red" }}
      >
        Tenancy assistant
      </DetailPanel>,
    );
  });
});
