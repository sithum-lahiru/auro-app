import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getPoliciesGetResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { PolicyDetailSection } from "./PolicyDetailSection";

const server = setupServer();
beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
  // jsdom has <dialog> but not these, which the side panel opens and closes with.
  HTMLDialogElement.prototype.showModal ??= function showModal(this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close ??= function close(this: HTMLDialogElement) {
    this.open = false;
  };
});
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe("PolicyDetailSection", () => {
  it("shows the 404's title and Close for a key with no policy", async () => {
    server.use(
      http.get("*/api/v1/policies/no-such-policy", () =>
        HttpResponse.json(
          { type: "not-found", status: 404, title: "No policy has that key." },
          { status: 404 },
        ),
      ),
    );
    render(
      <QueryClientProvider client={createQueryClient()}>
        <PolicyDetailSection policyKey="no-such-policy" onClose={() => {}} />
      </QueryClientProvider>,
    );

    expect(await screen.findByText("No policy has that key.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Close" })).toBeInTheDocument();
  });

  it("names the policy by its key in the heading while it loads", async () => {
    server.use(http.get("*/api/v1/policies/privacy-act-starter", () => new Promise(() => {})));
    render(
      <QueryClientProvider client={createQueryClient()}>
        <PolicyDetailSection policyKey="privacy-act-starter" onClose={() => {}} />
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("heading", { level: 2 })).toHaveTextContent(
      "privacy-act-starter",
    );
  });

  it("shows the 403's title with no retry", async () => {
    server.use(
      http.get("*/api/v1/policies/privacy-act-starter", () =>
        HttpResponse.json(
          { type: "forbidden", status: 403, title: "Policies needs the admin or auditor role." },
          { status: 403 },
        ),
      ),
    );
    render(
      <QueryClientProvider client={createQueryClient()}>
        <PolicyDetailSection policyKey="privacy-act-starter" onClose={() => {}} />
      </QueryClientProvider>,
    );

    expect(
      await screen.findByText("Policies needs the admin or auditor role."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("keeps a loaded policy when a refresh fails", async () => {
    server.use(
      http.get("*/api/v1/policies/privacy-act-starter", () =>
        HttpResponse.json({
          ...getPoliciesGetResponseMock(),
          key: "privacy-act-starter",
          name: "Privacy Act starter",
          mapsTo: ["Privacy Act"],
        }),
      ),
    );
    const client = createQueryClient();
    client.setDefaultOptions({ queries: { retry: false } });
    render(
      <QueryClientProvider client={client}>
        <PolicyDetailSection policyKey="privacy-act-starter" onClose={() => {}} />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("Maps to Privacy Act")).toBeInTheDocument();

    server.use(
      http.get("*/api/v1/policies/privacy-act-starter", () =>
        HttpResponse.json(
          { type: "unavailable", status: 503, title: "Auro can't reach its database." },
          { status: 503 },
        ),
      ),
    );
    await client.refetchQueries();

    await waitFor(() => expect(client.getQueryCache().getAll()[0]?.state.status).toBe("error"));
    expect(screen.getByText("Maps to Privacy Act")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });
});
