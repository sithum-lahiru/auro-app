import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getGetDeploymentQueryKey } from "../../../shared/api/client";
import {
  getGetDeploymentMockHandler,
  getGetMeMockHandler,
  getGetSummaryMockHandler,
  getGetSummaryResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { SessionFrame } from "./SessionFrame";

const server = setupServer(
  getGetMeMockHandler({ displayName: "Maya Chen", roles: ["admin"] }),
  getGetSummaryMockHandler(getGetSummaryResponseMock({ approvalsWaiting: 0 })),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderFrame() {
  const client = createQueryClient();
  render(
    <QueryClientProvider client={client}>
      <SessionFrame currentPath="/decisions">The screen</SessionFrame>
    </QueryClientProvider>,
  );
  return client;
}

async function settled(client: ReturnType<typeof createQueryClient>) {
  await waitFor(() =>
    expect(client.getQueryState(getGetDeploymentQueryKey())?.status).toMatch(/success|error/),
  );
}

describe("SessionFrame: the sidebar's footer", () => {
  it("shows the organisation, the person, their roles and Sign out", async () => {
    server.use(getGetDeploymentMockHandler({ organisationName: "Northwind Housing Agency" }));
    renderFrame();

    expect(await screen.findByText("Northwind Housing Agency")).toBeInTheDocument();
    expect(screen.getByText("Maya Chen")).toBeInTheDocument();
    expect(screen.getByText("admin")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sign out" })).toBeInTheDocument();
    expect(screen.getByText("The screen")).toBeInTheDocument();
  });

  it.each([
    ["no organisation name", getGetDeploymentMockHandler({})],
    [
      "a refusal",
      http.get("*/api/v1/deployment", () =>
        HttpResponse.json({ type: "x", status: 403, title: "Not yet." }, { status: 403 }),
      ),
    ],
  ])("leaves the organisation line out on %s, with no error", async (_, deployment) => {
    server.use(deployment);
    const client = renderFrame();

    await settled(client);
    expect(screen.getByText("Maya Chen")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sign out" })).toBeInTheDocument();
    expect(screen.queryByText("Northwind Housing Agency")).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("doesn't retry a failed organisation name", async () => {
    let requests = 0;
    server.use(
      http.get("*/api/v1/deployment", () => {
        requests += 1;
        return HttpResponse.json({ type: "x", status: 500, title: "Down." }, { status: 500 });
      }),
    );
    const client = renderFrame();

    await settled(client);
    expect(requests).toBe(1);
  });
});
