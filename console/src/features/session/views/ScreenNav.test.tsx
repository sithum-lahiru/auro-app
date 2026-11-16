import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { screens } from "../constants/screens";
import { ScreenNav } from "./ScreenNav";

describe("ScreenNav", () => {
  it("marks only the open screen as the current page", () => {
    render(<ScreenNav screens={screens} currentPath="/approvals" />);

    expect(screen.getByRole("link", { name: "Approvals" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "Decisions" })).not.toHaveAttribute("aria-current");
    expect(screen.getByRole("link", { name: "Evidence" })).not.toHaveAttribute("aria-current");
  });
});
