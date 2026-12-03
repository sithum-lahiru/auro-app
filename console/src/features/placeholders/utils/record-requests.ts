import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll } from "vitest";

// Starts a server with no handlers and returns every path requested through
// it. An unhandled request only fails its fetch, not the test, so a "no
// request" test reads this list instead.
export function recordRequests(): string[] {
  const requested: string[] = [];
  const server = setupServer();
  server.events.on("request:start", ({ request }) => {
    requested.push(new URL(request.url).pathname);
  });
  beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
  afterEach(() => {
    requested.length = 0;
  });
  afterAll(() => server.close());
  return requested;
}
