import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { getPoliciesListResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import type { PolicySummary } from "../services/policy-types";
import { PolicyListSection, type PolicyListSectionProps } from "./PolicyListSection";

/** One policy named `name`, active and from Auro unless told otherwise, from the generated mock. */
function policy(name: string, overrides: Partial<PolicySummary> = {}): PolicySummary {
  const [base] = getPoliciesListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return { ...base, id: name, name, status: "active", origin: "auro_default", ...overrides };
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

const noFilters: PolicyListSectionProps = {
  status: "on",
  source: "all",
  q: "",
  onStatusChange: () => {},
  onSourceChange: () => {},
  onSearchChange: () => {},
  onOpen: () => {},
};

function renderSection(props: Partial<PolicyListSectionProps> = {}, client = createQueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <PolicyListSection {...noFilters} {...props} />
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

  it("loads every page, so the counts and the search cover them all", async () => {
    answer((params) =>
      params.get("cursor") === "c2"
        ? HttpResponse.json({ items: [policy("Northwind access")] })
        : HttpResponse.json({ items: [policy("Privacy Act starter")], nextCursor: "c2" }),
    );
    renderSection();

    expect(await screen.findByText("Northwind access")).toBeInTheDocument();
    expect(screen.getByText("Privacy Act starter")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^On ?2$/ })).toBeInTheDocument();
    expect(asked).toHaveLength(2);
    expect(asked[1]?.getAll("status")).toEqual(["active", "not_applied"]);
  });

  it("shows a problem, not part of the list, when a later page fails", async () => {
    const user = userEvent.setup();
    let isDown = true;
    answer((params) => {
      if (params.get("cursor") !== "c2") {
        return HttpResponse.json({ items: [policy("Privacy Act starter")], nextCursor: "c2" });
      }
      return isDown
        ? problem(500, "Auro couldn't read the registry.")
        : HttpResponse.json({ items: [policy("Northwind access")] });
    });
    const client = createQueryClient();
    client.setDefaultOptions({ queries: { retry: false } });
    renderSection({}, client);

    expect(await screen.findByText("Auro couldn't read the registry.")).toBeInTheDocument();
    expect(screen.queryByText("Privacy Act starter")).not.toBeInTheDocument();

    isDown = false;
    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(await screen.findByText("Northwind access")).toBeInTheDocument();
    expect(screen.getByText("Privacy Act starter")).toBeInTheDocument();
  });

  describe("with policies from both sources", () => {
    const names = () =>
      within(screen.getByRole("table", { name: "Policies" }))
        .getAllByRole("button")
        .map((button) => button.textContent);
    beforeEach(() =>
      answer(() =>
        HttpResponse.json({
          items: [
            policy("Privacy Act starter"),
            policy("Case handling", { origin: "custom" }),
            policy("Card data", { status: "not_applied" }),
          ],
        }),
      ),
    );

    it("shows the policies that are off on that tab", async () => {
      renderSection({ status: "off" });

      expect(await screen.findByRole("region", { name: "1 off" })).toBeInTheDocument();
      expect(names()).toEqual(["Card data"]);
    });

    it("filters by source, and counts what's left", async () => {
      renderSection({ source: "own" });

      expect(await screen.findByRole("button", { name: /^On ?1$/ })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /^Off ?0$/ })).toBeInTheDocument();
      expect(names()).toEqual(["Case handling"]);
    });

    it("searches by name, and says when nothing matches", async () => {
      renderSection({ q: "privacy" });
      expect(await screen.findByText("Privacy Act starter")).toBeInTheDocument();
      expect(names()).toEqual(["Privacy Act starter"]);

      cleanup();
      renderSection({ q: "zebra" });
      expect(await screen.findByText("Nothing matches that name")).toBeInTheDocument();
    });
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
    renderSection({}, client);

    expect(await screen.findByText("Auro couldn't read the registry.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});
