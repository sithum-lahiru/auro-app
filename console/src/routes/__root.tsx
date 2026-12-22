import type { QueryClient } from "@tanstack/react-query";
import {
  createRootRouteWithContext,
  type ErrorComponentProps,
  Outlet,
  useRouter,
  useRouterState,
} from "@tanstack/react-router";
import { useWaitingForMe } from "../features/access";
import { SessionFrame } from "../features/session";
import { EmptyState } from "../shared/components/layout/EmptyState";
import { Button, RouterBridge } from "../shared/components/ui";
import { meQueryOptions } from "../shared/hooks/use-me-query";
import { isSessionEnded } from "../shared/services/query-client";

// Every screen needs the signed-in person, so nothing renders until /api/v1/me
// answers. A cached answer is used at once and checked again in the
// background, so navigating notices an ended session without waiting for it.
export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  beforeLoad: async ({ context }) => {
    await context.queryClient.ensureQueryData({ ...meQueryOptions(), revalidateIfStale: true });
  },
  component: RootPage,
  errorComponent: RootError,
});

// Links navigate through TanStack Router, not by reloading the page. This file
// is a Page, the only layer that may use the router (ADR-017).
function RootPage() {
  const router = useRouter();
  const currentPath = useRouterState({ select: (state) => state.location.pathname });
  const waiting = useWaitingForMe();
  return (
    <RouterBridge
      navigate={(href) => router.navigate({ to: href })}
      useHref={(href) => router.buildLocation({ to: href }).href}
    >
      <SessionFrame currentPath={currentPath} waiting={waiting}>
        <Outlet />
      </SessionFrame>
    </RouterBridge>
  );
}

function RootError(props: ErrorComponentProps) {
  const router = useRouter();
  if (isSessionEnded(props.error)) {
    return null; // the QueryClient is already sending the browser to sign in
  }
  return (
    <main className="px-6 py-8">
      <EmptyState
        title="Auro couldn't load"
        description="It didn't get an answer about who you are. Try again in a minute."
        action={<Button onPress={() => router.invalidate()}>Try again</Button>}
      />
    </main>
  );
}
