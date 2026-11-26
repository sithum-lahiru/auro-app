import { onlineManager, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { getDecisionsGetQueryKey, getGetSummaryQueryKey } from "../../../shared/api/client";
import {
  getApprovalsApproveMockHandler,
  getApprovalsDenyMockHandler,
  getApprovalsListMockHandler,
  getApprovalsListResponseMock,
  getGetMeMockHandler,
} from "../../../shared/api/mocks/index.msw";
import type { ApprovalDecision, Role } from "../../../shared/api/model";
import { createQueryClient } from "../../../shared/services/query-client";
import type { ApprovalStatus, ApprovalSummary } from "../services/approval-types";
import { ApprovalInboxSection } from "./ApprovalInboxSection";

// The Section reads the signed-in person's roles. An approver unless a test says otherwise.
function me(...roles: Role[]) {
  return getGetMeMockHandler({ displayName: "Jordan Blake", roles });
}

const server = setupServer(me("approver"));
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function renderSection(status?: ApprovalStatus, client = createQueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <ApprovalInboxSection status={status} />
    </QueryClientProvider>,
  );
}

function page(displayName: string, nextCursor?: string) {
  const items = getApprovalsListResponseMock()
    .items.slice(0, 1)
    .map((item) => ({ ...item, onBehalfOf: undefined, actor: { ...item.actor, displayName } }));
  return { items, nextCursor };
}

function problem(type: string, status: number, title: string) {
  return http.get("*/api/v1/approvals", () =>
    HttpResponse.json({ type, status, title }, { status }),
  );
}

// The console retries a 5xx with backoff; these tests want only the final state.
function noRetry() {
  const client = createQueryClient();
  client.setDefaultOptions({ queries: { retry: false } });
  return client;
}

describe("ApprovalInboxSection", () => {
  it.each([
    [undefined, "pending"],
    ["approved", "approved"],
  ] as const)("asks the API for status %s as %s", async (status, asked) => {
    const statuses: (string | null)[] = [];
    server.use(
      getApprovalsListMockHandler(({ request }) => {
        statuses.push(new URL(request.url).searchParams.get("status"));
        return page("Intake assistant");
      }),
    );
    renderSection(status);

    expect(await screen.findByText("Intake assistant")).toBeInTheDocument();
    expect(statuses).toEqual([asked]);
  });

  it("appends the next page below the first on Load more", async () => {
    server.use(
      getApprovalsListMockHandler(({ request }) =>
        new URL(request.url).searchParams.get("cursor") === "c2"
          ? page("Second page actor")
          : page("First page actor", "c2"),
      ),
    );
    renderSection();

    expect(await screen.findByText("First page actor")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(await screen.findByText("Second page actor")).toBeInTheDocument();
    expect(screen.getByText("First page actor")).toBeInTheDocument();
  });

  it("shows the denied state with the Problem's title, and no table", async () => {
    server.use(
      problem("no-role", 403, "The approvals list needs the admin, approver or auditor role."),
    );
    renderSection();

    expect(
      await screen.findByText("The approvals list needs the admin, approver or auditor role."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("grid")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("shows the error state with the Problem's title and a retry, and no status code", async () => {
    server.use(problem("internal", 500, "Something went wrong on our side."));
    renderSection(undefined, noRetry());

    expect(await screen.findByText("Something went wrong on our side.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(screen.queryByText(/500/)).not.toBeInTheDocument();
  });

  it("says nothing is waiting when the inbox is empty", async () => {
    server.use(getApprovalsListMockHandler({ items: [] }));
    renderSection();

    expect(await screen.findByText("No pending approvals")).toBeInTheDocument();
  });

  it("names the status when a filtered list is empty", async () => {
    server.use(getApprovalsListMockHandler({ items: [] }));
    renderSection("denied");

    expect(await screen.findByText("No denied approvals")).toBeInTheDocument();
  });
});

function pending(id: string, displayName: string): ApprovalSummary {
  const [base] = getApprovalsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return {
    ...base,
    id,
    status: "pending",
    actor: { id: `actor-${id}`, type: "agent", displayName },
    onBehalfOf: undefined,
    pendingDecisionId: undefined,
  };
}

// A pending list that drops each approval the API has decided, as the registry does.
function inbox(...rows: ApprovalSummary[]) {
  const decided = new Set<string>();
  const bodies: { choice: string; id: string; body: ApprovalDecision }[] = [];
  const decide =
    (choice: "approve" | "deny") =>
    async ({ params, request }: { params: { id: string }; request: Request }) => {
      const body = (await request.json()) as ApprovalDecision;
      bodies.push({ choice, id: params.id, body });
      decided.add(params.id);
      const row = rows.find((r) => r.id === params.id);
      if (!row) throw new Error(`no approval ${params.id}`);
      return { ...row, status: choice === "approve" ? ("approved" as const) : ("denied" as const) };
    };
  server.use(
    getApprovalsListMockHandler(() => ({ items: rows.filter((r) => !decided.has(r.id)) })),
    getApprovalsApproveMockHandler(decide("approve")),
    getApprovalsDenyMockHandler(decide("deny")),
  );
  return { bodies, decided };
}

function refuse(choice: "approve" | "deny", type: string, status: number, title: string) {
  return http.post(`*/api/v1/approvals/:id/${choice}`, () =>
    HttpResponse.json({ type, status, title }, { status }),
  );
}

function rowOf(name: string) {
  const row = screen.getByText(name).closest('[role="row"]');
  if (!(row instanceof HTMLElement)) throw new Error(`no row for ${name}`);
  return within(row);
}

describe("ApprovalInboxSection: deciding", () => {
  it.each([
    ["an approver", ["approver"]],
    ["an admin", ["admin"]],
  ] as const)("gives %s Approve and Deny on each pending row", async (_, roles) => {
    server.use(me(...roles));
    inbox(pending("a1", "Intake assistant"), pending("a2", "Repairs triage"));
    renderSection();

    await screen.findByText("Intake assistant");
    expect(await screen.findAllByRole("button", { name: "Approve" })).toHaveLength(2);
    expect(screen.getAllByRole("button", { name: "Deny" })).toHaveLength(2);
  });

  it("gives an auditor no buttons", async () => {
    server.use(me("auditor"));
    inbox(pending("a1", "Intake assistant"));
    renderSection();

    await screen.findByText("Intake assistant");
    expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
    expect(screen.queryByRole("columnheader", { name: "Actions" })).not.toBeInTheDocument();
  });

  it("gives no buttons on another status", async () => {
    server.use(getApprovalsListMockHandler({ items: [pending("a1", "Intake assistant")] }));
    renderSection("approved");

    await screen.findByText("Intake assistant");
    expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
  });

  it("approves with no note, closes the dialog, and drops the row", async () => {
    const user = userEvent.setup();
    const { bodies } = inbox(pending("a1", "Intake assistant"), pending("a2", "Repairs triage"));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await rowOf("Intake assistant").findByRole("button", { name: "Approve" }));
    const dialog = screen.getByRole("dialog", { name: "Approve this request?" });
    await user.click(within(dialog).getByRole("button", { name: "Approve" }));

    await waitFor(() => expect(screen.queryByText("Intake assistant")).not.toBeInTheDocument());
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(bodies).toEqual([{ choice: "approve", id: "a1", body: {} }]);
  });

  it("denies with the note", async () => {
    const user = userEvent.setup();
    const { bodies } = inbox(pending("a1", "Intake assistant"));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Deny" }));
    const dialog = screen.getByRole("dialog", { name: "Deny this request?" });
    await user.type(within(dialog).getByRole("textbox"), "Add the case number first.");
    await user.click(within(dialog).getByRole("button", { name: "Deny" }));

    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(bodies).toEqual([
      { choice: "deny", id: "a1", body: { note: "Add the case number first." } },
    ]);
  });

  it.each([
    ["not-an-approver", 403, "Only someone this approval asked can decide it."],
    ["already-decided", 409, "This approval has already been decided."],
    ["expired", 409, "This approval has expired."],
  ])("on %s, keeps the dialog and the note, and shows the title", async (type, code, title) => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    server.use(refuse("approve", type, code, title));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Approve" }));
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByRole("textbox"), "Checked with Sam.");
    await user.click(within(dialog).getByRole("button", { name: "Approve" }));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(title);
    expect(within(dialog).getByRole("textbox")).toHaveValue("Checked with Sam.");
  });

  it.each([
    ["already-decided", 409, "This approval has already been decided."],
    ["not-found", 404, "No approval has this ID."],
  ])(
    "refreshes the list on %s, so a row decided elsewhere leaves, and moves focus",
    async (type, code, title) => {
      const user = userEvent.setup();
      const { decided } = inbox(pending("a1", "Intake assistant"));
      server.use(
        http.post("*/api/v1/approvals/:id/approve", () => {
          decided.add("a1");
          return HttpResponse.json({ type, status: code, title }, { status: code });
        }),
      );
      renderSection();
      await screen.findByText("Intake assistant");

      await user.click(await screen.findByRole("button", { name: "Approve" }));
      const dialog = screen.getByRole("dialog");
      await user.click(within(dialog).getByRole("button", { name: "Approve" }));
      await within(dialog).findByRole("alert");
      await user.click(within(dialog).getByRole("button", { name: "Cancel" }));

      expect(await screen.findByText("No pending approvals")).toBeInTheDocument();
      await waitFor(() =>
        expect(screen.getByRole("heading", { name: "No pending approvals" })).toHaveFocus(),
      );
    },
  );

  it("refreshes the pending decision after a success", async () => {
    const user = userEvent.setup();
    inbox({ ...pending("a1", "Intake assistant"), pendingDecisionId: "d1" });
    const client = createQueryClient();
    const invalidate = vi.spyOn(client, "invalidateQueries");
    renderSection(undefined, client);
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Approve" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Approve" }));

    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(invalidate).toHaveBeenCalledWith({ queryKey: getDecisionsGetQueryKey("d1") });
  });

  it("refreshes the sidebar's waiting count after a decision", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    const client = createQueryClient();
    const invalidate = vi.spyOn(client, "invalidateQueries");
    renderSection(undefined, client);
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Deny" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Deny" }));

    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(invalidate).toHaveBeenCalledWith({ queryKey: getGetSummaryQueryKey() });
  });

  it("refreshes the waiting count on a 409 too, since the row was decided elsewhere", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    server.use(
      refuse("approve", "already-decided", 409, "This approval has already been decided."),
    );
    const client = createQueryClient();
    const invalidate = vi.spyOn(client, "invalidateQueries");
    renderSection(undefined, client);
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Approve" }));
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Approve" }));

    await within(dialog).findByRole("alert");
    expect(invalidate).toHaveBeenCalledWith({ queryKey: getGetSummaryQueryKey() });
  });

  it("keeps the dialog while a decision is in flight, then shows a refusal in it", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    const title = "Only someone this approval asked can decide it.";
    let release!: () => void;
    const opened = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.post("*/api/v1/approvals/:id/approve", async () => {
        await opened;
        return HttpResponse.json({ type: "not-an-approver", status: 403, title }, { status: 403 });
      }),
    );
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Approve" }));
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Approve" }));
    const cancel = within(dialog).getByRole("button", { name: "Cancel" });
    await waitFor(() => expect(cancel).toBeDisabled());
    await user.click(cancel);
    await user.keyboard("{Escape}");
    expect(screen.getByRole("dialog")).toBe(dialog);

    release();
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(title);
    expect(cancel).toBeEnabled();
  });

  it("fails a decision at once when offline, rather than locking the dialog", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    server.use(http.post("*/api/v1/approvals/:id/approve", () => HttpResponse.error()));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Approve" }));
    const dialog = screen.getByRole("dialog");
    onlineManager.setOnline(false);
    try {
      await user.click(within(dialog).getByRole("button", { name: "Approve" }));
      expect(await within(dialog).findByRole("alert")).toHaveTextContent(
        "The decision didn't go through. Try again.",
      );
      expect(within(dialog).getByRole("button", { name: "Cancel" })).toBeEnabled();
    } finally {
      onlineManager.setOnline(true);
    }
  });

  it("says the session ended on a 401, and keeps the note", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    server.use(refuse("deny", "no-session", 401, "Sign in first."));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Deny" }));
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByRole("textbox"), "Not yet.");
    await user.click(within(dialog).getByRole("button", { name: "Deny" }));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent("Your session ended");
    expect(within(dialog).getByRole("textbox")).toHaveValue("Not yet.");
  });

  it("clears the note when another row's dialog opens", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"), pending("a2", "Repairs triage"));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await rowOf("Intake assistant").findByRole("button", { name: "Deny" }));
    await user.type(within(screen.getByRole("dialog")).getByRole("textbox"), "Not yet.");
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }));
    await user.click(rowOf("Repairs triage").getByRole("button", { name: "Deny" }));

    expect(within(screen.getByRole("dialog")).getByRole("textbox")).toHaveValue("");
  });

  it("keeps the note when the same row's choice reopens after Cancel", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Deny" }));
    await user.type(within(screen.getByRole("dialog")).getByRole("textbox"), "Not yet.");
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: "Deny" }));

    expect(within(screen.getByRole("dialog")).getByRole("textbox")).toHaveValue("Not yet.");
  });

  it("clears the note when the same row's other choice opens", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await screen.findByRole("button", { name: "Deny" }));
    await user.type(within(screen.getByRole("dialog")).getByRole("textbox"), "Not yet.");
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: "Approve" }));

    expect(within(screen.getByRole("dialog")).getByRole("textbox")).toHaveValue("");
  });

  it("moves focus to the next row's Approve after a success, then to the empty state", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"), pending("a2", "Repairs triage"));
    renderSection();
    await screen.findByText("Intake assistant");

    await user.click(await rowOf("Intake assistant").findByRole("button", { name: "Approve" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Approve" }));
    await waitFor(() =>
      expect(rowOf("Repairs triage").getByRole("button", { name: "Approve" })).toHaveFocus(),
    );

    await user.keyboard("{Enter}");
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Approve" }));
    await waitFor(() =>
      expect(screen.getByRole("heading", { name: "No pending approvals" })).toHaveFocus(),
    );
  });
});
