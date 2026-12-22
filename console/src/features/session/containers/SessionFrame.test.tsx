import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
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
  getGetMeMockHandler({ displayName: "Megan Carter", roles: ["admin"] }),
  getGetSummaryMockHandler(getGetSummaryResponseMock({ approvalsWaiting: 0 })),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
});
afterAll(() => server.close());

describe("SessionFrame", () => {
  it("shows the screens, the person and the open screen", async () => {
    render(
      <QueryClientProvider client={createQueryClient()}>
        <SessionFrame currentPath="/decisions">The screen</SessionFrame>
      </QueryClientProvider>,
    );

    expect(await screen.findByRole("button", { name: "Megan Carter" })).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Primary" })).toBeInTheDocument();
    expect(screen.getByRole("main")).toHaveTextContent("The screen");
  });

  it("collapses the side menu, keeps its links, and remembers it", async () => {
    const user = userEvent.setup();
    const frame = (
      <QueryClientProvider client={createQueryClient()}>
        <SessionFrame currentPath="/overview">The screen</SessionFrame>
      </QueryClientProvider>
    );
    const first = render(frame);
    await user.click(await screen.findByRole("button", { name: "Collapse side menu" }));

    const expand = screen.getByRole("button", { name: "Expand side menu" });
    expect(expand).toHaveFocus();
    expect(await screen.findByRole("link", { name: "Policies" })).toBeInTheDocument();

    first.unmount();
    render(frame);
    await user.click(await screen.findByRole("button", { name: "Expand side menu" }));

    expect(screen.getByRole("button", { name: "Collapse side menu" })).toBeInTheDocument();
  });
});
