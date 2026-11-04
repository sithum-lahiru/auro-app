import { describe, expect, it, vi } from "vitest";
import { signIn } from "./sign-in";

function here(pathname: string, search: string) {
  return { pathname, search, assign: vi.fn() };
}

describe("signIn", () => {
  it("sends the browser to sign in, and back to the same path and search", () => {
    const at = here("/decisions", "?status=denied&page=2");
    signIn(at);

    expect(at.assign).toHaveBeenCalledWith(
      "/auth/login?return_to=%2Fdecisions%3Fstatus%3Ddenied%26page%3D2",
    );
  });

  it("leaves once, however many requests find the session ended", () => {
    const at = here("/", "");
    signIn(at);
    signIn(at);
    signIn(at);

    expect(at.assign).toHaveBeenCalledTimes(1);
  });
});
