import { oneOf } from "../../../shared/utils/search-params";

export const PackView = { report: "report", files: "files" } as const;
export type PackView = (typeof PackView)[keyof typeof PackView];

/** The list's tabs. One that's still being made is on the first only. */
export const PackTab = { all: "all", ready: "ready", failed: "failed" } as const;
export type PackTab = (typeof PackTab)[keyof typeof PackTab];

/**
 * The view state of /evidence in the demo. With no `pack` it's the list, where
 * `status` is the open tab, every pack is the default, and `q` is the search. The
 * report is a pack's first tab. `create` opens the form for a new one.
 */
export type PacksSearch = {
  status?: Exclude<PackTab, "all">;
  q?: string;
  pack?: string;
  view?: "files";
  create?: true;
};

/** Keeps the values the page has, and drops anything else (ADR-017). */
export function validatePacksSearch(raw: Record<string, unknown>): PacksSearch {
  if (typeof raw.pack === "string" && /^[a-z0-9-]{1,64}$/.test(raw.pack)) {
    const view = oneOf(PackView, raw.view);
    return { pack: raw.pack, ...(view === "files" ? { view } : {}) };
  }
  const status = oneOf(PackTab, raw.status);
  // The router reads ?q=2026 as a number.
  const q = typeof raw.q === "number" ? String(raw.q) : raw.q;
  return {
    ...(status && status !== "all" ? { status } : {}),
    ...(typeof q === "string" && q.length > 0 && q.length <= 100 ? { q } : {}),
    ...(raw.create === true ? { create: true } : {}),
  };
}
