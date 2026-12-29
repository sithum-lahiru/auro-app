import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Text, type TextTone, type TextVariant } from "./Text";

describe("Text", () => {
  it.each<[TextVariant, string[]]>([
    ["body", ["text-ink"]],
    ["muted", ["text-ink-muted"]],
    ["caption", ["text-sm", "text-ink-muted"]],
    ["mono", ["font-mono"]],
    ["number", ["font-display", "text-2xl", "font-light", "tracking-display", "text-ink"]],
  ])("draws the %s variant", (variant, classes) => {
    render(<Text variant={variant}>30</Text>);

    expect(screen.getByText("30")).toHaveClass(...classes);
  });

  it.each<[TextTone, string]>([
    ["plain", "text-ink"],
    ["danger", "text-danger-text"],
    ["brand", "text-brand-text"],
  ])("colours a number in the %s tone", (tone, colour) => {
    render(
      <Text variant="number" tone={tone}>
        2
      </Text>,
    );

    expect(screen.getByText("2")).toHaveClass(colour);
  });

  it("leaves the tone off every other variant", () => {
    render(
      <Text variant="muted" tone="danger">
        for Megan Carter
      </Text>,
    );

    expect(screen.getByText("for Megan Carter")).not.toHaveClass("text-danger-text");
  });

  it("is a span unless told otherwise", () => {
    render(
      <>
        <Text>Applicant helper</Text>
        <Text as="p" variant="caption">
          Up to 500 characters.
        </Text>
      </>,
    );

    expect(screen.getByText("Applicant helper").tagName).toBe("SPAN");
    expect(screen.getByText("Up to 500 characters.").tagName).toBe("P");
  });

  it("adds a layout className after its own classes", () => {
    render(
      <Text variant="muted" className="ml-auto">
        5 active
      </Text>,
    );

    expect(screen.getByText("5 active")).toHaveClass("text-ink-muted", "ml-auto");
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Text style={{ color: "red" }}>Blocked</Text>);
  });
});
