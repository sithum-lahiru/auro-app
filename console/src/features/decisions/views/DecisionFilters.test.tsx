import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { DecisionFilters } from "./DecisionFilters";

async function choose(label: string, option: string) {
  await userEvent.click(screen.getByRole("button", { name: new RegExp(label) }));
  await userEvent.click(await screen.findByRole("option", { name: new RegExp(`^${option}`) }));
}

describe("DecisionFilters", () => {
  it("keeps the Entry point filter when a Result is chosen", async () => {
    const onChange = vi.fn();
    render(<DecisionFilters filter={{ entryPoint: "hook" }} onChange={onChange} />);

    await choose("Result", "Blocked or flagged");

    expect(onChange).toHaveBeenCalledWith({ entryPoint: "hook", result: "deny" });
  });

  it("clears only the Entry point filter when All is chosen", async () => {
    const onChange = vi.fn();
    render(<DecisionFilters filter={{ entryPoint: "hook", result: "deny" }} onChange={onChange} />);

    await choose("Entry point", "All");

    expect(onChange).toHaveBeenCalledWith({ entryPoint: undefined, result: "deny" });
  });

  it("shows 30 days as chosen when there's no range", () => {
    render(<DecisionFilters filter={{}} onChange={() => {}} />);

    const group = screen.getByRole("radiogroup", { name: "Time range" });
    expect(group).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "30 d" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "24 h" })).not.toBeChecked();
  });

  it("shows the URL's range as chosen, and keeps the filters when another is picked", async () => {
    const onChange = vi.fn();
    render(<DecisionFilters filter={{ range: "24h", result: "deny" }} onChange={onChange} />);

    expect(screen.getByRole("radio", { name: "24 h" })).toBeChecked();
    await userEvent.click(screen.getByRole("radio", { name: "1 h" }));

    expect(onChange).toHaveBeenCalledWith({ range: "1h", result: "deny" });
  });

  it("clears the range when 30 days is picked, so the default stays out of the URL", async () => {
    const onChange = vi.fn();
    render(<DecisionFilters filter={{ range: "24h" }} onChange={onChange} />);

    await userEvent.click(screen.getByRole("radio", { name: "30 d" }));

    expect(onChange).toHaveBeenCalledWith({ range: undefined });
  });
});
