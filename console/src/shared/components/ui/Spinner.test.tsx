import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Spinner } from "./Spinner";

describe("Spinner", () => {
  it("is an indeterminate progress bar named by its label", () => {
    render(<Spinner label="Loading decisions" />);

    const progress = screen.getByRole("progressbar", { name: "Loading decisions" });
    expect(progress).not.toHaveAttribute("aria-valuenow");
  });

  it("stops spinning when the person asks for reduced motion", () => {
    const { container } = render(<Spinner label="Loading decisions" />);

    expect(container.querySelector("[aria-hidden]")).toHaveClass(
      "animate-spin",
      "motion-reduce:animate-none",
    );
  });

  it("adds a layout className", () => {
    render(<Spinner label="Loading decisions" className="mx-auto" />);

    expect(screen.getByRole("progressbar", { name: "Loading decisions" })).toHaveClass("mx-auto");
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Spinner label="Loading decisions" style={{ color: "red" }} />);
  });

  it("sizes to the text and draws in its colour when inline", () => {
    const { container } = render(<Spinner inline label="In progress" />);

    expect(container.querySelector("[aria-hidden]")).toHaveClass("size-4", "border-t-current");
  });

  it("keeps its own size and accent without inline", () => {
    const { container } = render(<Spinner label="Loading decisions" />);

    expect(container.querySelector("[aria-hidden]")).toHaveClass("size-5", "border-t-accent");
  });
});
