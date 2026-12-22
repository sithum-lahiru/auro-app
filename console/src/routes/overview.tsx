import { createFileRoute, redirect } from "@tanstack/react-router";
import { validateOverviewSearch } from "../features/overview";
import { OverviewSkeleton } from "../features/placeholders";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useMeQuery } from "../shared/hooks/use-me-query";
import { droppedSearchParams } from "../shared/utils/search-params";

// A bad approval id leaves the URL, as on /decisions: the router merges
// validated params over the raw ones, so beforeLoad validates the raw params
// itself to see what was dropped.
export const Route = createFileRoute("/overview")({
  validateSearch: validateOverviewSearch,
  beforeLoad: ({ location }) => {
    const valid = validateOverviewSearch(location.search);
    if (droppedSearchParams(location.search, valid)) {
      throw redirect({ to: "/overview", search: valid, replace: true });
    }
  },
  component: OverviewPage,
});

// A stand-in until the page is restyled. The real one is OverviewScreen, in
// features/overview; its banner for the oldest pending approval is to be left out
// when it returns. This loads nothing, so it checks the role itself, as /rules does.
function OverviewPage() {
  const { data: me } = useMeQuery();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="The Overview needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  return <OverviewSkeleton />;
}
