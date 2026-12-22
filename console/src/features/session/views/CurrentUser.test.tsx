import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { CurrentUser } from "./CurrentUser";

async function openMenu() {
  const user = userEvent.setup();
  const { container } = render(<CurrentUser displayName="Megan Carter" />);
  await user.click(screen.getByRole("button", { name: "Megan Carter" }));
  return { user, form: container.querySelector("form") as HTMLFormElement };
}

describe("CurrentUser", () => {
  it("shows the person's initials and name, with the menu closed", () => {
    render(<CurrentUser displayName="Megan Carter" />);

    expect(screen.getByRole("button", { name: "Megan Carter" })).toHaveTextContent("MC");
    expect(screen.queryByRole("menu")).not.toBeInTheDocument();
  });

  it("keeps the person's name for screen readers when collapsed", () => {
    render(<CurrentUser displayName="Megan Carter" isCollapsed />);

    expect(screen.getByRole("button", { name: "Megan Carter" })).toHaveTextContent("MC");
    expect(screen.getByText("Megan Carter")).toHaveClass("sr-only");
  });

  it("opens Settings and Account, which have no screens yet, and Log out", async () => {
    await openMenu();

    const items = screen.getAllByRole("menuitem");
    expect(items.map((item) => item.textContent)).toEqual(["Settings", "Account", "Log out"]);
    expect(items.map((item) => item.getAttribute("aria-disabled"))).toEqual(["true", "true", null]);
  });

  it("logs out with a form POST to the Go server", async () => {
    const { user, form } = await openMenu();
    expect(form).toHaveAttribute("method", "post");
    expect(form).toHaveAttribute("action", "/auth/logout");
    const onSubmit = vi.fn((event: Event) => event.preventDefault());
    form.addEventListener("submit", onSubmit);

    await user.click(screen.getByRole("menuitem", { name: "Log out" }));

    expect(onSubmit).toHaveBeenCalledTimes(1);
  });

  it("closes on Escape and gives focus back to the button", async () => {
    const { user } = await openMenu();

    await user.keyboard("{Escape}");

    expect(screen.queryByRole("menu")).not.toBeInTheDocument();
    // React Aria gives focus back a frame later.
    await waitFor(() => expect(screen.getByRole("button", { name: "Megan Carter" })).toHaveFocus());
  });
});
