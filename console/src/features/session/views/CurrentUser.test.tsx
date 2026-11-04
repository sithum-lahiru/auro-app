import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { CurrentUser } from "./CurrentUser";

describe("CurrentUser", () => {
  it("shows the name and the roles as plain text", () => {
    render(<CurrentUser displayName="Maya Chen" roles={["admin"]} />);

    expect(screen.getByText("Maya Chen")).toBeInTheDocument();
    expect(screen.getByText("admin")).toBeInTheDocument();
  });

  it("says when there is no role", () => {
    render(<CurrentUser displayName="Robin Hale" roles={[]} />);

    expect(screen.getByText("No role")).toBeInTheDocument();
  });

  it("signs out with a form POST to the Go server", () => {
    render(<CurrentUser displayName="Maya Chen" roles={["admin"]} />);

    const button = screen.getByRole("button", { name: "Sign out" });
    expect(button).toHaveAttribute("type", "submit");
    const form = button.closest("form");
    expect(form).toHaveAttribute("method", "post");
    expect(form).toHaveAttribute("action", "/auth/logout");
  });
});
