import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PolicyTiles } from "./PolicyTiles";

/** A tile, by its label, whether or not a detail follows it after " · ". */
const tile = (label: string) => screen.getByText(new RegExp(`^${label}( · |$)`)).closest("p");

describe("PolicyTiles", () => {
  it("shows active and rules in use with their detail after a dot, and defaults not applied", () => {
    render(
      <PolicyTiles
        counts={{
          activeAuroDefault: 2,
          activeCustom: 1,
          notApplied: 4,
          rulesInUse: 27,
          rulesShared: 6,
        }}
      />,
    );

    expect(tile("Active")).toHaveTextContent(/^3Active · 2 Auro defaults, 1 custom$/);
    expect(tile("Rules in use")).toHaveTextContent(/^27Rules in use · 6 shared$/);
    expect(tile("Defaults not applied")).toHaveTextContent(/^4Defaults not applied$/);
    // A policy's status chip keeps "Not applied". The tile doesn't use it.
    expect(screen.queryByText("Not applied")).not.toBeInTheDocument();
  });

  it("says Auro default for one", () => {
    render(
      <PolicyTiles
        counts={{
          activeAuroDefault: 1,
          activeCustom: 0,
          notApplied: 0,
          rulesInUse: 1,
          rulesShared: 0,
        }}
      />,
    );

    expect(tile("Active")).toHaveTextContent(/^1Active · 1 Auro default, 0 custom$/);
  });

  it("shows no shared detail when no rule is shared", () => {
    render(
      <PolicyTiles
        counts={{
          activeAuroDefault: 1,
          activeCustom: 0,
          notApplied: 0,
          rulesInUse: 9,
          rulesShared: 0,
        }}
      />,
    );

    expect(tile("Rules in use")).toHaveTextContent(/^9Rules in use$/);
    expect(screen.queryByText(/shared/)).not.toBeInTheDocument();
  });

  it("reads each number as — with no counts, and each label alone", () => {
    render(<PolicyTiles />);

    expect(tile("Active")).toHaveTextContent(/^—Active$/);
    expect(tile("Rules in use")).toHaveTextContent(/^—Rules in use$/);
    expect(tile("Defaults not applied")).toHaveTextContent(/^—Defaults not applied$/);
  });
});
