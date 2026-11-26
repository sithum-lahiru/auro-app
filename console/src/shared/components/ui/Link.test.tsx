import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Link } from "./Link";
import { RouterBridge } from "./RouterBridge";

describe("Link", () => {
  it("navigates through the bridge instead of reloading the page", async () => {
    const user = userEvent.setup();
    const navigate = vi.fn();
    render(
      <RouterBridge navigate={navigate}>
        <Link href="/approvals">Approvals</Link>
      </RouterBridge>,
    );

    await user.click(screen.getByRole("link", { name: "Approvals" }));

    expect(navigate).toHaveBeenCalledTimes(1);
    expect(navigate).toHaveBeenCalledWith("/approvals");
  });

  it("renders a plain download anchor for an evidence pack", () => {
    render(
      <Link href="/api/v1/evidence-packs/ep-0042/file" download>
        Download evidence pack
      </Link>,
    );

    const link = screen.getByRole("link", { name: "Download evidence pack" });
    expect(link).toHaveAttribute("download");
    expect(link).toHaveAttribute("href", "/api/v1/evidence-packs/ep-0042/file");
  });

  it("marks the current sidebar link as the current page", () => {
    render(
      <Link href="/decisions" variant="sidebar" isCurrent>
        Decisions
      </Link>,
    );

    expect(screen.getByRole("link", { name: "Decisions" })).toHaveAttribute("aria-current", "page");
  });

  it("renders a disabled link with no href, out of the tab order", () => {
    render(
      <Link variant="sidebar" isDisabled>
        Overview
      </Link>,
    );

    const link = screen.getByRole("link", { name: "Overview" });
    expect(link).toHaveAttribute("aria-disabled", "true");
    expect(link).not.toHaveAttribute("href");
    expect(link).not.toHaveAttribute("tabindex");
    expect(link).toHaveClass("data-disabled:text-ink-muted");
  });

  it("adds a layout className", () => {
    render(
      <Link href="/approvals" className="ml-auto">
        Approvals
      </Link>,
    );

    expect(screen.getByRole("link", { name: "Approvals" })).toHaveClass(
      "text-accent-text",
      "ml-auto",
    );
  });

  it("takes no style prop", () => {
    render(
      // @ts-expect-error style is banned (ADR-016)
      <Link href="/approvals" style={{ color: "red" }}>
        Approvals
      </Link>,
    );
  });
});
