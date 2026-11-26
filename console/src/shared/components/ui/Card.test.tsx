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

  it("renders no heading without a title", () => {
    render(<Card>Northwind Housing Agency</Card>);

    expect(screen.queryByRole("heading")).not.toBeInTheDocument();
  });

  it("drops the padding around its content with padding none", () => {
    render(<Card padding="none">Northwind Housing Agency</Card>);

    expect(screen.getByText("Northwind Housing Agency")).not.toHaveClass("px-4.5");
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
