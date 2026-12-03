import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Select } from "./Select";

const results = [
  { id: "all", label: "All results" },
  { id: "allow", label: "Allowed" },
  { id: "deny", label: "Blocked" },
];

describe("Select", () => {
  it("chooses a filter with the keyboard, and shows it only when value changes", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const { rerender } = render(
      <Select label="Result" options={results} value="all" onChange={onChange} />,
    );

    await user.tab();
    await user.keyboard("{Enter}");
    await user.keyboard("{ArrowDown}{ArrowDown}{Enter}");

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith("deny");
    const trigger = screen.getByRole("button", { name: /Result/ });
    expect(trigger).toHaveTextContent("All results");

    rerender(<Select label="Result" options={results} value="deny" onChange={onChange} />);
    expect(trigger).toHaveTextContent("Blocked");
  });

  it("borders its trigger in the control line, at 3:1", () => {
    render(<Select label="Result" options={results} value="all" onChange={() => {}} />);

    expect(screen.getByRole("button", { name: /Result/ })).toHaveClass("border-control-line");
  });

  // "an enabled control".
  it("shows a pointer on its trigger and its options", async () => {
    const user = userEvent.setup();
    render(<Select label="Result" options={results} value="all" onChange={() => {}} />);

    const trigger = screen.getByRole("button", { name: /Result/ });
    expect(trigger).toHaveClass("cursor-pointer");
    await user.click(trigger);
    for (const option of screen.getAllByRole("option"))
      expect(option).toHaveClass("cursor-pointer");
  });

  // "a disabled select".
  it("neither opens nor reports a choice when disabled, and looks disabled", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Select label="Result" options={results} value="all" onChange={onChange} isDisabled />);

    const trigger = screen.getByRole("button", { name: /Result/ });
    expect(trigger).toBeDisabled();
    expect(trigger).toHaveAttribute("data-disabled");
    expect(trigger).toHaveClass("data-disabled:cursor-not-allowed", "data-disabled:opacity-50");
    await user.tab();
    expect(trigger).not.toHaveFocus();
    await user.click(trigger);
    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
    expect(onChange).not.toHaveBeenCalled();
  });

  it("rings the keyboard-focused option and checks the current one", async () => {
    const user = userEvent.setup();
    render(<Select label="Result" options={results} value="all" onChange={() => {}} />);

    await user.tab();
    await user.keyboard("{Enter}{ArrowDown}");

    const focused = document.activeElement as HTMLElement;
    expect(focused).toHaveTextContent("Allowed");
    expect(focused).toHaveAttribute("data-focus-visible", "true");
    expect(focused).toHaveClass("data-focus-visible:ring-2", "data-focus-visible:ring-focus");
    expect(focused).toHaveClass("data-focused:bg-row-hover");
    expect(screen.getByRole("option", { name: "All results" })).toHaveTextContent("✓");
    expect(focused).not.toHaveTextContent("✓");
  });

  it("adds a layout className", () => {
    render(
      <Select label="Result" options={results} value="all" onChange={() => {}} className="w-48" />,
    );

    expect(screen.getByText("Result").parentElement).toHaveClass("flex", "w-48");
  });

  it("takes no style prop", () => {
    render(
      <Select
        label="Result"
        options={results}
        value="all"
        onChange={() => {}}
        // @ts-expect-error style is banned (ADR-016)
        style={{ color: "red" }}
      />,
    );
  });
});
