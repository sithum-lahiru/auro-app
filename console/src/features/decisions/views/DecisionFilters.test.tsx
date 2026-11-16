import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { DecisionFilters } from "./DecisionFilters";

async function choose(label: string, option: string) {
  await userEvent.click(screen.getByRole("button", { name: new RegExp(label) }));
  await userEvent.click(await screen.findByRole("option", { name: new RegExp(`^${option}`) }));
}

describe("DecisionFilters", () => {
  it("keeps the Source filter when a Result is chosen", async () => {
    const onChange = vi.fn();
    render(<DecisionFilters filter={{ entryPoint: "hook" }} onChange={onChange} />);

    await choose("Result", "Blocked or flagged");

    expect(onChange).toHaveBeenCalledWith({ entryPoint: "hook", result: "deny" });
  });

  it("clears only the Source filter when All is chosen", async () => {
    const onChange = vi.fn();
    render(<DecisionFilters filter={{ entryPoint: "hook", result: "deny" }} onChange={onChange} />);

    await choose("Source", "All");

    expect(onChange).toHaveBeenCalledWith({ entryPoint: undefined, result: "deny" });
  });
});
