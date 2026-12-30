import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Heading, type HeadingSize } from "./Heading";

describe("Heading", () => {
  // "a small second-level heading".
  it("sets the element from level and the size from size, apart", () => {
    render(
      <>
        <Heading level={2} size="base">
          No pending approvals
        </Heading>
        <Heading level={3} size="base">
          Rules
        </Heading>
      </>,
    );

    const second = screen.getByRole("heading", { level: 2, name: "No pending approvals" });
    const third = screen.getByRole("heading", { level: 3, name: "Rules" });
    expect(second.tagName).toBe("H2");
    expect(third.tagName).toBe("H3");
    expect(second).toHaveClass("text-base");
    expect(third).toHaveClass("text-base");
  });

  it.each<[HeadingSize, string, string]>([
    ["page", "text-2xl", "font-normal"],
    ["xl", "text-xl", "font-normal"],
    ["lg", "text-lg", "font-medium"],
    ["base", "text-base", "font-medium"],
    ["sm", "text-sm", "font-medium"],
  ])("draws the %s size", (size, text, weight) => {
    render(
      <Heading level={2} size={size}>
        Approvals
      </Heading>,
    );

    expect(screen.getByRole("heading", { name: "Approvals" })).toHaveClass(
      text,
      weight,
      "text-ink",
    );
  });

  it("drops its outline only when it can take focus from code", () => {
    render(
      <>
        <Heading level={2} size="lg" tabIndex={-1}>
          Decision
        </Heading>
        <Heading level={2} size="lg">
          Recent decisions
        </Heading>
      </>,
    );

    const focusable = screen.getByRole("heading", { name: "Decision" });
    expect(focusable).toHaveAttribute("tabindex", "-1");
    expect(focusable).toHaveClass("outline-none");
    expect(screen.getByRole("heading", { name: "Recent decisions" })).not.toHaveClass(
      "outline-none",
    );
  });

  it("passes its id and ref to the element", () => {
    let node: HTMLHeadingElement | null = null;
    render(
      <Heading
        level={1}
        size="page"
        id="title"
        ref={(element) => {
          node = element;
        }}
      >
        Overview
      </Heading>,
    );

    expect(screen.getByRole("heading", { level: 1 })).toHaveAttribute("id", "title");
    expect(node).toBe(screen.getByRole("heading", { level: 1 }));
  });

  it("adds a layout className after its own classes", () => {
    render(
      <Heading level={2} size="lg" className="mb-2">
        Evidence
      </Heading>,
    );

    expect(screen.getByRole("heading", { name: "Evidence" })).toHaveClass("text-lg", "mb-2");
  });

  it("takes no style prop", () => {
    render(
      // @ts-expect-error style is banned (ADR-016)
      <Heading level={2} size="lg" style={{ color: "red" }}>
        Evidence
      </Heading>,
    );
  });
});
