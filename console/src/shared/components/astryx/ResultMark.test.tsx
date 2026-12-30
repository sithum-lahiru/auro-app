import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ResultMark } from "./ResultMark";

const askedAt = "2026-12-30T10:00:00Z";

describe("ResultMark", () => {
  it("shows how a person answered a request", () => {
    render(<ResultMark record={{ result: "pending", approval: { status: "denied", askedAt } }} />);
    expect(screen.getByText("Sent for approval")).toBeInTheDocument();
    expect(screen.getByText("Denied")).toBeInTheDocument();
  });

  it("adds nothing under a request nobody has answered", () => {
    const { container } = render(
      <ResultMark record={{ result: "pending", approval: { status: "waiting", askedAt } }} />,
    );
    expect(container).toHaveTextContent(/^Sent for approval$/);
  });
});
