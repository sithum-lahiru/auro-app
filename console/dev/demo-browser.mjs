// The demo without a server, for `yarn demo:build`: it answers the console's API
// requests in the browser, from demo-data.mjs. vite.demo.config.ts loads it ahead
// of the console. The product's own build never includes it.
import { answer } from "./demo-data.mjs";

const me = { displayName: "Megan Carter", roles: ["admin"] };
const send = window.fetch.bind(window);

window.fetch = async (input, init) => {
  const request = new Request(input, init);
  const { origin, pathname, searchParams } = new URL(request.url);
  if (origin !== window.location.origin || !pathname.startsWith("/api/")) {
    return send(input, init);
  }
  const { status, body } = answer(request.method, pathname, searchParams, me) ?? {
    status: 503,
    body: { title: "Not in the demo", status: 503 },
  };
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": status < 400 ? "application/json" : "application/problem+json" },
  });
};

// Nobody signs in here, so logging out goes back to the start.
document.addEventListener("submit", (event) => {
  if (new URL(event.target.action).pathname !== "/auth/logout") return;
  event.preventDefault();
  window.location.assign("/overview");
});
