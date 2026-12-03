import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Card } from "./Card";

describe("Card", () => {
  it("names its region after the title", () => {
    render(<Card title="Recent decisions">Northwind Housing Agency</Card>);

    expect(screen.getByRole("region", { name: "Recent decisions" })).toHaveTextContent(
      "Northwind Housing Agency",
    );
  });

  // "a titled card".
  it("is a section when it has a title", () => {
    render(<Card title="Recent decisions">Northwind Housing Agency</Card>);

    expect(screen.getByRole("region", { name: "Recent decisions" }).tagName).toBe("SECTION");
  });

  // "an untitled card".
  it("is a plain box, not a section or a region, without a title", () => {
    const { container } = render(<Card>Northwind Housing Agency</Card>);

    expect(container.querySelector("section")).toBeNull();
    expect(screen.queryByRole("region")).not.toBeInTheDocument();
    expect(container.firstElementChild?.tagName).toBe("DIV");
    expect(container.firstElementChild).toHaveClass("rounded-panel");
  });

  it("renders no heading without a title", () => {
    render(<Card>Northwind Housing Agency</Card>);

    expect(screen.queryByRole("heading")).not.toBeInTheDocument();
  });

  it("puts the aside beside the title, inside the region", () => {
    render(
      <Card title="Active policies" aside="5 active">
        Northwind Housing Agency
      </Card>,
    );

    expect(screen.getByRole("region", { name: "Active policies" })).toHaveTextContent("5 active");
  });

  it("drops the aside without a title", () => {
    render(<Card aside="5 active">Northwind Housing Agency</Card>);

    expect(screen.queryByText("5 active")).not.toBeInTheDocument();
  });

  it("drops the padding around its content with padding none", () => {
    render(<Card padding="none">Northwind Housing Agency</Card>);

    expect(screen.getByText("Northwind Housing Agency")).not.toHaveClass("px-4.5");
  });

  it("takes the review tint with tone review", () => {
    render(
      <Card title="Waiting for a decision" tone="review">
        Northwind Housing Agency
      </Card>,
    );

    const region = screen.getByRole("region", { name: "Waiting for a decision" });
    expect(region).toHaveClass("bg-brand-soft");
    expect(region).not.toHaveClass("bg-surface");
  });

  it("adds a layout className", () => {
    render(
      <Card title="Recent decisions" className="col-span-2">
        Northwind Housing Agency
      </Card>,
    );

    expect(screen.getByRole("region", { name: "Recent decisions" })).toHaveClass(
      "bg-surface",
      "rounded-panel",
      "col-span-2",
    );
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Card style={{ color: "red" }}>Northwind Housing Agency</Card>);
  });
});
