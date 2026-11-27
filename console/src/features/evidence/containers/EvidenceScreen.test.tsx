import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { getEvidencePacksListResponseMock } from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { EvidenceScreen } from "./EvidenceScreen";

const [base] = getEvidencePacksListResponseMock().items;
if (!base) throw new Error("the mock has no items");

const server = setupServer(
  http.get("*/api/v1/evidence-packs", () =>
    HttpResponse.json({
      items: [
        {
          ...base,
          id: "9e8d7c6b-5a49-4382-9716-a5b4c3d2e1f0",
          packKey: "ready-one",
          status: "ready",
        },
        {
          ...base,
          id: "0f1e2d3c-4b5a-4968-8776-655443322110",
          packKey: "generating-one",
          status: "generating",
        },
      ],
    }),
  ),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

describe("EvidenceScreen", () => {
  it("lists packs as Pack, Period, Status and Download, with Generate privacy pack disabled", async () => {
    render(
      <QueryClientProvider client={createQueryClient()}>
        <EvidenceScreen />
      </QueryClientProvider>,
    );

    const ready = (await screen.findByText("ready-one")).closest<HTMLElement>('[role="row"]');
    const generating = screen.getByText("generating-one").closest<HTMLElement>('[role="row"]');
    if (!ready || !generating) throw new Error("expected two rows");
    expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual([
      "Pack",
      "Period",
      "Status",
      "Download",
    ]);
    expect(within(ready).getByRole("link", { name: "Download" })).toBeInTheDocument();
    expect(within(generating).queryByRole("link", { name: "Download" })).not.toBeInTheDocument();
    expect(
      screen.getByText("Proof for your auditors, privacy reviews and leadership."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Generate privacy pack" })).toBeDisabled();
  });
});
