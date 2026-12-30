import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Time, type TimeVariant } from "./Time";

// Local times, in the suite's own zone (vitest.config.ts), as a viewer sees them.
const local = (y: number, month: number, d: number, h: number, m: number) =>
  new Date(y, month - 1, d, h, m).toISOString();

describe("Time", () => {
  // "a full timestamp".
  it("writes a full timestamp in a time element that holds the timestamp", () => {
    const at = local(2026, 11, 24, 10, 39);
    render(<Time at={at} />);

    const time = screen.getByText("24 Nov, 2026 - 10:39AM");
    expect(time.tagName).toBe("TIME");
    expect(time).toHaveAttribute("datetime", at);
    expect(time).not.toHaveAttribute("title");
  });

  it.each<[TimeVariant, string]>([
    ["mono", "font-mono"],
    ["muted", "text-ink-muted"],
  ])("draws the %s variant", (variant, look) => {
    render(<Time at={local(2026, 11, 24, 10, 39)} variant={variant} />);

    expect(screen.getByText("24 Nov, 2026 - 10:39AM")).toHaveClass(look);
  });

  it("has no class of its own when it's plain", () => {
    render(<Time at={local(2026, 11, 24, 10, 39)} />);

    expect(screen.getByText("24 Nov, 2026 - 10:39AM")).not.toHaveAttribute("class");
  });

  it("adds a layout className after its own classes", () => {
    render(<Time at={local(2026, 11, 24, 10, 39)} variant="mono" className="ml-auto" />);

    expect(screen.getByText("24 Nov, 2026 - 10:39AM")).toHaveClass("font-mono", "ml-auto");
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Time at={local(2026, 11, 24, 10, 39)} style={{ color: "red" }} />);
  });
});
