import { describe, expect, it } from "vitest";
import { sortRows, timeOf } from "./sort-rows";

const same = (value: string) => value;

describe("sortRows", () => {
  it("sorts words both ways, and leaves the list it was given alone", () => {
    const names = ["Claude", "applicant", "Intake"];
    expect(sortRows(names, same, "ascending")).toEqual(["applicant", "Claude", "Intake"]);
    expect(sortRows(names, same, "descending")).toEqual(["Intake", "Claude", "applicant"]);
    expect(names).toEqual(["Claude", "applicant", "Intake"]);
  });

  it("reads a number inside words as a number", () => {
    const uses = ["35 uses", "9 uses", "120 uses"];
    expect(sortRows(uses, same, "ascending")).toEqual(["9 uses", "35 uses", "120 uses"]);
  });

  it("puts a row with nothing there last, both ways", () => {
    const rows = [{}, { at: "2027-02-10T00:00:00Z" }, { at: "2026-12-23T00:00:00Z" }];
    const [none, later, sooner] = rows;
    const at = (row: { at?: string }) => timeOf(row.at);
    expect(sortRows(rows, at, "ascending")).toEqual([sooner, later, none]);
    expect(sortRows(rows, at, "descending")).toEqual([later, sooner, none]);
  });

  it("keeps equal rows in the order they were in, both ways", () => {
    const rows = [
      { id: 1, result: "Allowed" },
      { id: 2, result: "Allowed" },
      { id: 3, result: "Blocked" },
    ];
    const ids = (direction: "ascending" | "descending") =>
      sortRows(rows, ({ result }) => result, direction).map(({ id }) => id);
    expect(ids("ascending")).toEqual([1, 2, 3]);
    expect(ids("descending")).toEqual([3, 1, 2]);
  });
});
