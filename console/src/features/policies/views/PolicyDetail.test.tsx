import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { formatTime } from "../../../shared/utils/format";
import type { PolicyDetail as Policy, PolicyRule } from "../services/policy-types";
import { PolicyDetail, PolicyHeading } from "./PolicyDetail";

const rule = (overrides: Partial<PolicyRule>): PolicyRule => ({
  id: "5eed0900-0000-4000-8000-000000000001",
  key: "block-tfn",
  activePolicyCount: 1,
  ...overrides,
});

const starter: Policy = {
  id: "5eed0800-0000-4000-8000-000000000001",
  key: "privacy-act-starter",
  name: "Privacy Act starter",
  origin: "auro_default",
  version: "14",
  baseVersion: "14",
  mapsTo: ["Privacy Act"],
  status: "active",
  ruleCount: 2,
  rules: [],
};

const rows = () => within(screen.getByRole("list", { name: "Rules" })).getAllByRole("listitem");

describe("PolicyDetail", () => {
  it("shows what it maps to, its source and version, and its rules in order", () => {
    render(
      <PolicyDetail
        policy={{
          ...starter,
          rules: [
            rule({ id: "r1", position: 1, description: "Block tax file numbers", effect: "deny" }),
            rule({
              id: "r2",
              position: 2,
              description: "Ask before a new model",
              effect: "require_approval",
            }),
          ],
        }}
      />,
    );

    expect(screen.getByText("Maps to Privacy Act")).toBeInTheDocument();
    expect(screen.getByText("Auro default")).toBeInTheDocument();
    expect(screen.getByText("v14 · base v14")).toBeInTheDocument();
    expect(rows().map((row) => row.textContent)).toEqual([
      "1Block tax file numbersBlocks",
      "2Ask before a new modelNeeds approval",
    ]);
  });

  it("shows no Maps to chip when it maps to nothing", () => {
    render(<PolicyDetail policy={{ ...starter, mapsTo: [] }} />);

    expect(screen.queryByText(/^Maps to/)).not.toBeInTheDocument();
  });

  it("shows Shared · n only from 2 active policies", () => {
    render(
      <PolicyDetail
        policy={{
          ...starter,
          rules: [
            rule({ id: "r1", description: "Shared one", activePolicyCount: 3 }),
            rule({ id: "r2", description: "Own one", activePolicyCount: 1 }),
          ],
        }}
      />,
    );

    const [shared, own] = rows();
    expect(shared).toHaveTextContent("Shared · 3");
    expect(own).not.toHaveTextContent("Shared");
  });

  it("shows a rule's key, with no position or effect, when it has none", () => {
    render(<PolicyDetail policy={{ ...starter, rules: [rule({})] }} />);

    expect(rows().map((row) => row.textContent)).toEqual(["block-tfn"]);
  });

  it("reads the commit, repo and ref it was applied from, with Open in Git disabled", () => {
    render(
      <PolicyDetail
        policy={{
          ...starter,
          lastApply: {
            id: "5eed0a00-0000-4000-8000-000000000001",
            commitSha: "5eed000000000000000000000000000000000000",
            repo: "northwind/policy",
            ref: "refs/heads/main",
          },
        }}
      />,
    );

    const applied = screen.getByText("Applied from").nextElementSibling;
    expect(applied).toHaveTextContent(/^5eed000northwind\/policyrefs\/heads\/main$/);
    expect(screen.getByRole("button", { name: "Open in Git" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Copy as custom" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Compare" })).toBeDisabled();
  });

  it("reads when the apply finished, when it has", () => {
    const finishedAt = "2026-11-20T09:30:00Z";
    render(
      <PolicyDetail
        policy={{
          ...starter,
          lastApply: {
            id: "5eed0a00-0000-4000-8000-000000000001",
            commitSha: "5eed000000000000000000000000000000000000",
            finishedAt,
          },
        }}
      />,
    );

    const applied = screen.getByText("Applied from").nextElementSibling;
    expect(applied).toHaveTextContent(`5eed000${formatTime(finishedAt)}`);
  });

  it("says when it has no rules", () => {
    render(<PolicyDetail policy={starter} />);

    expect(screen.getByText("No rules")).toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "Rules" })).not.toBeInTheDocument();
  });

  it("says when it hasn't been applied from Git", () => {
    render(<PolicyDetail policy={starter} />);

    expect(screen.getByText("Not applied from Git yet")).toBeInTheDocument();
  });
});

describe("PolicyHeading", () => {
  it("shows a Retired chip beside the name", () => {
    render(<PolicyHeading policy={{ ...starter, status: "retired" }} />);

    expect(screen.getByText("Privacy Act starter").textContent).toBe("Privacy Act starterRetired");
  });

  it("shows the key when there's no name", () => {
    render(<PolicyHeading policy={{ ...starter, name: undefined }} />);

    expect(screen.getByText(/privacy-act-starter/)).toHaveTextContent("privacy-act-starterActive");
  });
});
