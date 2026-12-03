import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRef } from "react";
import { describe, expect, it, vi } from "vitest";
import { Button } from "./Button";

describe("Button", () => {
  it("calls onPress when pressed", async () => {
    const user = userEvent.setup();
    const onPress = vi.fn();
    render(<Button onPress={onPress}>Approve</Button>);

    await user.click(screen.getByRole("button", { name: "Approve" }));

    expect(onPress).toHaveBeenCalledTimes(1);
  });

  it("does nothing while disabled", async () => {
    const user = userEvent.setup();
    const onPress = vi.fn();
    render(
      <Button isDisabled onPress={onPress}>
        Approve
      </Button>,
    );
    const button = screen.getByRole("button", { name: "Approve" });

    expect(button).toBeDisabled();
    await user.click(button);
    expect(onPress).not.toHaveBeenCalled();
  });

  // "an enabled control" and "a disabled button". Tailwind writes the disabled
  // rule later in the stylesheet, so it wins while the button is disabled.
  it("shows a pointer, and keeps not-allowed for when it's disabled", () => {
    render(
      <>
        <Button>Approve</Button>
        <Button isDisabled>Export to SIEM</Button>
      </>,
    );

    expect(screen.getByRole("button", { name: "Approve" })).toHaveClass("cursor-pointer");
    expect(screen.getByRole("button", { name: "Export to SIEM" })).toHaveClass(
      "cursor-pointer",
      "data-disabled:cursor-not-allowed",
    );
  });

  it("takes its classes from the variant", () => {
    render(<Button variant="danger">Deny</Button>);

    expect(screen.getByRole("button", { name: "Deny" })).toHaveClass("bg-danger");
  });

  it("adds a layout className after the variant's classes", () => {
    render(
      <Button variant="danger" className="w-full">
        Deny
      </Button>,
    );

    expect(screen.getByRole("button", { name: "Deny" })).toHaveClass("bg-danger", "w-full");
  });

  it("passes its ref to the button, so a Section can focus it", () => {
    const ref = createRef<HTMLButtonElement>();
    render(<Button ref={ref}>Review</Button>);

    ref.current?.focus();
    expect(screen.getByRole("button", { name: "Review" })).toHaveFocus();
  });

  it("takes no style prop", () => {
    // @ts-expect-error style is banned (ADR-016)
    render(<Button style={{ color: "red" }}>Deny</Button>);
  });

  // "a pending button"
  it("shows a spinner after its label while pending, at full opacity", () => {
    render(<Button isPending>Approve</Button>);
    const button = screen.getByRole("button", { name: "Approve" });

    expect(button).toHaveAttribute("data-pending");
    expect(button).toHaveAttribute("aria-disabled", "true");
    expect(button).not.toHaveAttribute("data-disabled");
    expect(button).toHaveClass("data-pending:cursor-wait");
    const progress = within(button).getByRole("progressbar");
    expect(button.lastElementChild).toBe(progress);
    expect(button.textContent).toMatch(/^Approve/);
  });

  // "a pending press"
  it("keeps focus and ignores presses while pending", async () => {
    const user = userEvent.setup();
    const onPress = vi.fn();
    const { rerender } = render(<Button onPress={onPress}>Approve</Button>);
    const button = screen.getByRole("button", { name: "Approve" });
    button.focus();

    rerender(
      <Button isPending onPress={onPress}>
        Approve
      </Button>,
    );
    await user.click(button);
    await user.keyboard("{Enter}");

    expect(onPress).not.toHaveBeenCalled();
    expect(button).toHaveFocus();
  });

  it("shows no spinner when it isn't pending", () => {
    render(<Button>Approve</Button>);

    expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
  });
});
