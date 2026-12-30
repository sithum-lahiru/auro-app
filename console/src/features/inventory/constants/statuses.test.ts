import { expect, it } from "vitest";
import { chipTones } from "../../../shared/components/astryx/StatusFilter";
import { statuses } from "./statuses";

it("gives every status its own colour", () => {
  const tones = Object.values(statuses).map(({ tone }) => chipTones[tone]);
  expect(new Set(tones).size).toBe(tones.length);
});
