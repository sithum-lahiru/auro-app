import { createFileRoute, redirect } from "@tanstack/react-router";
import { AccessScreen, validateAccessSearch } from "../features/access";
import { droppedSearchParams } from "../shared/utils/search-params";

// A bad value falls back to the default and leaves the URL, as on /decisions.
export const Route = createFileRoute("/access")({
  validateSearch: validateAccessSearch,
  beforeLoad: ({ location }) => {
    const valid = validateAccessSearch(location.search);
    if (droppedSearchParams(location.search, valid)) {
      throw redirect({ to: "/access", search: valid, replace: true });
    }
  },
  component: AccessPage,
});

// A tab or filter change replaces the history entry. Opening or closing an item
// adds one, and keeps the scroll position, so the open row stays in view.
function AccessPage() {
  const search = validateAccessSearch(Route.useSearch());
  const navigate = Route.useNavigate();
  return (
    <AccessScreen
      search={search}
      onFilter={(next) =>
        navigate({ search: validateAccessSearch(next), replace: true, resetScroll: false })
      }
      onOpen={(open) => navigate({ search: { ...search, open }, resetScroll: false })}
    />
  );
}
