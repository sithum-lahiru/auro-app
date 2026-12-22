import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getGetMeMockHandler } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { AccessSection } from "./AccessSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderSection() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <AccessSection>
        <p>The screen</p>
      </AccessSection>
    </QueryClientProvider>,
  );
}

describe("AccessSection", () => {
  it("shows the screen to a person with a role", async () => {
    server.use(getGetMeMockHandler({ displayName: "Megan Carter", roles: ["admin"] }));
    renderSection();

    expect(await screen.findByText("The screen")).toBeInTheDocument();
  });

  it("shows the denied state, with its reason, to a person with no role", async () => {
    server.use(getGetMeMockHandler({ displayName: "Robin Hale", roles: [] }));
    renderSection();

    expect(
      await screen.findByRole("heading", { name: "You don't have a role in Auro yet" }),
    ).toBeInTheDocument();
    expect(screen.getByText(/Ask an administrator to give you one/)).toBeInTheDocument();
    expect(screen.queryByText("The screen")).not.toBeInTheDocument();
  });
});
