import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Icon } from "./Icon";

const icon = (container: HTMLElement) => container.querySelector("svg") as SVGSVGElement;

describe("Icon", () => {
  // "an icon by name".
  it("draws an icon by name, hidden from screen readers", () => {
    const { container } = render(<Icon name="agents" />);

    expect(icon(container)).toHaveAttribute("aria-hidden", "true");
    expect(icon(container).querySelector("path")).not.toBeNull();
  });

  it("draws two names from one drawing", () => {
    const allowed = render(<Icon name="allowed" />);
    const check = render(<Icon name="check" />);

    expect(icon(check.container).innerHTML).toBe(icon(allowed.container).innerHTML);
  });

  it("takes the text's colour unless it's muted", () => {
    const current = render(<Icon name="check" />);
    const muted = render(<Icon name="agents" tone="muted" />);

    expect(icon(current.container)).toHaveAttribute("fill", "currentColor");
    expect(icon(current.container)).not.toHaveClass("text-ink-muted");
    expect(icon(muted.container)).toHaveClass("text-ink-muted");
  });

  it("adds a layout className after its own classes", () => {
    const { container } = render(<Icon name="dot" className="mt-0.5" />);

    expect(icon(container)).toHaveClass("flex-none", "mt-0.5");
  });

  // "no copies": every icon is drawn here. The others are pictures, not icons: the
  // Brand mark, the sun on Overview, and in evidence, a chart and a page of the report.
  it("is the only place the console draws an icon", () => {
    const sources = import.meta.glob<string>("/src/**/*.tsx", {
      query: "?raw",
      import: "default",
      eager: true,
    });
    const drawing = Object.entries(sources)
      .filter(([path, source]) => !path.includes(".test.") && source.includes("<svg"))
      .map(([path]) => path)
      .sort();

    expect(drawing).toEqual([
      "/src/features/demo-evidence/views/MonthBars.tsx",
      "/src/features/demo-evidence/views/PageView.tsx",
      "/src/features/demo-overview/views/Sunrise.tsx",
      "/src/features/session/views/Brand.tsx",
      "/src/shared/components/ui/Icon.tsx",
    ]);
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Icon name="dot" style={{ color: "red" }} />);
  });
});
