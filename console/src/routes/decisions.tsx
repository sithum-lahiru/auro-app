import { createFileRoute, redirect } from "@tanstack/react-router";
import { validateDecisionsSearch } from "../features/decisions";
import { SkeletonScreen } from "../features/placeholders";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useMeQuery } from "../shared/hooks/use-me-query";
import { droppedSearchParams } from "../shared/utils/search-params";

// A bad value falls back to the default, and the URL loses it, so a shared
// link never carries a filter the screen isn't showing (ADR-017). The router
// merges validated params over the raw ones, so beforeLoad validates the raw
// params itself to see what was dropped.
export const Route = createFileRoute("/decisions")({
  validateSearch: validateDecisionsSearch,
  beforeLoad: ({ location }) => {
    const valid = validateDecisionsSearch(location.search);
    if (droppedSearchParams(location.search, valid)) {
      throw redirect({ to: "/decisions", search: valid, replace: true });
    }
  },
  component: DecisionsPage,
});

// A stand-in until the page is restyled. The real one is DecisionsScreen, in
// features/decisions; the URL already takes its filters, so shared links keep working.
// It loads nothing, so it checks the role itself, as /rules does.
function DecisionsPage() {
  const { data: me } = useMeQuery();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="Audit Trail needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  return (
    <SkeletonScreen
      title="Audit Trail"
      columns={["Time", "Who", "Did what", "Entry point", "Rule", "Result"]}
    />
  );
}
