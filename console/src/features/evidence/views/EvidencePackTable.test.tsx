import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { getEvidencePacksListResponseMock } from "../../../shared/api/mocks/index.msw";
import type { EvidencePack } from "../services/evidence-types";
import { EvidencePackTable } from "./EvidencePackTable";

function pack(overrides: Partial<EvidencePack>): EvidencePack {
  const [base] = getEvidencePacksListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return { ...base, ...overrides };
}

const paging = { hasMore: false, isLoadingMore: false, onLoadMore: () => {} };

describe("EvidencePackTable", () => {
  it("shows a ready pack's period and status, with a Download link to its file", () => {
    const row = pack({
      id: "0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a",
      packKey: "privacy-act-starter",
      periodStart: "2026-11-01",
      periodEnd: "2026-11-30",
      status: "ready",
    });
    render(<EvidencePackTable packs={[row]} {...paging} />);

    expect(screen.getByText("privacy-act-starter")).toBeInTheDocument();
    // Written out, so the table can't agree with a wrong day, in any browser's locale.
    expect(screen.getByText("1 Nov, 2026 – 30 Nov, 2026")).toBeInTheDocument();
    expect(screen.getByText("Ready")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Download" })).toHaveAttribute(
      "href",
      "/api/v1/evidence-packs/0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a/file",
    );
  });

  it.each(["queued", "generating", "failed"] as const)(
    "offers no Download for a %s pack",
    (status) => {
      render(<EvidencePackTable packs={[pack({ status })]} {...paging} />);

      expect(screen.queryByRole("link", { name: "Download" })).not.toBeInTheDocument();
    },
  );
});
