import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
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

describe("SessionFrame", () => {
  it("shows the screens, the person and the open screen", async () => {
    render(
      <QueryClientProvider client={createQueryClient()}>
        <SessionFrame currentPath="/decisions">The screen</SessionFrame>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("button", { name: "Maya Chen" })).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Primary" })).toBeInTheDocument();
    expect(screen.getByRole("main")).toHaveTextContent("The screen");
  });
});
