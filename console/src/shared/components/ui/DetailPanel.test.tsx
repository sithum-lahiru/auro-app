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
function TableWithPanel({ keyed = false }: { keyed?: boolean }) {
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
          // Approvals remounts the whole panel for another record. Audit Trail doesn't.
          key={keyed ? selected : undefined}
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

  // "Close held"
  it("shows Close disabled with isCloseDisabled, and still calls onClose on Escape", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={onClose} isCloseDisabled>
        Tenancy assistant
      </DetailPanel>,
    );

    expect(screen.getByRole("button", { name: "Close" })).toBeDisabled();
    await user.keyboard("{Escape}");

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  // "Close by default"
  it("shows Close enabled by default", () => {
    render(
      <DetailPanel title="Decision dec-0041" itemKey="dec-0041" onClose={() => {}}>
        Tenancy assistant
      </DetailPanel>,
    );

    expect(screen.getByRole("button", { name: "Close" })).toBeEnabled();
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

  // React drops a focus event fired while it commits, so the focus waits for it
  // to finish. Otherwise React Aria never learns the row has focus (AURO-189).
  it("rings the row it returns focus to after Escape", async () => {
    const user = userEvent.setup();
    render(<TableWithPanel />);

    await user.tab();
    await user.keyboard("{ArrowDown}{Enter}{Escape}");

    expect(document.activeElement).toHaveAttribute("role", "row");
    expect(document.activeElement).toHaveAttribute("data-focus-visible", "true");
  });

  // Approvals keys its panel by the record, so Back swaps one whole panel for
  // another in one commit. The old panel's focus return mustn't land after the
  // new heading has taken focus.
  it("gives a keyed panel that replaces it the focus, and the row as its opener", async () => {
    const user = userEvent.setup();
    render(<TableWithPanel keyed />);

    await user.tab();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("heading", { name: "Decision dec-0041" })).toHaveFocus();

    await act(async () => go("dec-0042"));
    expect(screen.getByRole("heading", { name: "Decision dec-0042" })).toHaveFocus();

    await user.keyboard("{Escape}");

    expect(screen.queryByRole("region")).not.toBeInTheDocument();
    expect(document.activeElement).toHaveAttribute("role", "row");
    expect(document.activeElement).toHaveTextContent("Tenancy assistant");
  });

  // "open with the mouse", as far as jsdom can show it. Playwright has the rest.
  it("takes focus when a click opens it, and Escape then closes it", async () => {
    const user = userEvent.setup();
    render(<TableWithPanel />);

    await user.click(screen.getByText("Repairs triage"));
    expect(screen.getByRole("heading", { name: "Decision dec-0042" })).toHaveFocus();

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("region")).not.toBeInTheDocument();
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
