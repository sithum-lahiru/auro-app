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

  it.each<[ChipTone, string, string, string]>([
    ["success", "Allowed", "bg-positive-soft", "text-positive-text"],
    ["warning", "Pending", "bg-warn-soft", "text-warn-text"],
    ["danger", "Blocked", "bg-danger-soft", "text-danger-text"],
    ["neutral", "Logged", "bg-surface-2", "text-ink-muted"],
  ])("maps the %s tone onto Auro's roles", (tone, text, fill, ink) => {
    render(<Chip tone={tone}>{text}</Chip>);

    const chip = screen.getByText(text);
    expect(chip).toBeVisible();
    expect(chip).toHaveClass(fill, ink);
  });

  // "a long result".
  it("keeps a long result on one line", () => {
    render(<Chip tone="warning">Sent for approval</Chip>);

    expect(screen.getByText("Sent for approval")).toHaveClass("whitespace-nowrap");
  });

  it("adds a layout className after the tone's classes", () => {
    render(
      <Chip tone="success" className="ml-2">
        Allowed
      </Chip>,
    );

    expect(screen.getByText("Allowed")).toHaveClass("bg-positive-soft", "ml-2");
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Chip style={{ color: "red" }}>Blocked</Chip>);
  });
});
