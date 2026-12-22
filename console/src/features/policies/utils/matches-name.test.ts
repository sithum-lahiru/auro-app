import { expect, it } from "vitest";
import { matchesName } from "./matches-name";

it("finds text in the name whatever its case, and ignores spaces around it", () => {
  const policy = { key: "card-data", name: "Keep card data out" };
  expect(matchesName(policy, " CARD ")).toBe(true);
  expect(matchesName(policy, "health")).toBe(false);
  expect(matchesName(policy, "")).toBe(true);
});

it("looks in the key when there's no name", () => {
  expect(matchesName({ key: "records-retention" }, "retention")).toBe(true);
});
