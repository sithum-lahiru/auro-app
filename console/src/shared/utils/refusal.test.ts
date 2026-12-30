import { describe, expect, it } from "vitest";
import { RefusedError, refusalOf } from "./refusal";

describe("refusalOf", () => {
  it("shows a refused change's own title and help", () => {
    expect(refusalOf(new RefusedError("This name is taken", "Choose another."))).toEqual({
      title: "This name is taken",
      help: "Choose another.",
    });
    expect(refusalOf(null)).toBeUndefined();
  });

  it("doesn't show an unexpected error's own text", () => {
    expect(refusalOf(new Error("x is undefined"))?.title).toBe("Something went wrong");
  });
});
