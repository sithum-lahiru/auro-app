// Runs the console for looking at /access, without Go, Docker or a sign-in:
//
//   yarn demo
//
// It answers only what the page's frame asks for, and only on this computer.
// Every other endpoint says 503, so the other screens show their error state.
// To see the page as someone else, open /api/demo/as/admin, approver or auditor.
import { createServer } from "node:http";
import { createServer as createVite } from "vite";

const people = {
  admin: { displayName: "Maya Chen", roles: ["admin"] },
  approver: { displayName: "Jordan Blake", roles: ["approver"] },
  auditor: { displayName: "Priya Nair", roles: ["auditor"] },
};
let me = people.admin;

const answers = {
  "/api/v1/me": () => me,
  "/api/v1/deployment": () => ({ organisationName: "Northwind Housing Agency" }),
  "/api/v1/approvals": () => ({ items: [] }),
};

const api = createServer((request, response) => {
  const { pathname } = new URL(request.url ?? "/", "http://127.0.0.1");
  const as = pathname.match(/^\/api\/demo\/as\/(\w+)$/)?.[1];
  if (as && Object.hasOwn(people, as)) {
    me = people[as];
    response.writeHead(303, { location: "/access" }).end();
    return;
  }
  const answer = request.method === "GET" ? answers[pathname] : undefined;
  response
    .writeHead(answer ? 200 : 503, {
      "content-type": answer ? "application/json" : "application/problem+json",
    })
    .end(JSON.stringify(answer ? answer() : { title: "Not in the demo", status: 503 }));
});

api.listen(8080, "127.0.0.1");
const vite = await createVite();
await vite.listen();
vite.printUrls();
