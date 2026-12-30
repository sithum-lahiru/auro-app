import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { PersonAvatar } from "./PersonAvatar";

describe("PersonAvatar", () => {
  it("shows a person's initials, named for screen readers", () => {
    render(<PersonAvatar name="Adam Miller" />);
    expect(screen.getByRole("img", { name: "Adam Miller" })).toHaveTextContent(/^AM$/);
  });

  it("shows the name on hover", async () => {
    render(<PersonAvatar name="Megan Carter" label="You" />);
    await userEvent.hover(screen.getByRole("img", { name: "You" }));
    expect(await screen.findByText("You")).toBeInTheDocument();
  });

  it("shows more about them on hover, under the name in bold", async () => {
    render(<PersonAvatar name="Sam Oakley" detail="using Intake agent" />);
    await userEvent.hover(screen.getByRole("img", { name: "Sam Oakley, using Intake agent" }));
    expect(await screen.findByText("Sam Oakley")).toHaveClass("font-semibold");
    expect(screen.getByText("using Intake agent")).toHaveClass("font-normal");
  });

  it("gives an ID in place of a name a #", () => {
    render(<PersonAvatar name="ID 3f9a71c2" />);
    expect(screen.getByRole("img", { name: "ID 3f9a71c2" })).toHaveTextContent(/^#$/);
  });

  it("gives an agent an icon, and no initials", () => {
    render(<PersonAvatar name="Repairs triage" detail="on its own" isAgent />);
    const avatar = screen.getByRole("img", { name: "Repairs triage, on its own" });
    expect(avatar).toHaveTextContent(/^$/);
    expect(avatar.querySelector("svg")).toBeInTheDocument();
  });

  it("marks someone who has left, and says so on hover", async () => {
    const text = "Rose Lindley. Has left. Needs a new owner";
    const { container } = render(
      <PersonAvatar name="Rose Lindley" warning="Has left. Needs a new owner" />,
    );
    expect(container.querySelector("svg")).toBeInTheDocument();
    await userEvent.hover(screen.getByRole("img", { name: text }));
    expect(await screen.findByText(text)).toBeInTheDocument();
  });
});
