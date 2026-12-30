import { describe, expect, it } from "vitest";
import { initials } from "./initials";

describe("initials", () => {
  it.each([
    ["Megan Carter", "MC"],
    ["Ana Maria de Souza", "AS"],
    ["  paige  ", "PA"],
    ["Élodie Őry", "ÉŐ"],
    ["", ""],
  ])("turns %j into %j", (name, expected) => {
    expect(initials(name)).toBe(expected);
  });
});
