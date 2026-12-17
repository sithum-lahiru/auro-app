import { render, screen } from "@testing-library/react";
import { createRef } from "react";
import { describe, expect, it } from "vitest";
import { EmptyState } from "./EmptyState";

describe("EmptyState", () => {
  it("shows the title and the description", () => {
    render(
      <EmptyState title="Nothing to show yet" description="Screens land with their tickets." />,
    );

    expect(screen.getByRole("heading", { name: "Nothing to show yet" })).toBeInTheDocument();
    expect(screen.getByText("Screens land with their tickets.")).toBeInTheDocument();
  });

  // A section with no name tells a screen reader nothing (AURO-191).
  it("is a plain box, not a section or a region", () => {
    const { container } = render(<EmptyState title="Nothing to show yet" />);

    expect(container.querySelector("section")).toBeNull();
    expect(screen.queryByRole("region")).not.toBeInTheDocument();
    expect(container.firstElementChild?.tagName).toBe("DIV");
  });

  it("renders the action only when one is given", () => {
    const { rerender } = render(<EmptyState title="Empty" />);
    expect(screen.queryByRole("button")).not.toBeInTheDocument();

    rerender(<EmptyState title="Empty" action={<button type="button">Refresh</button>} />);
    expect(screen.getByRole("button", { name: "Refresh" })).toBeInTheDocument();
  });

  it("lets a Section focus the title only when it passes a ref", () => {
    const { rerender } = render(<EmptyState title="No pending approvals" />);
    expect(screen.getByRole("heading")).not.toHaveAttribute("tabindex");

    const titleRef = createRef<HTMLHeadingElement>();
    rerender(<EmptyState title="No pending approvals" titleRef={titleRef} />);
    titleRef.current?.focus();

    const heading = screen.getByRole("heading", { name: "No pending approvals" });
    expect(heading).toHaveAttribute("tabindex", "-1");
    expect(heading).toHaveFocus();
  });

  // Inside a table row or a card, which already draw a panel (AURO-209).
  it("draws its own panel only when boxed, the default", () => {
    const { container, rerender } = render(<EmptyState title="Empty" />);
    expect(container.firstElementChild).toHaveClass("border", "bg-surface");

    rerender(<EmptyState title="Empty" variant="bare" />);
    expect(container.firstElementChild).not.toHaveClass("border");
    expect(container.firstElementChild).not.toHaveClass("bg-surface");
  });
});
