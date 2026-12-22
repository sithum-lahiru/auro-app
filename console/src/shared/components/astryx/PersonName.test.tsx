import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { people } from "../../services/access/demo-data";
import { PersonName } from "./PersonName";

describe("PersonName", () => {
  it.each([...people, "Rose Lindley"])("shows %s's picture beside the name", (name) => {
    const { container } = render(<PersonName name={name} />);
    expect(screen.getByText(name)).toBeInTheDocument();
    expect(container.querySelector("img")).toHaveAttribute("src");
  });

  it("shows a company's name alone", () => {
    const { container } = render(<PersonName name="Microsoft" />);
    expect(container).toHaveTextContent("Microsoft");
    expect(container.querySelector("img")).toBeNull();
  });
});
