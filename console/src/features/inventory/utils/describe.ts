import type { AccessItem } from "../../../shared/services/access/access-types";
import { formatSpan } from "../../../shared/utils/format";
import { describeGrants, grantNames, MODELS, readGrant } from "../../../shared/utils/grants";
import { InventoryTab, Platform } from "./search-params";

const isModel = (grant: string) => readGrant(grant).source === MODELS;
// A vendor's platform doesn't tell Auro what its agents use, nor does an agent nobody reviewed.
const isUnknown = (item: AccessItem) => item.kind === "vendor_agent" || item.status === "new";

/** What an item can reach, in a line: a server's tools, or the servers an agent may use. */
export function canReach(item: AccessItem, items: AccessItem[]) {
  if (item.connection) {
    const count = item.connection.tools.length;
    return `${count} ${count === 1 ? "tool" : "tools"}`;
  }
  const tools = item.grants.filter((grant) => !isModel(grant));
  if (tools.length === 0 && isUnknown(item)) return "Not known yet";
  return describeGrants(tools, items);
}

export function modelOf(item: AccessItem) {
  if (item.kind === "mcp_server") return "None";
  return grantNames(item.grants.filter(isModel)) || (isUnknown(item) ? "Not known yet" : "None");
}

export function lastUsed(item: AccessItem, now = Date.now()) {
  return item.usage ? `${formatSpan(item.usage.lastAt, undefined, now)} ago` : "Not used yet";
}

export function isOnTab(item: AccessItem, tab: InventoryTab) {
  // Auro lists a workflow once it signs in with its own identity. None does yet.
  if (tab === InventoryTab.workflows) return false;
  return (tab === InventoryTab.servers) === (item.kind === "mcp_server");
}

const platforms: Record<Exclude<Platform, "all">, string[]> = {
  microsoft: ["Copilot Studio", "Microsoft 365"],
  claude: ["Claude"],
  "in-house": ["In-house"],
};

export function isOnPlatform(item: AccessItem, platform: Platform) {
  return platform === Platform.all || platforms[platform].includes(item.platform);
}
