import { createFileRoute, redirect } from "@tanstack/react-router";
import { type DecisionsSearch, validateDecisionsSearch } from "../features/decisions";
import { TrailScreen, type TrailSearch, validateTrailSearch } from "../features/demo-trail";
import { SkeletonScreen } from "../features/placeholders";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useMeQuery } from "../shared/hooks/use-me-query";
import { isDemo } from "../shared/services/demo/is-demo";
import { droppedSearchParams } from "../shared/utils/search-params";

/** The demo's filters, or the ones the API has. */
const validate = (raw: Record<string, unknown>): TrailSearch | DecisionsSearch =>
  isDemo() ? validateTrailSearch(raw) : validateDecisionsSearch(raw);

// A bad value falls back to the default, and the URL loses it, so a shared
// link never carries a filter the screen isn't showing (ADR-017). The router
// merges validated params over the raw ones, so beforeLoad validates the raw
// params itself to see what was dropped.
export const Route = createFileRoute("/decisions")({
  validateSearch: validate,
  beforeLoad: ({ location }) => {
    const valid = validate(location.search);
    if (droppedSearchParams(location.search, valid)) {
      throw redirect({ to: "/decisions", search: valid, replace: true });
    }
  },
  component: DecisionsPage,
});

// The demo shows the page over its made-up records. The product keeps a stand-in,
// which loads nothing, until the page reads the API: DecisionsScreen, in
// features/decisions, does, in the old look. The URL already takes its filters, so
// shared links keep working. So this checks the role itself, as /rules does.
function DecisionsPage() {
  const { data: me } = useMeQuery();
  const search = validateTrailSearch(Route.useSearch());
  const navigate = Route.useNavigate();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="Audit Trail needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  if (!isDemo()) {
    return (
      <SkeletonScreen
        title="Audit Trail"
        columns={["Time", "Who", "Did what", "Entry point", "Rule", "Result"]}
      />
    );
  }
  // A tab or filter change replaces the history entry. Opening or closing a record
  // adds one, and keeps the scroll position, so the open row stays in view.
  return (
    <TrailScreen
      search={search}
      onFilter={(next) =>
        navigate({ search: validateTrailSearch(next), replace: true, resetScroll: false })
      }
      onOpen={(record) => navigate({ search: { ...search, record }, resetScroll: false })}
    />
  );
}
