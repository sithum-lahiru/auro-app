import { act, render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { recordRequests } from "../utils/record-requests";
import { MicrosoftScreen } from "./MicrosoftScreen";

const requested = recordRequests();

const results = (table: HTMLElement) =>
  within(table)
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getAllByRole("gridcell")[0]?.textContent);

describe("MicrosoftScreen", () => {
  // "the Microsoft page".
  it("shows the live decisions, one Blocked and one Allowed, and one Flagged interaction", () => {
    render(<MicrosoftScreen />);

    expect(screen.getByRole("heading", { name: "Microsoft", level: 1 })).toBeInTheDocument();
    expect(results(screen.getByRole("grid", { name: "Copilot Studio · live decisions" }))).toEqual([
      "Blocked",
      "Allowed",
    ]);
    expect(
      results(screen.getByRole("grid", { name: "Microsoft 365 Copilot · flagged after the fact" })),
    ).toEqual(["Flagged"]);
  });

  // "no request".
  it("makes no request, and disables every button", async () => {
    render(<MicrosoftScreen />);
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(requested).toEqual([]);

    const buttons = screen.getAllByRole("button");
    expect(buttons.map((button) => button.textContent)).toEqual(["Add to review"]);
    for (const button of buttons) expect(button).toBeDisabled();
  });
});
