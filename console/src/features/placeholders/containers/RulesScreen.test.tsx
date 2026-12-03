import { act, render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { recordRequests } from "../utils/record-requests";
import { RulesScreen } from "./RulesScreen";

const requested = recordRequests();

describe("RulesScreen", () => {
  // "the Rules page".
  it("lists rules 2, 14, 15 and 31, with Rule 2 and its three policies beside them", () => {
    render(<RulesScreen />);

    expect(screen.getByRole("heading", { name: "Rules", level: 1 })).toBeInTheDocument();
    const table = screen.getByRole("grid", { name: "Rules" });
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((header) => header.textContent),
    ).toEqual(["Rule", "Source", "Used in"]);
    const numbers = within(table)
      .getAllByRole("rowheader")
      .map((cell) => cell.textContent?.split(" ")[0]);
    expect(numbers).toEqual(["2", "14", "15", "31"]);

    const card = screen.getByRole("region", { name: "Rule 2" });
    expect(
      within(within(card).getByRole("list", { name: "Used in" }))
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual([
      "Privacy Act starterAuro",
      "Approved models baselineAuro",
      "Case decision workflowCustom",
    ]);
  });

  // "no request".
  it("makes no request, and disables every button", async () => {
    render(<RulesScreen />);
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(requested).toEqual([]);

    const buttons = screen.getAllByRole("button");
    expect(buttons.map((button) => button.textContent)).toEqual(
      expect.arrayContaining(["Open in Git"]),
    );
    for (const button of buttons) expect(button).toBeDisabled();
  });
});
