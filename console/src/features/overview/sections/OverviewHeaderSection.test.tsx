import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getGetDeploymentMockHandler } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { OverviewHeaderSection } from "./OverviewHeaderSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderSection() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <OverviewHeaderSection />
    </QueryClientProvider>,
  );
}

/** Waits for the request, then for the answer to render, so an absence means something. */
async function settled(answered: () => boolean) {
  await waitFor(() => expect(answered()).toBe(true));
  await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
}

const subtitle =
  "Every AI decision at Northwind Housing Agency, checked against your policies and on the record.";

describe("OverviewHeaderSection", () => {
  it("names the organisation in the subtitle", async () => {
    server.use(getGetDeploymentMockHandler({ organisationName: "Northwind Housing Agency" }));
    renderSection();

    expect(await screen.findByText(subtitle)).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });

  it("shows the title alone when the deployment has no name", async () => {
    let answered = false;
    server.use(
      getGetDeploymentMockHandler(() => {
        answered = true;
        return {};
      }),
    );
    renderSection();

    await settled(() => answered);
    expect(screen.getByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
    expect(screen.queryByText(/Every AI decision/)).not.toBeInTheDocument();
  });

  it("shows the title alone, and no error, when the request fails", async () => {
    let answered = false;
    server.use(
      http.get("*/api/v1/deployment", () => {
        answered = true;
        return HttpResponse.json(
          { type: "internal", status: 500, title: "Something went wrong on our side." },
          { status: 500 },
        );
      }),
    );
    renderSection();

    await settled(() => answered);
    expect(screen.getByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
    expect(screen.queryByText(/Every AI decision/)).not.toBeInTheDocument();
    expect(screen.queryByText("Something went wrong on our side.")).not.toBeInTheDocument();
  });
});
