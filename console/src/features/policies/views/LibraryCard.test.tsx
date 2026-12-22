import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { PolicyRule, PolicySummary } from "../services/policy-types";
import { LibraryCard } from "./LibraryCard";

const policy: PolicySummary = {
  id: "5eed0800-0000-4000-8000-000000000001",
  key: "privacy-act-starter",
  name: "Privacy Act starter",
  origin: "auro_default",
  mapsTo: ["Privacy Act"],
  status: "active",
  ruleCount: 3,
};

const rule = (key: string, effect: PolicyRule["effect"]): PolicyRule => ({
  id: key,
  key,
  description: `The rule ${key}.`,
  effect,
  activePolicyCount: 1,
});

describe("LibraryCard", () => {
  it("shows each effect once, the first rule, and how many there are", () => {
    render(
      <LibraryCard
        policy={policy}
        rules={[rule("one", "deny"), rule("two", "redact"), rule("three", "deny")]}
        onOpen={() => {}}
      />,
    );

    expect(screen.getAllByRole("img").map((icon) => icon.getAttribute("aria-label"))).toEqual([
      "Blocks",
      "Redacts",
    ]);
    expect(screen.getByText("The rule one.")).toBeInTheDocument();
    expect(screen.getByText("3 rules. Maps to Privacy Act")).toBeInTheDocument();
  });

  it("says a policy is added, with nothing left to add", () => {
    render(<LibraryCard policy={policy} onOpen={() => {}} />);

    expect(screen.getByText("Added")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Add / })).not.toBeInTheDocument();
  });

  it("offers Add on one that isn't added, though it can't be used yet", () => {
    render(
      <LibraryCard
        policy={{ ...policy, status: "not_applied", mapsTo: [], ruleCount: 1 }}
        onOpen={() => {}}
      />,
    );

    expect(screen.queryByText("Added")).not.toBeInTheDocument();
    expect(screen.getByText("1 rule")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add Privacy Act starter" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
  });

  it("opens the policy from Details, by its key", async () => {
    const onOpen = vi.fn();
    render(<LibraryCard policy={policy} onOpen={onOpen} />);

    await userEvent.click(screen.getByRole("button", { name: "Details of Privacy Act starter" }));

    expect(onOpen).toHaveBeenCalledExactlyOnceWith("privacy-act-starter");
  });
});
