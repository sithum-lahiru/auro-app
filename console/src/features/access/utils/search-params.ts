import { ItemStatus, RequestStatus } from "../../../shared/services/access/access-types";
import { oneOf } from "../../../shared/utils/search-params";

export const AccessTab = { permissions: "permissions", approvals: "approvals" } as const;
export type AccessTab = (typeof AccessTab)[keyof typeof AccessTab];

export const KindFilter = { all: "all", agents: "agents", servers: "servers" } as const;
export type KindFilter = (typeof KindFilter)[keyof typeof KindFilter];

/**
 * The view state of /access. A default stays out of the URL: the Permissions
 * tab, items not reviewed, requests waiting, and every kind. `open` is the item
 * or request in the side panel.
 */
export type AccessSearch = {
  tab?: "approvals";
  status?: Exclude<ItemStatus, "new">;
  request?: Exclude<RequestStatus, "waiting">;
  kind?: Exclude<KindFilter, "all">;
  q?: string;
  open?: string;
};

/** Keeps the values the page has, and drops anything else (ADR-017). */
export function validateAccessSearch(raw: Record<string, unknown>): AccessSearch {
  const search: AccessSearch = {};
  if (raw.tab === AccessTab.approvals) search.tab = raw.tab;
  const status = oneOf(ItemStatus, raw.status);
  if (status && status !== "new") search.status = status;
  const request = oneOf(RequestStatus, raw.request);
  if (request && request !== "waiting") search.request = request;
  const kind = oneOf(KindFilter, raw.kind);
  if (kind && kind !== "all") search.kind = kind;
  // The router reads ?q=365 as a number.
  const q = typeof raw.q === "number" ? String(raw.q) : raw.q;
  if (typeof q === "string" && q.length > 0 && q.length <= 100) search.q = q;
  if (typeof raw.open === "string" && /^[a-z0-9-]{1,64}$/.test(raw.open)) search.open = raw.open;
  return search;
}
