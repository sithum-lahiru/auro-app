import { createFileRoute } from "@tanstack/react-router";
import { EmptyState } from "../shared/components/layout/EmptyState";

export const Route = createFileRoute("/")({ component: IndexPage });

function IndexPage() {
  return (
    <EmptyState
      title="Nothing to show yet"
      description="The console's screens land with their own tickets."
    />
  );
}
