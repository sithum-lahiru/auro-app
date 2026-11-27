import { createFileRoute, redirect } from "@tanstack/react-router";
import { OverviewScreen, validateOverviewSearch } from "../features/overview";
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

// Every Section on the Overview needs admin or auditor, so without either the
// screen shows one denied state and mounts none, rather than four failing
// cards. The API still refuses; this only hides (ADR-017).
//
// Opening or closing the banner's approval adds a history entry, as on
// /approvals. The close after a decision replaces it, so Back never reopens a
// panel for an approval that's gone (design.md, decision 3).
function OverviewPage() {
  const { data: me } = useMeQuery();
  const search = validateOverviewSearch(Route.useSearch());
  const navigate = Route.useNavigate();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="The Overview needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  return (
    <OverviewScreen
      selectedApproval={search.approval}
      onOpen={(approval) => navigate({ search: { approval }, resetScroll: false })}
      onClose={() => navigate({ search: {}, resetScroll: false })}
      onDecided={() => navigate({ search: {}, replace: true, resetScroll: false })}
    />
  );
}
