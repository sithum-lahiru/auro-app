import { describe, expect, it } from "vitest";
import { onePageOnly } from "./use-refresh-interval";

const loaded = (pages: number) => ({ state: { data: { pages: Array.from({ length: pages }) } } });

describe("onePageOnly", () => {
  it("keeps the interval before the first page and with one page", () => {
    expect(onePageOnly(10_000)({ state: {} })).toBe(10_000);
    expect(onePageOnly(10_000)(loaded(1))).toBe(10_000);
  });

  it("is false once a second page is loaded", () => {
    expect(onePageOnly(10_000)(loaded(2))).toBe(false);
  });

  it("stays false while idle", () => {
    expect(onePageOnly(false)(loaded(1))).toBe(false);
  });
});
