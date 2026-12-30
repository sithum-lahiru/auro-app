import { createFileRoute, redirect } from "@tanstack/react-router";
import { PacksScreen, type PacksSearch, validatePacksSearch } from "../features/demo-evidence";
import { SkeletonScreen } from "../features/placeholders";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useMeQuery } from "../shared/hooks/use-me-query";
import { isDemo } from "../shared/services/demo/is-demo";
import { droppedSearchParams } from "../shared/utils/search-params";

/** Only the demo opens a pack, so the product's page has no filters. */
const validate = (raw: Record<string, unknown>): PacksSearch =>
  isDemo() ? validatePacksSearch(raw) : {};

export const Route = createFileRoute("/evidence")({
  validateSearch: validate,
  beforeLoad: ({ location }) => {
    const valid = validate(location.search);
    if (droppedSearchParams(location.search, valid)) {
      throw redirect({ to: "/evidence", search: valid, replace: true });
    }
  },
  component: EvidencePage,
});

// The demo shows the page over its made-up packs. The product keeps a stand-in,
// which loads nothing, until the page reads the API: EvidenceScreen, in
// features/evidence, does, in the old look. So this checks the role itself, as /rules does.
function EvidencePage() {
  const { data: me } = useMeQuery();
  const search = validate(Route.useSearch());
  const navigate = Route.useNavigate();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="Evidence needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  if (!isDemo()) {
    return <SkeletonScreen title="Evidence" columns={["Pack", "Period", "Status", "Download"]} />;
  }
  return (
    <PacksScreen
      search={search}
      // Opening a pack adds a history entry, so Back returns to the list. Its tabs,
      // its search and the form for a new one replace it.
      onChange={(next) => {
        const isSame = next.pack === search.pack;
        navigate({ search: validate(next), replace: isSame, resetScroll: !isSame });
      }}
    />
  );
}
