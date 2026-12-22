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
    <div className="flex flex-col gap-8">
      <PageHeader title="Inventory" />
      <RegistrySection />
      <FoundAgentsSection />
    </div>
  );
}
