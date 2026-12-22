import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { people } from "../../services/access/demo-data";
import { PersonPicture } from "./PersonPicture";

describe("PersonPicture", () => {
  it.each([...people, "Rose Lindley"])("shows %s's picture, named for screen readers", (name) => {
    const { container } = render(<PersonPicture name={name} />);
    expect(screen.getByRole("img", { name })).toBeInTheDocument();
    expect(container.querySelector("img")).toHaveAttribute("src");
  });

  it("shows the name on hover", async () => {
    render(<PersonPicture name="Megan Carter" label="You" />);
    await userEvent.hover(screen.getByRole("img", { name: "You" }));
    expect(await screen.findByText("You")).toBeInTheDocument();
  });

  it("marks someone who has left, and says so on hover", async () => {
    const text = "Rose Lindley. Has left. Needs a new owner";
    const { container } = render(
      <PersonPicture name="Rose Lindley" warning="Has left. Needs a new owner" />,
    );
    expect(container.querySelector("svg")).toBeInTheDocument();
    await userEvent.hover(screen.getByRole("img", { name: text }));
    expect(await screen.findByText(text)).toBeInTheDocument();
  });

  it("shows a company's name as words", () => {
    const { container } = render(<PersonPicture name="Microsoft" />);
    expect(container).toHaveTextContent("Microsoft");
    expect(container.querySelector("img")).toBeNull();
  });
});
