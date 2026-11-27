import { render, screen } from "@testing-library/react";
import { createRef } from "react";
import { describe, expect, it } from "vitest";
import { PageHeader } from "./PageHeader";

describe("PageHeader", () => {
  it("makes the title the screen's one level 1 heading", () => {
    render(<PageHeader title="Evidence" />);

    expect(screen.getByRole("heading", { level: 1, name: "Evidence" })).toBeInTheDocument();
  });

  it("renders the description and the actions only when given", () => {
    const { rerender } = render(<PageHeader title="Evidence" />);
    expect(screen.queryByRole("paragraph")).not.toBeInTheDocument();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();

    rerender(
      <PageHeader
        title="Evidence"
        description="Proof for your auditor."
        actions={<button type="button">Generate pack</button>}
      />,
    );
    expect(screen.getByText("Proof for your auditor.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Generate pack" })).toBeInTheDocument();
  });

  it("lets script focus the title only when given a titleRef", () => {
    const titleRef = createRef<HTMLHeadingElement>();
    const { rerender } = render(<PageHeader title="Overview" />);
    expect(screen.getByRole("heading", { level: 1 })).not.toHaveAttribute("tabindex");

    rerender(<PageHeader title="Overview" titleRef={titleRef} />);
    titleRef.current?.focus();
    expect(screen.getByRole("heading", { level: 1, name: "Overview" })).toHaveFocus();
  });
});
