// Runs the console without Go, Docker or a sign-in, to look at Overview,
// Access Control, Policies and Inventory with made-up data:
//
//   yarn demo
//
// It answers only on this computer, from demo-data.mjs. An endpoint the demo
// doesn't have says 503, so its screen shows the error state. To see a page as
// someone else, open /api/demo/as/admin, approver or auditor.
import { createServer } from "node:http";
import { createServer as createVite } from "vite";
import { answer } from "./demo-data.mjs";

const people = {
  admin: { displayName: "Megan Carter", roles: ["admin"] },
  approver: { displayName: "Jordan Blake", roles: ["approver"] },
  auditor: { displayName: "Paige Nelson", roles: ["auditor"] },
};
let me = people.admin;

const api = createServer((request, response) => {
  const { pathname, searchParams } = new URL(request.url ?? "/", "http://127.0.0.1");
  const as = pathname.match(/^\/api\/demo\/as\/(\w+)$/)?.[1];
  if (as && Object.hasOwn(people, as)) {
    me = people[as];
    response.writeHead(303, { location: "/access" }).end();
    return;
  }
  // Nobody signs in here, so logging out goes back to the start.
  if (pathname === "/auth/logout") {
    response.writeHead(303, { location: "/overview" }).end();
    return;
  }
  const { status, body } = answer(request.method, pathname, searchParams, me) ?? {
    status: 503,
    body: { title: "Not in the demo", status: 503 },
  };
  response
    .writeHead(status, {
      "content-type": status < 400 ? "application/json" : "application/problem+json",
    })
    .end(JSON.stringify(body));
});

api.listen(8080, "127.0.0.1");
// The console offers Add on a library policy only here (policies/services/demo-add.ts).
const vite = await createVite({ define: { "import.meta.env.VITE_DEMO": '"true"' } });
await vite.listen();
vite.printUrls();
