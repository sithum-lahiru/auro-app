import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { PolicySummary } from "../services/policy-types";
import { PolicyTable } from "./PolicyTable";

const paging = { hasMore: false, isLoadingMore: false, onLoadMore: () => {}, onOpen: () => {} };

const starter: PolicySummary = {
  id: "5eed0800-0000-4000-8000-000000000001",
  key: "privacy-act-starter",
  name: "Privacy Act starter",
  origin: "auro_default",
  version: "14",
  baseVersion: "14",
  mapsTo: ["Privacy Act"],
  status: "active",
  ruleCount: 12,
};

// An Auro default with no name and no version, from base 2, not applied.
const retention: PolicySummary = {
  id: "5eed0800-0000-4000-8000-000000000009",
  key: "records-retention",
  origin: "auro_default",
  baseVersion: "2",
  mapsTo: [],
  status: "not_applied",
  ruleCount: 5,
};

// The row header is the first column, then the other cells in order.
const cells = (row: HTMLElement) =>
  [...within(row).getAllByRole("rowheader"), ...within(row).getAllByRole("gridcell")].map(
    (cell) => cell.textContent,
  );

describe("PolicyTable", () => {
  it("shows each policy's name and version, source, rule count and status", () => {
    render(<PolicyTable policies={[starter, retention]} {...paging} />);

    const [, first, second] = screen.getAllByRole("row");
    if (!first || !second) throw new Error("expected two rows");
    expect(cells(first)).toEqual([
      "Privacy Act starterv14 · base v14",
      "Auro default",
      "12",
      "Active",
    ]);
    expect(cells(second)).toEqual(["records-retentionbase v2", "Auro default", "5", "Not applied"]);
  });

  it("names the columns as the mockup does", () => {
    render(<PolicyTable policies={[starter]} {...paging} />);

    expect(screen.getAllByRole("columnheader").map((header) => header.textContent)).toEqual([
      "Policy",
      "Source",
      "Rules",
      "Status",
    ]);
  });
});
