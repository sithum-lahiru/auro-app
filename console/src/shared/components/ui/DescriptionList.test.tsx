import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DescriptionList } from "./DescriptionList";

const items = [
  { label: "Agent", value: "Northwind tenancy assistant" },
  { label: "Decision ID", value: "dec-0042", mono: true },
];

describe("DescriptionList", () => {
  afterEach(() => vi.restoreAllMocks());

  it("pairs each label with its value", () => {
    render(<DescriptionList items={items} />);

    const terms = screen.getAllByRole("term");
    const values = screen.getAllByRole("definition");
    expect(terms.map((term) => term.textContent)).toEqual(["Agent", "Decision ID"]);
    expect(values.map((value) => value.textContent)).toEqual([
      "Northwind tenancy assistant",
      "dec-0042",
    ]);
  });

  it("keys rows that share a label by their id", () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    render(
      <DescriptionList
        items={[
          { id: "a", label: "Reviewer", value: "Housing officer" },
          { id: "b", label: "Reviewer", value: "Compliance lead" },
        ]}
      />,
    );

    const keyWarnings = error.mock.calls.filter((call) => String(call[0]).includes("same key"));
    expect(keyWarnings).toHaveLength(0);
  });

  it("shows a mono value in the fixed-width font", () => {
    render(<DescriptionList items={items} />);

    expect(screen.getByText("dec-0042")).toHaveClass("font-mono");
    expect(screen.getByText("Northwind tenancy assistant")).not.toHaveClass("font-mono");
  });

  it("adds a layout className", () => {
    const { container } = render(<DescriptionList items={items} className="mt-4" />);

    expect(container.querySelector("dl")).toHaveClass("grid", "mt-4");
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<DescriptionList items={items} style={{ color: "red" }} />);
  });
});
