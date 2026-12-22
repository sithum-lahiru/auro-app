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

  it("draws the sidebar's clock and the panel's from one drawing", () => {
    const sidebar = render(<Icon name="audit-trail" />);
    const panel = render(<Icon name="clock" />);

    expect(icon(panel.container).innerHTML).toBe(icon(sidebar.container).innerHTML);
  });

  it("takes the text's colour unless it's muted", () => {
    const current = render(<Icon name="check" />);
    const muted = render(<Icon name="agents" tone="muted" />);

    expect(icon(current.container).querySelector(".fill-current")).not.toBeNull();
    expect(icon(current.container)).not.toHaveClass("text-ink-muted");
    expect(icon(muted.container)).toHaveClass("text-ink-muted");
  });

  it("draws its second tone in the greyish purple token, or faintly on a fill", () => {
    const { container } = render(<Icon name="policies" />);
    const onFill = render(<Icon name="plus" tone="on-fill" />);

    expect(icon(container).querySelector(".fill-duotone")).not.toBeNull();
    expect(icon(onFill.container).querySelector(".fill-duotone")).toBeNull();
    expect(icon(onFill.container).querySelector(".fill-current.opacity-30")).not.toBeNull();
  });

  it("adds a layout className after its own classes", () => {
    const { container } = render(<Icon name="dot" className="mt-0.5" />);

    expect(icon(container)).toHaveClass("flex-none", "mt-0.5");
  });

  // "no copies": every icon is drawn here. The Brand mark is a logo, not an icon.
  it("is the only place the console draws an svg, apart from the Brand mark", () => {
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
      "/src/features/session/views/Brand.tsx",
      "/src/shared/components/ui/Icon.tsx",
    ]);
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Icon name="dot" style={{ color: "red" }} />);
  });
});
