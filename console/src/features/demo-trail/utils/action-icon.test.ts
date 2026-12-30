import { describe, expect, it } from "vitest";
import {
  AccessIcon,
  DocumentIcon,
  EvidenceIcon,
  ModelIcon,
  PolicyIcon,
  ServerIcon,
} from "../../../shared/components/astryx/icons";
import type { TrailRecord } from "../../../shared/services/demo/trail-types";
import { actionIcon } from "./action-icon";

const record: TrailRecord = {
  id: "7cda459c",
  at: "2026-12-30T10:00:00Z",
  did: "Update a case",
  on: "Case system",
  entry: "gateway",
  result: "allowed",
  reason: "",
};
const change = { ...record, entry: "console", result: "changed" } as const;

describe("actionIcon", () => {
  it.each([
    ["a tool", record, ServerIcon],
    ["a model", { ...record, did: "Use Model Y", on: undefined }, ModelIcon],
    ["a document", { ...record, did: "Read a document", entry: "connect" as const }, DocumentIcon],
    ["a policy", { ...change, link: { to: "policy" as const, id: "p" } }, PolicyIcon],
    ["a failed pack", { ...change, did: "Created an evidence pack" }, EvidenceIcon],
    ["access", { ...change, did: "Blocked an agent" }, AccessIcon],
  ])("shows what was acted on: %s", (_, one, icon) => {
    expect(actionIcon(one)).toBe(icon);
  });
});
