import { createFileRoute, redirect } from "@tanstack/react-router";
import { ApprovalsScreen, validateApprovalsSearch } from "../features/approvals";
import { droppedSearchParams } from "../shared/utils/search-params";

// A bad tab, Waiting spelled out, or an old status leaves the URL, as on /decisions: the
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

// A tab change replaces the history entry, as a filter does on /decisions,
// and drops the open approval, which the new tab may not have. Opening or
// closing an approval adds an entry, and keeps the scroll position, so the open
// row stays in view and Back reopens what was closed. The close after a
// decision replaces its entry instead: the kept copy goes with the selection,
// so Back would reopen a panel saying the approval isn't in this list.
function ApprovalsPage() {
  const search = validateApprovalsSearch(Route.useSearch());
  const navigate = Route.useNavigate();
  return (
    <ApprovalsScreen
      search={search}
      onTabChange={(tab) => navigate({ search: validateApprovalsSearch({ tab }), replace: true })}
      onOpen={(approval) =>
        navigate({ search: (prev) => ({ ...prev, approval }), resetScroll: false })
      }
      onClose={() =>
        navigate({ search: (prev) => ({ ...prev, approval: undefined }), resetScroll: false })
      }
      onDecided={() =>
        navigate({
          search: (prev) => ({ ...prev, approval: undefined }),
          replace: true,
          resetScroll: false,
        })
      }
    />
  );
}
