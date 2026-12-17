import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { FoundAgentsSection } from "../sections/FoundAgentsSection";
import { RegistrySection } from "../sections/RegistrySection";

/**
 * The registry of agents and MCP servers, read-only, then the agents found but
 * not registered. There's no Register or Block action, and no vendor copy
 * (design.md, decision 4).
 */
export function AgentsScreen() {
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Agents and MCP servers"
        description="Every agent and MCP server in the registry, and its owner."
      />
      <RegistrySection />
      <FoundAgentsSection />
    </div>
  );
}
