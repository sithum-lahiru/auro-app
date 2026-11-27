import { QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { setupServer } from "msw/node";
import type { PropsWithChildren } from "react";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { getDecisionsGetMockHandler, getDecisionsGetResponseMock } from "../api/mocks/index.msw";
import { createQueryClient } from "../services/query-client";
import { useIdentificationQuery } from "./use-identification-query";

const decisionRequests: string[] = [];
const server = setupServer(
  getDecisionsGetMockHandler(({ params }) => {
    decisionRequests.push(String(params.id));
    return getDecisionsGetResponseMock({ id: String(params.id), identification: "signed" });
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  decisionRequests.length = 0;
});
afterAll(() => server.close());

function wrapper({ children }: PropsWithChildren) {
  return <QueryClientProvider client={createQueryClient()}>{children}</QueryClientProvider>;
}

describe("useIdentificationQuery", () => {
  it("reads the pending decision's identification when enabled", async () => {
    const id = "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a12";
    const { result } = renderHook(() => useIdentificationQuery(id, true), { wrapper });

    await waitFor(() => expect(result.current.data).toBe("signed"));
    expect(decisionRequests).toEqual([id]);
  });

  // An admin or auditor opening an approval with no pending decision would
  // otherwise ask for /api/v1/decisions/ with an empty id.
  it("asks for nothing when there's no pending decision, even when enabled", async () => {
    const { result } = renderHook(() => useIdentificationQuery(undefined, true), { wrapper });

    // Give a request that shouldn't happen a turn to go out.
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(result.current.fetchStatus).toBe("idle");
    expect(decisionRequests).toEqual([]);
  });

  it("asks for nothing when not enabled, as for an approver", async () => {
    const id = "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a12";
    const { result } = renderHook(() => useIdentificationQuery(id, false), { wrapper });

    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(result.current.fetchStatus).toBe("idle");
    expect(decisionRequests).toEqual([]);
  });
});
