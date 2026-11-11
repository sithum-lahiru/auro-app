import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Spinner } from "./Spinner";

describe("Spinner", () => {
  it("is an indeterminate progress bar named by its label", () => {
    render(<Spinner label="Loading decisions" />);

    const progress = screen.getByRole("progressbar", { name: "Loading decisions" });
    expect(progress).not.toHaveAttribute("aria-valuenow");
  });

  it("adds a layout className", () => {
    render(<Spinner label="Loading decisions" className="mx-auto" />);

    expect(screen.getByRole("progressbar", { name: "Loading decisions" })).toHaveClass("mx-auto");
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Spinner label="Loading decisions" style={{ color: "red" }} />);
  });
});
