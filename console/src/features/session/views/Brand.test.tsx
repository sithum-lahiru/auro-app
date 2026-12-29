import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Brand } from "./Brand";

describe("Brand", () => {
  it.each([
    ["open", false, "Collapse side menu"],
    ["collapsed", true, "Expand side menu"],
  ])(
    "names Auro once, with the logo hidden from screen readers, when %s",
    (_, isCollapsed, button) => {
      const { container } = render(<Brand isCollapsed={isCollapsed} onToggle={vi.fn()} />);

      expect(screen.getAllByText("Auro")).toHaveLength(1);
      for (const svg of container.querySelectorAll("svg")) {
        expect(svg).toHaveAttribute("aria-hidden", "true");
      }
      expect(screen.getByRole("button", { name: button })).toBeInTheDocument();
    },
  );

  it("shows the wordmark at 72px wide or more, and the app icon when collapsed", () => {
    const open = render(<Brand isCollapsed={false} onToggle={vi.fn()} />);
    const wordmark = open.container.querySelector('svg[viewBox="0 0 122 32"]');
    expect(Number(wordmark?.getAttribute("width"))).toBeGreaterThanOrEqual(72);

    const collapsed = render(<Brand isCollapsed onToggle={vi.fn()} />);
    expect(collapsed.container.querySelector('svg[viewBox="0 0 100 100"]')).not.toBeNull();
    expect(collapsed.container.querySelector('svg[viewBox="0 0 122 32"]')).toBeNull();
  });
});
