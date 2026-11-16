import { createFileRoute, redirect } from "@tanstack/react-router";
import { landingPath } from "../features/session";
import { meQueryOptions } from "../shared/hooks/use-me-query";

// `/` has no screen of its own. The root route has already loaded the
// signed-in person, so this reads them from the cache.
export const Route = createFileRoute("/")({
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.ensureQueryData(meQueryOptions());
    throw redirect({ href: landingPath(me.data.roles), replace: true });
  },
});
