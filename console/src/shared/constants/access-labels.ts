import type { ItemKind, ItemStatus, RequestStatus } from "../services/access/access-types";

export const itemStatusLabels: Record<ItemStatus, string> = {
  new: "Not reviewed",
  active: "Approved",
  blocked: "Blocked",
};

export const requestStatusLabels: Record<RequestStatus, string> = {
  waiting: "Waiting",
  approved: "Approved",
  denied: "Denied",
  expired: "Expired",
};

export const kindLabels: Record<ItemKind, string> = {
  agent: "Agent",
  vendor_agent: "Vendor agent",
  mcp_server: "MCP server",
};
