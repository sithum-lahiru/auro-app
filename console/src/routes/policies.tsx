import { createFileRoute, redirect } from "@tanstack/react-router";
import { PolicyScreen, type PolicySearch, validatePolicySearch } from "../features/demo-policies";
import { PoliciesScreen, validatePoliciesSearch } from "../features/policies";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { useMeQuery } from "../shared/hooks/use-me-query";
import { isDemo } from "../shared/services/demo/is-demo";
import { droppedSearchParams } from "../shared/utils/search-params";

type Search = ReturnType<typeof validatePoliciesSearch> | PolicySearch;

/** The demo's page writes policies, so it has filters the API's page doesn't. */
const validate = (raw: Record<string, unknown>): Search =>
  isDemo() ? validatePolicySearch(raw) : validatePoliciesSearch(raw);

// A bad `?policy=` is dropped with a replace before any request, as on
// /decisions: the generated client puts the key into the path unencoded
// (design.md, decision 3).
export const Route = createFileRoute("/policies")({
  validateSearch: validate,
  beforeLoad: ({ location }) => {
    const valid = validate(location.search);
    if (droppedSearchParams(location.search, valid)) {
      throw redirect({ to: "/policies", search: valid, replace: true });
    }
  },
  component: PoliciesPage,
});

// Every Section here needs admin or auditor, so without either the screen
// shows one denied state and mounts none, rather than failing requests. The
// API still refuses; this only hides (ADR-017).
// A tab or filter change replaces the history entry. Opening or closing a policy
// adds one, and keeps the scroll position, so the open row stays in view. Validating again keeps a dropped
// value, which the router merges back into useSearch, away from the screen.
function PoliciesPage() {
  const raw = Route.useSearch();
  const navigate = Route.useNavigate();
  const { data: me } = useMeQuery();
  const canRead = me?.roles.some((role) => role === "admin" || role === "auditor");
  if (!canRead) {
    return (
      <EmptyState
        title="Policies needs the admin or auditor role."
        description="Your role doesn't include it. Ask an administrator if you need it."
      />
    );
  }
  if (isDemo()) {
    return (
      <PolicyScreen
        search={validatePolicySearch(raw)}
        onFilter={(next) =>
          navigate({ search: validatePolicySearch(next), replace: true, resetScroll: false })
        }
        // The builder is a page of its own, so it starts at the top.
        onOpen={(next) =>
          navigate({
            search: validatePolicySearch(next),
            resetScroll: Boolean(next.build ?? validatePolicySearch(raw).build),
          })
        }
      />
    );
  }
  const search = validatePoliciesSearch(raw);
  return (
    <PoliciesScreen
      search={search}
      onFilter={(next) =>
        navigate({ search: validatePoliciesSearch(next), replace: true, resetScroll: false })
      }
      onOpen={(policy) => navigate({ search: { ...search, policy }, resetScroll: false })}
    />
  );
}
