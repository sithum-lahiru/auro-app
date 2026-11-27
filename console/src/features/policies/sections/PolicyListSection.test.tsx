import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getPoliciesListResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { PolicyListSection } from "./PolicyListSection";

/** One policy named `name`, active, from the generated mock. */
function policy(name: string) {
  const [base] = getPoliciesListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return { ...base, name, status: "active" as const };
}

const asked: URLSearchParams[] = [];
const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  asked.length = 0;
});
afterAll(() => server.close());

function answer(resolve: (params: URLSearchParams) => Response) {
  server.use(
    http.get("*/api/v1/policies", ({ request }) => {
      const params = new URL(request.url).searchParams;
      asked.push(params);
      return resolve(params);
    }),
  );
}

function renderSection(client = createQueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <PolicyListSection onOpen={() => {}} />
    </QueryClientProvider>,
  );
}

const problem = (status: number, title: string) =>
  HttpResponse.json({ type: "x", status, title }, { status });

describe("PolicyListSection", () => {
  it("asks for active and not-applied policies only", async () => {
    answer(() => HttpResponse.json({ items: [policy("Privacy Act starter")] }));
    renderSection();

    expect(await screen.findByText("Privacy Act starter")).toBeInTheDocument();
    expect(asked[0]?.getAll("status")).toEqual(["active", "not_applied"]);
  });

  it("asks for the next page with its cursor on Load more, and adds its rows", async () => {
    const user = userEvent.setup();
    answer((params) =>
      params.get("cursor") === "c2"
        ? HttpResponse.json({ items: [policy("Northwind access")] })
        : HttpResponse.json({ items: [policy("Privacy Act starter")], nextCursor: "c2" }),
    );
    renderSection();

    await user.click(await screen.findByRole("button", { name: "Load more" }));

    expect(await screen.findByText("Northwind access")).toBeInTheDocument();
    expect(screen.getByText("Privacy Act starter")).toBeInTheDocument();
    expect(asked[1]?.get("cursor")).toBe("c2");
    expect(asked[1]?.getAll("status")).toEqual(["active", "not_applied"]);
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("says there are no policies yet before the first apply", async () => {
    answer(() => HttpResponse.json({ items: [] }));
    renderSection();

    expect(await screen.findByText("No policies yet")).toBeInTheDocument();
    expect(screen.getByText("They appear after the first apply from Git.")).toBeInTheDocument();
  });

  it("shows the denied state with the Problem's title on 403", async () => {
    answer(() => problem(403, "Policies needs the admin or auditor role."));
    renderSection();

    expect(
      await screen.findByText("Policies needs the admin or auditor role."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("shows the Problem's title and a retry on an error", async () => {
    answer(() => problem(500, "Auro couldn't read the registry."));
    const client = createQueryClient();
    client.setDefaultOptions({ queries: { retry: false } });
    renderSection(client);

    expect(await screen.findByText("Auro couldn't read the registry.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});
