import { createFileRoute } from "@tanstack/react-router";
import { AgentsScreen } from "../features/agents";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useMeQuery } from "../shared/hooks/use-me-query";

export const Route = createFileRoute("/agents")({
  component: AgentsPage,
});

// Both lists need admin or auditor, so without either the screen shows one
// denied state and mounts no Section, as /policies does. The API still
// refuses; this only hides (ADR-017).
function AgentsPage() {
  const { data: me } = useMeQuery();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="Agents and MCP servers needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  return <AgentsScreen />;
}
