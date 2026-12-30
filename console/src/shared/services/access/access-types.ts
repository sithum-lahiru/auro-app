import type { Role } from "../../api/model";
import { RefusedError } from "../../utils/refusal";

export const ItemStatus = { new: "new", active: "active", blocked: "blocked" } as const;
export type ItemStatus = (typeof ItemStatus)[keyof typeof ItemStatus];

export const ItemKind = {
  agent: "agent",
  vendorAgent: "vendor_agent",
  mcpServer: "mcp_server",
} as const;
export type ItemKind = (typeof ItemKind)[keyof typeof ItemKind];

export const RequestStatus = {
  waiting: "waiting",
  approved: "approved",
  denied: "denied",
  expired: "expired",
} as const;
export type RequestStatus = (typeof RequestStatus)[keyof typeof RequestStatus];

export type HistoryKind = "seen" | "allowed" | "refused" | "changed" | "waiting";

export type HistoryEntry = {
  kind: HistoryKind;
  what: string;
  who: string;
  /** ISO 8601. */
  at: string;
  why?: string;
};

/** A tool an MCP server offers, and the kinds of data it touches. */
export type Tool = {
  name: string;
  data: string[];
  /** The policy that asks a person before each use, when one does. */
  askPolicy?: string;
};

export type SignIn = "API key" | "None";

export type Connection = {
  url: string;
  signIn: SignIn;
  headerName: string;
  country: string;
  tools: Tool[];
};

export type AccessItem = {
  id: string;
  name: string;
  kind: ItemKind;
  platform: string;
  status: ItemStatus;
  createdBy: string;
  owner?: string;
  ownerHasLeft?: boolean;
  /** ISO 8601. */
  lastReviewed?: string;
  /** How Auro found an item nobody has reviewed. */
  found?: { at: string; through: string; activity: string };
  /** Use in the last 30 days, which Inventory shows. None when Auro has seen no use. */
  usage?: { people: number; runs: number; lastAt: string };
  /** What an agent may use, as grant ids (shared/utils/grants.ts). Empty for a server. */
  grants: string[];
  /** Only an MCP server has one. */
  connection?: Connection;
  /** Newest first. */
  history: HistoryEntry[];
};

export type AccessRequest = {
  id: string;
  agent: string;
  tool: string;
  server: string;
  policy: string;
  askedOf: string[];
  status: RequestStatus;
  askedAt: string;
  expiresAt: string;
  decidedBy?: string;
  /** Newest first. */
  history: HistoryEntry[];
};

export type AccessState = { items: AccessItem[]; requests: AccessRequest[] };

/** Who is making a change. The real API would take this from the session. */
export type Actor = { name: string; roles: Role[] };

/** What the add and edit server form holds. The key is checked, never kept. */
export type ServerDraft = {
  name: string;
  url: string;
  signIn: SignIn;
  headerName: string;
  owner: string;
  country: string;
};

export type AccessChange =
  | {
      type: "approve";
      ids: string[];
      owners: Record<string, string>;
      grants: string[];
      note?: string;
    }
  | { type: "stop"; ids: string[]; reason: string }
  | { type: "unblock"; id: string; note?: string }
  | { type: "set-grants"; id: string; grants: string[] }
  | { type: "set-owner"; id: string; owner: string }
  | { type: "decide"; id: string; decision: "approved" | "denied"; note?: string }
  | { type: "add-server"; id: string; draft: ServerDraft; tools: Tool[] }
  | { type: "edit-server"; id: string; draft: ServerDraft; tools: Tool[]; keyReplaced: boolean };

/** A change to access that was refused. */
export class AccessError extends RefusedError {
  override name = "AccessError";
}
