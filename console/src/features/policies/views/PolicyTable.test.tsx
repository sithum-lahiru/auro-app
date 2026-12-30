import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { PolicySummary } from "../services/policy-types";
import { PolicyTable } from "./PolicyTable";

const rest = { emptyTitle: "Nothing here", onOpen: () => {} };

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
  lastApply: {
    id: "5eed0a00-0000-4000-8000-000000000001",
    commitSha: "5eed000000000000000000000000000000000000",
    finishedAt: "2026-11-02T14:05:00Z",
  },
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

const cells = (row: HTMLElement) =>
  within(row)
    .getAllByRole("cell")
    .map((cell) => cell.textContent);

describe("PolicyTable", () => {
  it("shows each policy's name and version, status, source, rule count and last change", () => {
    render(<PolicyTable policies={[starter, retention]} {...rest} />);

    const [, first, second] = screen.getAllByRole("row");
    if (!first || !second) throw new Error("expected two rows");
    expect(cells(first)).toEqual([
      "Privacy Act starterVersion 14",
      "On",
      "Auro library",
      "12",
      "2 Nov, 2026",
    ]);
    // With no name it shows the key, and with no version the library's.
    expect(cells(second)).toEqual([
      "records-retentionVersion 2",
      "Off",
      "Auro library",
      "5",
      "Not yet",
    ]);
  });

  it("names the columns in order, with the status after the name", () => {
    render(<PolicyTable policies={[starter]} {...rest} />);

    // Each heading's sort button has the column's name.
    const headers = screen.getAllByRole("columnheader");
    const names = ["Policy name", "Status", "Source", "Rules", "Last changed"];
    expect(headers).toHaveLength(names.length);
    names.forEach((name, index) => {
      expect(within(headers[index] as HTMLElement).getByRole("button", { name })).toBeVisible();
    });
  });

  it("opens a policy from its name, by its key", async () => {
    const onOpen = vi.fn();
    render(<PolicyTable policies={[starter]} {...rest} onOpen={onOpen} />);

    await userEvent.click(screen.getByRole("button", { name: "Privacy Act starter" }));

    // Once, though the click also reaches the row.
    expect(onOpen).toHaveBeenCalledExactlyOnceWith("privacy-act-starter");
  });

  it("opens a policy from anywhere on its row, and leaves focus on its name", async () => {
    const onOpen = vi.fn();
    render(<PolicyTable policies={[starter, retention]} {...rest} onOpen={onOpen} />);

    await userEvent.click(screen.getByText("2 Nov, 2026"));

    expect(onOpen).toHaveBeenCalledExactlyOnceWith("privacy-act-starter");
    expect(screen.getByRole("button", { name: "Privacy Act starter" })).toHaveFocus();
  });
});
