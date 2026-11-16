import { createFileRoute, redirect } from "@tanstack/react-router";
import { ApprovalsScreen, validateApprovalsSearch } from "../features/approvals";
import { droppedSearchParams } from "../shared/utils/search-params";

// A bad status, or pending spelled out, leaves the URL, as on /decisions: the
// router merges validated params over the raw ones, so beforeLoad validates the
// raw params itself to see what was dropped.
export const Route = createFileRoute("/approvals")({
  validateSearch: validateApprovalsSearch,
  beforeLoad: ({ location }) => {
    const valid = validateApprovalsSearch(location.search);
    if (droppedSearchParams(location.search, valid)) {
      throw redirect({ to: "/approvals", search: valid, replace: true });
    }
  },
  component: ApprovalsPage,
});

// A status change replaces the history entry, as a filter does on /decisions.
function ApprovalsPage() {
  const search = validateApprovalsSearch(Route.useSearch());
  const navigate = Route.useNavigate();
  return (
    <ApprovalsScreen
      search={search}
      onStatusChange={(status) =>
        navigate({ search: validateApprovalsSearch({ status }), replace: true })
      }
    />
  );
}
