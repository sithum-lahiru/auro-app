import { createFileRoute, redirect } from "@tanstack/react-router";
import { DemoOverviewScreen } from "../features/demo-overview";
import { validateOverviewSearch } from "../features/overview";
import { OverviewSkeleton } from "../features/placeholders";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useMeQuery } from "../shared/hooks/use-me-query";
import { isDemo } from "../shared/services/demo/is-demo";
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

// The demo shows the page over its made-up records. The product keeps a stand-in,
// which loads nothing, until the page reads the API: OverviewScreen, in
// features/overview, does, in the old look. So this checks the role itself, as /rules does.
function OverviewPage() {
  const { data: me } = useMeQuery();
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
  if (!isDemo()) return <OverviewSkeleton />;
  return (
    <DemoOverviewScreen
      onOpenRecord={(record) => navigate({ to: "/decisions", search: { record } })}
    />
  );
}
