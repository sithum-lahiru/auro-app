import { createFileRoute, redirect } from "@tanstack/react-router";
import { DecisionsScreen, validateDecisionsSearch } from "../features/decisions";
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

// A filter change replaces the history entry; opening or closing a decision adds
// one, and keeps the scroll position, so the open row stays in view.
// The router merges validated params over the raw ones, so a dropped value is
// still in useSearch; validating again keeps it away from the screen.
function DecisionsPage() {
  const search = validateDecisionsSearch(Route.useSearch());
  const navigate = Route.useNavigate();
  return (
    <DecisionsScreen
      search={search}
      onFilterChange={(filter) =>
        navigate({ search: { ...filter, decision: search.decision }, replace: true })
      }
      onOpen={(decision) =>
        navigate({ search: (prev) => ({ ...prev, decision }), resetScroll: false })
      }
      onClose={() =>
        navigate({ search: (prev) => ({ ...prev, decision: undefined }), resetScroll: false })
      }
    />
  );
}
