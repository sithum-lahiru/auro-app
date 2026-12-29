import type { PackStatus } from "../services/demo/trail-types";

export const packChips: Record<
  PackStatus,
  { label: string; tone: "success" | "neutral" | "danger" }
> = {
  ready: { label: "Ready", tone: "success" },
  building: { label: "Building", tone: "neutral" },
  failed: { label: "Failed", tone: "danger" },
};
