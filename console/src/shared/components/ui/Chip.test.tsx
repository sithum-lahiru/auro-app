import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Chip, type ChipTone } from "./Chip";

describe("Chip", () => {
  it("shows a blocked result as visible text", () => {
    render(<Chip tone="danger">Blocked</Chip>);

    expect(screen.getByText("Blocked")).toBeVisible();
  });

  it.each<ChipTone>(["neutral", "success", "warning", "danger"])(
    "shows its text in the %s tone",
    (tone) => {
      render(<Chip tone={tone}>Allowed</Chip>);

      expect(screen.getByText("Allowed")).toBeVisible();
    },
  );

  it("adds a layout className after the tone's classes", () => {
    render(
      <Chip tone="success" className="ml-2">
        Allowed
      </Chip>,
    );

    expect(screen.getByText("Allowed")).toHaveClass("bg-success", "ml-2");
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Chip style={{ color: "red" }}>Blocked</Chip>);
  });
});
