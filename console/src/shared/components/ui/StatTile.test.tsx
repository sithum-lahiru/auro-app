import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StatTile } from "./StatTile";

const tile = (label: string) => screen.getByText(label).closest("p") as HTMLElement;

describe("StatTile", () => {
  it("reads the number and its label as one paragraph", () => {
    render(<StatTile value={30}>AI decisions today</StatTile>);

    expect(tile("AI decisions today")).toHaveTextContent("30AI decisions today");
  });

  it("groups a large number's digits", () => {
    render(<StatTile value={12345}>Rules in use</StatTile>);

    expect(tile("Rules in use")).toHaveTextContent(new Intl.NumberFormat().format(12345));
  });

  it("reads — while it has no value", () => {
    render(<StatTile>Defaults not applied</StatTile>);

    expect(tile("Defaults not applied")).toHaveTextContent("—Defaults not applied");
  });

  it("shows a zero, not —", () => {
    render(<StatTile value={0}>Defaults not applied</StatTile>);

    expect(tile("Defaults not applied")).toHaveTextContent("0Defaults not applied");
  });

  it("colours the number, not the label, in its tone", () => {
    render(
      <StatTile value={2} tone="danger">
        Blocked today, with a reason
      </StatTile>,
    );

    expect(screen.getByText("2")).toHaveClass("text-danger-text");
    expect(screen.getByText("Blocked today, with a reason")).toHaveClass("text-ink-muted");
  });

  it("is no region, since it has no title", () => {
    render(<StatTile value={6}>AI in use</StatTile>);

    expect(screen.queryByRole("region")).not.toBeInTheDocument();
  });

  it("adds a layout className to the card", () => {
    const { container } = render(
      <StatTile value={6} className="col-span-2">
        AI in use
      </StatTile>,
    );

    expect(container.firstElementChild).toHaveClass("rounded-panel", "col-span-2");
  });

  it("takes no style prop", () => {
    render(
      // @ts-expect-error style is banned (ADR-016)
      <StatTile value={6} style={{ color: "red" }}>
        AI in use
      </StatTile>,
    );
  });
});
