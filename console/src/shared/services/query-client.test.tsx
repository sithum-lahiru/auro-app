import { QueryClientProvider, useMutation } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { useState } from "react";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { SessionEnded } from "../components/layout/SessionEnded";
import { meQueryOptions } from "../hooks/use-me-query";
import { createQueryClient, isSessionEnded } from "./query-client";
import { signIn } from "./sign-in";

vi.mock("./sign-in", () => ({ signIn: vi.fn() }));

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
beforeEach(() => vi.mocked(signIn).mockClear());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const problem = (status: number) =>
  HttpResponse.json({ status, title: "Sign in to use Auro." }, { status });

describe("createQueryClient", () => {
  it("sends the browser to sign in when a query answers 401", async () => {
    server.use(http.get("*/api/v1/me", () => problem(401)));
    const client = createQueryClient();

    await expect(client.fetchQuery(meQueryOptions())).rejects.toSatisfy(isSessionEnded);
    expect(signIn).toHaveBeenCalledOnce();
  });

  it("leaves other failures where they are", async () => {
    server.use(http.get("*/api/v1/me", () => problem(403)));
    const client = createQueryClient();

    await expect(client.fetchQuery(meQueryOptions())).rejects.toBeInstanceOf(Error);
    expect(signIn).not.toHaveBeenCalled();
  });

  it("never retries a 4xx, and retries anything else a few times", () => {
    const retry = createQueryClient().getDefaultOptions().queries?.retry;
    if (typeof retry !== "function") {
      throw new Error("retry is not a function");
    }
    const failed = (status?: number) => Object.assign(new Error(), { status });

    expect(retry(0, failed(401))).toBe(false);
    expect(retry(0, failed(404))).toBe(false);
    expect(retry(0, failed(503))).toBe(true);
    expect(retry(0, new TypeError("Failed to fetch"))).toBe(true);
    expect(retry(3, failed(503))).toBe(false);
  });
});

// A Section with a write, as a feature will have: the generated client throws
// with the status, as postNote does here.
async function postNote(text: string) {
  const res = await fetch("/api/notes", { method: "POST", body: text });
  if (!res.ok) {
    throw Object.assign(new Error(), { status: res.status });
  }
}

function NoteSection() {
  const [text, setText] = useState("");
  const save = useMutation({ mutationFn: postNote });
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        save.mutate(text);
      }}
    >
      <label>
        Note
        <textarea value={text} onChange={(event) => setText(event.target.value)} />
      </label>
      <button type="submit">Save</button>
      {save.isError && isSessionEnded(save.error) ? <SessionEnded /> : null}
    </form>
  );
}

describe("a write that answers 401", () => {
  it("says the session ended, keeps what was typed, and stays on the page", async () => {
    server.use(http.post("*/api/notes", () => problem(401)));
    render(
      <QueryClientProvider client={createQueryClient()}>
        <NoteSection />
      </QueryClientProvider>,
    );

    await userEvent.type(screen.getByLabelText("Note"), "Tenancy check for unit 4B");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Your session ended");
    expect(screen.getByLabelText("Note")).toHaveValue("Tenancy check for unit 4B");
    expect(signIn).not.toHaveBeenCalled();
  });
});
