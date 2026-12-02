import { QueryClientProvider } from "@tanstack/react-query";
import { createRouter, RouterProvider } from "@tanstack/react-router";
import { routeTree } from "./generated/routeTree.gen";
import { createQueryClient, refetchOnResume } from "./shared/services/query-client";

// Server data lives in Query and view state in the URL (ADR-017); there is no
// global client store to set up here. The router gets the QueryClient in its
// context, so a route can make sure of data before it renders.
const queryClient = createQueryClient();
refetchOnResume(queryClient);

const router = createRouter({ routeTree, defaultPreload: "intent", context: { queryClient } });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  );
}
