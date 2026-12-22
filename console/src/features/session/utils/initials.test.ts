import { describe, expect, it } from "vitest";
import { initials } from "./initials";

describe("initials", () => {
  it.each([
    ["Maya Chen", "MC"],
    ["Ana Maria de Souza", "AS"],
    ["  priya  ", "P"],
    ["Élodie Őry", "ÉŐ"],
    ["", ""],
  ])("turns %j into %j", (name, expected) => {
    expect(initials(name)).toBe(expected);
  });
});
