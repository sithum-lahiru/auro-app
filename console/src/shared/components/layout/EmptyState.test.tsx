import { render, screen } from "@testing-library/react";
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

  it("renders the action only when one is given", () => {
    const { rerender } = render(<EmptyState title="Empty" />);
    expect(screen.queryByRole("button")).not.toBeInTheDocument();

    rerender(<EmptyState title="Empty" action={<button type="button">Refresh</button>} />);
    expect(screen.getByRole("button", { name: "Refresh" })).toBeInTheDocument();
  });
});
