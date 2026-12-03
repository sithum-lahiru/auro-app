import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { Button, Card, Chip } from "../../../shared/components/ui";
import { registry, unregistered } from "../constants/placeholder-rows";
import { RegistryTable } from "../views/RegistryTable";
import { UnregisteredTable } from "../views/UnregisteredTable";

/**
 * The registry of agents and MCP servers, and the ones found unregistered, as
 * the mockup draws them. Nothing loads, and every button is disabled
 * (design.md, decisions 2 and 6).
 */
export function AgentsScreen() {
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Agents and MCP servers"
        description="Every agent and MCP server, its owner, and what it can reach. Unregistered ones cannot be called through Auro."
        actions={<Button isDisabled>Register</Button>}
      />
      <RegistryTable entries={registry} />
      <Card
        title="Found, not registered"
        aside={
          <span className="flex flex-wrap items-center gap-2 text-xs text-ink-muted">
            <Chip>2027</Chip>
            From Microsoft (Copilot Studio, Agent 365) and gateway traffic
          </span>
        }
        padding="none"
      >
        <UnregisteredTable entries={unregistered} />
      </Card>
    </div>
  );
}
