import { createFileRoute, redirect } from "@tanstack/react-router";
import { InventoryScreen, validateInventorySearch } from "../features/inventory";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useAccessQuery } from "../shared/hooks/use-access-query";
import { useMeQuery } from "../shared/hooks/use-me-query";
import { droppedSearchParams } from "../shared/utils/search-params";

// A bad value falls back to the default and leaves the URL, as on /access.
export const Route = createFileRoute("/agents")({
  validateSearch: validateInventorySearch,
  beforeLoad: ({ location }) => {
    const valid = validateInventorySearch(location.search);
    if (droppedSearchParams(location.search, valid)) {
      throw redirect({ to: "/agents", search: valid, replace: true });
    }
  },
  component: InventoryPage,
});

// Inventory needs admin or auditor, so without either the page shows one denied
// state. A tab or filter change replaces the history entry. Opening or closing an
// item adds one, and keeps the scroll position, so the open row stays in view.
function InventoryPage() {
  const { data: me } = useMeQuery();
  const { data: access } = useAccessQuery();
  const search = validateInventorySearch(Route.useSearch());
  const navigate = Route.useNavigate();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="Inventory needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  return (
    <InventoryScreen
      search={search}
      onFilter={(next) =>
        navigate({ search: validateInventorySearch(next), replace: true, resetScroll: false })
      }
      onOpen={(open) => navigate({ search: { ...search, open }, resetScroll: false })}
      onOpenAccess={(open) => {
        // On the list it's in, so closing the panel there leaves its row in view.
        const status = access?.items.find((item) => item.id === open)?.status;
        navigate({
          to: "/access",
          search: { status: status === "new" ? undefined : status, open },
        });
      }}
    />
  );
}
