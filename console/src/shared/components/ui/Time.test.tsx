import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Time, type TimeVariant } from "./Time";

// Local times, in the suite's own zone (vitest.config.ts), as a viewer sees them.
const local = (y: number, month: number, d: number, h: number, m: number) =>
  new Date(y, month - 1, d, h, m).toISOString();

/** Only the clock is fake, so "today" is a day the test picks. */
function setToday(y: number, month: number, d: number) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(y, month - 1, d, 12, 0));
}

describe("Time", () => {
  afterEach(() => vi.useRealTimers());

  // "a full timestamp".
  it("writes a full timestamp in a time element that holds the timestamp", () => {
    setToday(2026, 11, 30);
    const at = local(2026, 11, 24, 10, 39);
    render(<Time at={at} />);

    const time = screen.getByText("24 Nov, 10:39");
    expect(time.tagName).toBe("TIME");
    expect(time).toHaveAttribute("datetime", at);
    expect(time).not.toHaveAttribute("title");
  });

  // "a recent timestamp".
  it("writes a recent timestamp from today as the time alone, with the full one as its title", () => {
    setToday(2026, 11, 30);
    const at = local(2026, 11, 30, 9, 26);
    render(<Time at={at} format="recent" />);

    const time = screen.getByText("09:26");
    expect(time).toHaveAttribute("datetime", at);
    expect(time).toHaveAttribute("title", "30 Nov, 09:26");
  });

  it("writes a recent timestamp from another day in full", () => {
    setToday(2026, 11, 30);
    render(<Time at={local(2026, 11, 28, 9, 26)} format="recent" />);

    expect(screen.getByText("28 Nov, 09:26")).toHaveAttribute("title", "28 Nov, 09:26");
  });

  it.each<[TimeVariant, string]>([
    ["mono", "font-mono"],
    ["muted", "text-ink-muted"],
  ])("draws the %s variant", (variant, look) => {
    setToday(2026, 11, 30);
    render(<Time at={local(2026, 11, 24, 10, 39)} variant={variant} />);

    expect(screen.getByText("24 Nov, 10:39")).toHaveClass(look);
  });

  it("has no class of its own when it's plain", () => {
    setToday(2026, 11, 30);
    render(<Time at={local(2026, 11, 24, 10, 39)} />);

    expect(screen.getByText("24 Nov, 10:39")).not.toHaveAttribute("class");
  });

  it("adds a layout className after its own classes", () => {
    setToday(2026, 11, 30);
    render(<Time at={local(2026, 11, 24, 10, 39)} variant="mono" className="ml-auto" />);

    expect(screen.getByText("24 Nov, 10:39")).toHaveClass("font-mono", "ml-auto");
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Time at={local(2026, 11, 24, 10, 39)} style={{ color: "red" }} />);
  });
});
