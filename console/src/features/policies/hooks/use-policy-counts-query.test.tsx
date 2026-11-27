import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import { useGetSummary } from "../../../shared/api/client";
import { getGetSummaryResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { usePolicyCountsQuery } from "./use-policy-counts-query";

let asked = 0;
const server = setupServer(
  http.get("*/api/v1/summary", () => {
    asked += 1;
    return HttpResponse.json(getGetSummaryResponseMock({ approvalsWaiting: 3 }));
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  asked = 0;
});
afterAll(() => server.close());

// The sidebar's waiting count, asked as `features/session` asks it. Features
// never import each other, so this repeats its call.
function Both() {
  const waiting = useGetSummary(undefined, {
    query: { select: (response) => response.data.approvalsWaiting },
  });
  const counts = usePolicyCountsQuery();
  return (
    <p>
      {waiting.data ?? "-"} {counts.data ? "counts" : "-"}
    </p>
  );
}

describe("usePolicyCountsQuery", () => {
  it("shares one summary request with the sidebar's waiting count", async () => {
    render(
      <QueryClientProvider client={createQueryClient()}>
        <Both />
      </QueryClientProvider>,
    );

    expect(await screen.findByText("3 counts")).toBeInTheDocument();
    expect(asked).toBe(1);
  });
});
