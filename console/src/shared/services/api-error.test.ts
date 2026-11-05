import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getMe } from "../api/client";
import { isProblem, problemOf, statusOf } from "./api-error";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const noRole = {
  type: "no-role",
  status: 403,
  title: "You have no role in Auro yet. An administrator can give you one.",
};

async function thrownBy(call: () => Promise<unknown>) {
  try {
    await call();
  } catch (error) {
    return error;
  }
  throw new Error("the call didn't throw");
}

describe("problemOf and statusOf", () => {
  it("read the Problem the generated client threw with", async () => {
    server.use(
      http.get(
        "*/api/v1/me",
        () =>
          new HttpResponse(JSON.stringify(noRole), {
            status: 403,
            headers: { "Content-Type": "application/problem+json" },
          }),
      ),
    );
    const error = await thrownBy(() => getMe());

    expect(problemOf(error)).toEqual(noRole);
    expect(statusOf(error)).toBe(403);
  });

  it("find no Problem on an error without one, and keep its status", () => {
    const error = Object.assign(new Error(), { status: 502 });

    expect(problemOf(error)).toBeUndefined();
    expect(statusOf(error)).toBe(502);
  });

  it("find nothing on a value that isn't an error", () => {
    expect(problemOf("Failed to fetch")).toBeUndefined();
    expect(statusOf(undefined)).toBeUndefined();
  });
});

describe("isProblem", () => {
  it("needs a numeric status and a string title", () => {
    expect(isProblem(noRole)).toBe(true);
    expect(isProblem({ status: 403, title: "Refused." })).toBe(true);
    expect(isProblem({ status: "403", title: "Refused." })).toBe(false);
    expect(isProblem({ status: 403 })).toBe(false);
    expect(isProblem(null)).toBe(false);
  });
});
