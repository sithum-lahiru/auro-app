import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  getEvidencePacksListMockHandler,
  getEvidencePacksListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import type { EvidencePackStatus } from "../../../shared/services/ref-types";
import { LatestEvidenceSection } from "./LatestEvidenceSection";

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderSection() {
  render(
    <QueryClientProvider client={createQueryClient()}>
      <LatestEvidenceSection />
    </QueryClientProvider>,
  );
}

function newest(status: EvidencePackStatus) {
  const items = getEvidencePacksListResponseMock()
    .items.slice(0, 1)
    .map((pack) => ({
      ...pack,
      id: "00000000-0000-4000-8000-000000000001",
      packKey: "privacy-2026-q3",
      status,
    }));
  return { items };
}

describe("LatestEvidenceSection", () => {
  it.each([
    ["queued", "Queued"],
    ["generating", "Generating"],
    ["failed", "Failed"],
  ] as const)("shows a %s pack's status and no Download", async (status, label) => {
    server.use(getEvidencePacksListMockHandler(newest(status)));
    renderSection();

    expect(await screen.findByText("privacy-2026-q3")).toBeInTheDocument();
    expect(screen.getByText(label)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Download" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Generate" })).toBeDisabled();
  });

  it("offers Download for a ready pack", async () => {
    server.use(getEvidencePacksListMockHandler(newest("ready")));
    renderSection();

    expect(await screen.findByRole("link", { name: "Download" })).toHaveAttribute(
      "href",
      "/api/v1/evidence-packs/00000000-0000-4000-8000-000000000001/file",
    );
  });

  it("says no pack has been generated, with Generate disabled and no Download", async () => {
    server.use(getEvidencePacksListMockHandler({ items: [] }));
    renderSection();

    expect(await screen.findByText("No evidence pack has been generated yet.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Generate" })).toBeDisabled();
    expect(screen.queryByRole("link", { name: "Download" })).not.toBeInTheDocument();
  });
});
