import { entryTypeLabels } from "../constants/labels";
import {
  type AgentSummary,
  type McpServerSummary,
  type PrincipalRef,
  PrincipalType,
} from "../services/agent-types";

// An observed agent has no key or name, so its external id names it (design.md, decision 3).
export const agentName = (agent: AgentSummary) =>
  agent.displayName ?? agent.key ?? agent.externalId ?? "Unnamed agent";

// An agent's Type, in the grid and the found card.
export const agentTypeLabel = (agent: AgentSummary) =>
  agent.type === PrincipalType.vendor_agent ? entryTypeLabels.vendorAgent : entryTypeLabels.agent;

// A server has no external id (design.md, decision 3).
export const serverName = (server: McpServerSummary) =>
  server.displayName ?? server.key ?? "Unnamed server";

// Not `refName`, which falls back to the owner's id (the spec).
export const ownerName = (owner?: PrincipalRef) => owner?.displayName ?? "No owner";
