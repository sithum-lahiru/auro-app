import { act, render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { recordRequests } from "../utils/record-requests";
import { AgentsScreen } from "./AgentsScreen";

const requested = recordRequests();

describe("AgentsScreen", () => {
  // "the Agents and MCP servers page".
  it("lists five registered entries with their owners, and two found unregistered", () => {
    render(<AgentsScreen />);

    expect(
      screen.getByRole("heading", { name: "Agents and MCP servers", level: 1 }),
    ).toBeInTheDocument();
    const registry = screen.getByRole("grid", { name: "Agents and MCP servers" });
    const rows = within(registry).getAllByRole("row").slice(1);
    expect(rows.map((row) => within(row).getByRole("rowheader").textContent)).toEqual([
      "Intake assistant",
      "Case update assistant",
      "Applicant helper",
      "Case system",
      "HR payroll",
    ]);
    expect(rows.map((row) => within(row).getAllByRole("gridcell")[1]?.textContent)).toEqual([
      "Programs · M. Lopez",
      "Programs · D. Patel",
      "Program ops · K. Wu",
      "Program IT · R. Chen",
      "HR · A. Singh",
    ]);
    const found = screen.getByRole("grid", { name: "Found, not registered" });
    expect(within(found).getAllByRole("row").slice(1)).toHaveLength(2);
  });

  // "no request".
  it("makes no request, and disables every button", async () => {
    render(<AgentsScreen />);
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(requested).toEqual([]);

    const buttons = screen.getAllByRole("button");
    expect(buttons.map((button) => button.textContent)).toEqual([
      "Register",
      "Register",
      "Block",
      "Register",
      "Block",
    ]);
    for (const button of buttons) expect(button).toBeDisabled();
  });
});
