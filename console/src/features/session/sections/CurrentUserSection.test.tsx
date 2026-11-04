import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getGetMeMockHandler } from "../../../shared/api/client/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { CurrentUserSection } from "./CurrentUserSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe("CurrentUserSection", () => {
  it("shows the signed-in person's name and roles", async () => {
    server.use(
      getGetMeMockHandler({ displayName: "Jordan Blake", roles: ["approver", "auditor"] }),
    );
    render(
      <QueryClientProvider client={createQueryClient()}>
        <CurrentUserSection />
      </QueryClientProvider>,
    );

    expect(await screen.findByText("Jordan Blake")).toBeInTheDocument();
    expect(screen.getByText("approver, auditor")).toBeInTheDocument();
  });
});
