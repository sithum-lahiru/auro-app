import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from "vitest";
import {
  getAgentsListResponseMock,
  getMcpServersListResponseMock,
} from "../../../shared/api/mocks/index.msw";
import { createQueryClient } from "../../../shared/services/query-client";
import { RegistrySection } from "./RegistrySection";

/** One registered agent named `name`, from the generated mock. */
function agent(name: string) {
  const [base] = getAgentsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return { ...base, id: crypto.randomUUID(), type: "agent" as const, displayName: name };
}

/** One server named `name` with `toolCount` tools, from the generated mock. */
function server(name: string, toolCount: number) {
  const [base] = getMcpServersListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return { ...base, id: crypto.randomUUID(), displayName: name, toolCount, owner: undefined };
}

const asked: URLSearchParams[] = [];
const askedServers: URLSearchParams[] = [];
const api = setupServer();
beforeAll(() => api.listen({ onUnhandledRequest: "error" }));
beforeEach(() => answerServers(() => HttpResponse.json({ items: [server("Case system", 3)] })));
afterEach(() => {
  api.resetHandlers();
  asked.length = 0;
  askedServers.length = 0;
});
afterAll(() => api.close());

function answerAgents(resolve: (params: URLSearchParams) => Response) {
  api.use(
    http.get("*/api/v1/agents", ({ request }) => {
      const params = new URL(request.url).searchParams;
      asked.push(params);
      return resolve(params);
    }),
  );
}

function answerServers(resolve: (params: URLSearchParams) => Response) {
  api.use(
    http.get("*/api/v1/mcp-servers", ({ request }) => {
      const params = new URL(request.url).searchParams;
      askedServers.push(params);
      return resolve(params);
    }),
  );
}

function renderSection() {
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  render(
    <QueryClientProvider client={client}>
      <RegistrySection />
    </QueryClientProvider>,
  );
}

const problem = (status: number, title: string) =>
  HttpResponse.json({ type: "x", status, title }, { status });

describe("RegistrySection", () => {
  // "the agents"
  it("asks for the declared and seeded agents only", async () => {
    answerAgents(() => HttpResponse.json({ items: [agent("Intake assistant")] }));
    renderSection();

    expect(await screen.findByText("Intake assistant")).toBeInTheDocument();
    expect(asked[0]?.getAll("source")).toEqual(["declared", "seeded"]);
  });

  // "more than a page"
  it("asks again with the cursor and the same source, and focuses the first new agent", async () => {
    const user = userEvent.setup();
    answerAgents((params) =>
      params.get("cursor") === "c2"
        ? HttpResponse.json({ items: [agent("Repairs triage")] })
        : HttpResponse.json({ items: [agent("Intake assistant")], nextCursor: "c2" }),
    );
    renderSection();

    await user.click(await screen.findByRole("button", { name: "Load more" }));

    const added = (await screen.findByText("Repairs triage")).closest('[role="row"]');
    const caseSystem = screen.getByText("Case system").closest('[role="row"]');
    if (!added || !caseSystem) throw new Error("missing rows");
    // The new agent joins the Agents group, above the MCP servers group.
    expect(
      added.compareDocumentPosition(caseSystem) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(asked[1]?.get("cursor")).toBe("c2");
    expect(asked[1]?.getAll("source")).toEqual(["declared", "seeded"]);
    await waitFor(() =>
      expect(screen.getByText("Repairs triage").closest('[role="row"]')).toHaveFocus(),
    );
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  // "an empty registry"
  it("shows each group's empty row, and no error", async () => {
    answerAgents(() => HttpResponse.json({ items: [] }));
    answerServers(() => HttpResponse.json({ items: [] }));
    renderSection();

    expect(await screen.findByText("No agents registered yet")).toBeInTheDocument();
    expect(await screen.findByText("No MCP servers registered yet")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  // "not served yet"
  it("shows the Problem's title with Try again in the Agents group on 503, and the servers still", async () => {
    answerAgents(() => problem(503, "This list isn't served yet."));
    renderSection();

    expect(await screen.findByText("This list isn't served yet.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(await screen.findByText("Case system")).toBeInTheDocument();
  });

  // "the MCP servers"
  it("lists the MCP servers below the agents", async () => {
    answerAgents(() => HttpResponse.json({ items: [agent("Intake assistant")] }));
    renderSection();

    const caseSystem = (await screen.findByText("Case system")).closest('[role="row"]');
    const intake = (await screen.findByText("Intake assistant")).closest('[role="row"]');
    if (!caseSystem || !intake) throw new Error("missing rows");
    expect(
      intake.compareDocumentPosition(caseSystem) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(caseSystem).toHaveTextContent("MCP server");
  });

  it("asks for the next page of servers with the cursor, and focuses the first new server", async () => {
    const user = userEvent.setup();
    answerAgents(() => HttpResponse.json({ items: [agent("Intake assistant")] }));
    answerServers((params) =>
      params.get("cursor") === "s2"
        ? HttpResponse.json({ items: [server("Housing register", 2)] })
        : HttpResponse.json({ items: [server("Case system", 3)], nextCursor: "s2" }),
    );
    renderSection();

    await user.click(await screen.findByRole("button", { name: "Load more" }));

    const added = (await screen.findByText("Housing register")).closest('[role="row"]');
    const caseSystem = screen.getByText("Case system").closest('[role="row"]');
    if (!added || !caseSystem) throw new Error("missing rows");
    expect(
      caseSystem.compareDocumentPosition(added) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(askedServers[1]?.get("cursor")).toBe("s2");
    expect(asked).toHaveLength(1);
    await waitFor(() =>
      expect(screen.getByText("Housing register").closest('[role="row"]')).toHaveFocus(),
    );
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("shows the denied state with the Problem's title, and no Try again, on 403", async () => {
    answerAgents(() => problem(403, "Agents needs the admin or auditor role."));
    renderSection();

    expect(await screen.findByText("Agents needs the admin or auditor role.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });
});
