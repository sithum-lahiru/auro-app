import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { SegmentedControl } from "./SegmentedControl";

const ranges = [
  { id: "1h", label: "1 h" },
  { id: "24h", label: "24 h" },
  { id: "7d", label: "7 d" },
  { id: "30d", label: "30 d" },
];

function checked() {
  return screen
    .getAllByRole("radio")
    .filter((radio) => (radio as HTMLInputElement).checked)
    .map((radio) => (radio as HTMLInputElement).value);
}

describe("SegmentedControl", () => {
  it("names the group by its label, and checks only the value's option", () => {
    render(
      <SegmentedControl label="Time range" options={ranges} value="24h" onChange={() => {}} />,
    );

    expect(screen.getByRole("radiogroup", { name: "Time range" })).toBeInTheDocument();
    expect(screen.getAllByRole("radio")).toHaveLength(4);
    expect(checked()).toEqual(["24h"]);
  });

  it("reports a choice by keyboard, and shows it only when value changes", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const { rerender } = render(
      <SegmentedControl label="Time range" options={ranges} value="24h" onChange={onChange} />,
    );

    await user.tab();
    await user.keyboard("{ArrowRight}");

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith("7d");
    expect(checked()).toEqual(["24h"]);

    rerender(
      <SegmentedControl label="Time range" options={ranges} value="7d" onChange={onChange} />,
    );
    expect(checked()).toEqual(["7d"]);
  });

  it("marks the chosen option in more than colour, and rings the focused one", async () => {
    const user = userEvent.setup();
    render(
      <SegmentedControl label="Time range" options={ranges} value="24h" onChange={() => {}} />,
    );

    await user.tab();

    const chosen = screen.getByText("24 h");
    expect(chosen).toHaveAttribute("data-selected", "true");
    expect(chosen).toHaveClass("data-selected:font-semibold", "data-selected:border-line");
    expect(chosen).toHaveAttribute("data-focus-visible", "true");
    expect(chosen).toHaveClass("data-focus-visible:ring-focus");
    expect(screen.getByText("1 h")).not.toHaveAttribute("data-selected");
  });

  // "an enabled control".
  it("shows a pointer on each option", () => {
    render(
      <SegmentedControl label="Time range" options={ranges} value="24h" onChange={() => {}} />,
    );

    for (const range of ranges) expect(screen.getByText(range.label)).toHaveClass("cursor-pointer");
  });

  it("adds a layout className", () => {
    render(
      <SegmentedControl
        label="Time range"
        options={ranges}
        value="24h"
        onChange={() => {}}
        className="self-end"
      />,
    );

    expect(screen.getByRole("radiogroup")).toHaveClass("inline-flex", "self-end");
  });
});
