import { createFileRoute } from "@tanstack/react-router";
import { SkeletonScreen } from "../features/placeholders";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useMeQuery } from "../shared/hooks/use-me-query";

export const Route = createFileRoute("/evidence")({
  component: EvidencePage,
});

// A stand-in until the page is restyled. The real one is EvidenceScreen, in features/evidence.
// It loads nothing, so it checks the role itself, as /rules does.
function EvidencePage() {
  const { data: me } = useMeQuery();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="Evidence needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  return <SkeletonScreen title="Evidence" columns={["Pack", "Period", "Status", "Download"]} />;
}
