import { QueryCache, QueryClient } from "@tanstack/react-query";
import { signIn } from "./sign-in";

/** The HTTP status the generated client puts on what it throws, if any. */
function statusOf(error: unknown): number | undefined {
  if (typeof error === "object" && error !== null && "status" in error) {
    return typeof error.status === "number" ? error.status : undefined;
  }
  return undefined;
}

/** Whether a request failed because the session ended: the API answered 401. */
export function isSessionEnded(error: unknown) {
  return statusOf(error) === 401;
}

/**
 * The console's one QueryClient. A query that answers 401 sends the browser to
 * sign in and back. A mutation's 401 is left to its Section, which keeps what
 * the person typed and says the session ended. A 4xx is the API's answer, so
 * nothing retries it.
 */
export function createQueryClient() {
  return new QueryClient({
    queryCache: new QueryCache({
      onError: (error) => {
        if (isSessionEnded(error)) {
          signIn();
        }
      },
    }),
    defaultOptions: {
      queries: {
        retry: (failures, error) => {
          const status = statusOf(error);
          return !(status !== undefined && status >= 400 && status < 500) && failures < 3;
        },
      },
    },
  });
}
