import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ListWithPanel } from "./ListWithPanel";

describe("ListWithPanel", () => {
  it("puts the panel after the list, in a box that stays in view", () => {
    render(
      <ListWithPanel panel={<p>Decision d4e5·f607</p>}>
        <p>Decisions</p>
      </ListWithPanel>,
    );

    const list = screen.getByText("Decisions").parentElement as HTMLElement;
    const box = screen.getByText("Decision d4e5·f607").parentElement as HTMLElement;
    expect(list).toHaveClass("min-w-0", "flex-1");
    expect(box).toHaveClass("sticky", "top-8", "w-96", "shrink-0");
    expect(list.nextElementSibling).toBe(box);
  });

  it("renders no box for the panel when there's none", () => {
    render(
      <ListWithPanel>
        <p>Decisions</p>
      </ListWithPanel>,
    );

    const list = screen.getByText("Decisions").parentElement as HTMLElement;
    expect(list.nextElementSibling).toBeNull();
  });

  it("always renders the box for a portal, hidden while it's empty", () => {
    let slot: HTMLDivElement | null = null;
    render(
      <ListWithPanel
        panelRef={(element) => {
          slot = element;
        }}
      >
        <p>Overview</p>
      </ListWithPanel>,
    );

    const list = screen.getByText("Overview").parentElement as HTMLElement;
    expect(slot).toBe(list.nextElementSibling);
    expect(slot).toHaveClass("sticky", "top-8", "w-96", "shrink-0", "empty:hidden");
  });

  it("adds layout classes to the list's column", () => {
    render(
      <ListWithPanel className="gap-6">
        <p>Overview</p>
      </ListWithPanel>,
    );

    expect(screen.getByText("Overview").parentElement).toHaveClass("flex-col", "gap-6");
  });
});
