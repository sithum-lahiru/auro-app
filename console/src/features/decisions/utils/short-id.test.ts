import { describe, expect, it } from "vitest";
import { shortHash, shortId } from "./short-id";

describe("shortId", () => {
  it("is the id's last eight characters, in two fours", () => {
    expect(shortId("019ac3f2-7b1e-7c44-9d3a-5e6f7f3a91c2")).toBe("7f3a·91c2");
  });

  it("tells apart two decisions made in the same minute", () => {
    const first = "019ac3f2-7b1e-7c44-9d3a-5e6f7f3a91c2";
    const second = "019ac3f2-7b1f-7d10-8e21-0a1b2c3d4e5f";
    expect(first.slice(0, 8)).toBe(second.slice(0, 8));
    expect(shortId(first)).not.toBe(shortId(second));
  });
});

describe("shortHash", () => {
  it("keeps the first and last four characters", () => {
    expect(shortHash(`4be1${"0".repeat(56)}09af`)).toBe("4be1…09af");
  });

  it("shows a hash too short to shorten whole", () => {
    expect(shortHash("9f2c4e")).toBe("9f2c4e");
  });
});
