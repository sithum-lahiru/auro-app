import { oneOf } from "../../../shared/utils/search-params";

export const InventoryTab = {
  agents: "agents",
  servers: "servers",
  workflows: "workflows",
} as const;
export type InventoryTab = (typeof InventoryTab)[keyof typeof InventoryTab];

/** The folder tabs. Overdue and due soon are approved too, so they count twice. */
export const InventoryStatus = {
  approved: "approved",
  overdue: "overdue",
  soon: "soon",
  new: "new",
  blocked: "blocked",
} as const;
export type InventoryStatus = (typeof InventoryStatus)[keyof typeof InventoryStatus];

export const Platform = {
  all: "all",
  microsoft: "microsoft",
  claude: "claude",
  inHouse: "in-house",
} as const;
export type Platform = (typeof Platform)[keyof typeof Platform];

/**
 * The view state of /agents. A default stays out of the URL: the Agents tab,
 * what's approved, and every platform. `open` is the item in the side panel.
 */
export type InventorySearch = {
  tab?: Exclude<InventoryTab, "agents">;
  status?: Exclude<InventoryStatus, "approved">;
  platform?: Exclude<Platform, "all">;
  q?: string;
  open?: string;
};

/** Keeps the values the page has, and drops anything else (ADR-017). */
export function validateInventorySearch(raw: Record<string, unknown>): InventorySearch {
  const search: InventorySearch = {};
  const tab = oneOf(InventoryTab, raw.tab);
  if (tab && tab !== "agents") search.tab = tab;
  const status = oneOf(InventoryStatus, raw.status);
  if (status && status !== "approved") search.status = status;
  const platform = oneOf(Platform, raw.platform);
  if (platform && platform !== "all") search.platform = platform;
  // The router reads ?q=365 as a number.
  const q = typeof raw.q === "number" ? String(raw.q) : raw.q;
  if (typeof q === "string" && q.length > 0 && q.length <= 100) search.q = q;
  if (typeof raw.open === "string" && /^[a-z0-9-]{1,64}$/.test(raw.open)) search.open = raw.open;
  return search;
}
