import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PolicyTiles } from "./PolicyTiles";

const tile = (label: string) => screen.getByText(label).closest("p");

describe("PolicyTiles", () => {
  it("shows active, rules in use with shared, and not applied", () => {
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

    expect(tile("Active")).toHaveTextContent("3Active2 Auro defaults, 1 custom");
    expect(tile("Rules in use")).toHaveTextContent("27Rules in use6 shared");
    expect(tile("Not applied")).toHaveTextContent("4Not applied");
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

    expect(tile("Active")).toHaveTextContent("1Active1 Auro default, 0 custom");
  });

  it("shows no shared line when no rule is shared", () => {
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

  it("reads each number as — with no counts", () => {
    render(<PolicyTiles />);

    expect(tile("Active")).toHaveTextContent(/^—Active$/);
    expect(tile("Rules in use")).toHaveTextContent(/^—Rules in use$/);
    expect(tile("Not applied")).toHaveTextContent(/^—Not applied$/);
  });
});
