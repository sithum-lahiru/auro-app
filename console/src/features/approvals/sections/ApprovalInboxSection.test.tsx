import { onlineManager, type QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { useState } from "react";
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
import { meQueryOptions } from "../../../shared/hooks/use-me-query";
import type { ApprovalSummary } from "../../../shared/services/approval-types";
import { createQueryClient } from "../../../shared/services/query-client";
import type { ApprovalTab } from "../utils/search-params";
import { ApprovalInboxSection } from "./ApprovalInboxSection";

// The panel reads the signed-in person's roles. An approver unless a test says otherwise.
function me(...roles: Role[]) {
  return getGetMeMockHandler({ displayName: "Jordan Blake", roles });
}

const server = setupServer(me("approver"));
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

/** Loads the signed-in person first, as the root route does before any screen renders. */
async function signIn(client: QueryClient) {
  await client.prefetchQuery(meQueryOptions());
}

async function renderSection(
  tab?: ApprovalTab,
  client = createQueryClient(),
  panel: { selectedId?: string; onClose?: () => void } = {},
) {
  await signIn(client);
  render(
    <QueryClientProvider client={client}>
      <ApprovalInboxSection
        tab={tab}
        selectedId={panel.selectedId}
        onOpen={() => {}}
        onClose={panel.onClose ?? (() => {})}
        onDecided={() => {}}
      />
    </QueryClientProvider>,
  );
}

/**
 * The Section under a host that keeps the open approval, as the route does with
 * the URL, so opening, closing and deciding change what's open.
 */
function Hosted({ tab, initial }: { tab?: ApprovalTab; initial?: string }) {
  const [selectedId, setSelectedId] = useState(initial);
  return (
    <ApprovalInboxSection
      tab={tab}
      selectedId={selectedId}
      onOpen={setSelectedId}
      onClose={() => setSelectedId(undefined)}
      onDecided={() => setSelectedId(undefined)}
    />
  );
}

async function renderHosted(tab?: ApprovalTab, initial?: string, client = createQueryClient()) {
  await signIn(client);
  render(
    <QueryClientProvider client={client}>
      <Hosted tab={tab} initial={initial} />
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
  // What each tab asks for: "the Decided tab" and "the All tab", and Waiting
  // at the page size the Waiting count reads.
  it.each([
    [undefined, [], "200"],
    ["waiting", [], "200"],
    ["decided", ["approved", "denied", "expired", "cancelled"], null],
    ["all", ["pending", "approved", "denied", "expired", "cancelled"], null],
  ] as const)("asks the API for the %s tab with statuses %j", async (tab, statuses, limit) => {
    const asked: URLSearchParams[] = [];
    server.use(
      getApprovalsListMockHandler(({ request }) => {
        asked.push(new URL(request.url).searchParams);
        return page("Intake assistant");
      }),
    );
    await renderSection(tab);

    expect(await screen.findByText("Intake assistant")).toBeInTheDocument();
    expect(asked).toHaveLength(1);
    expect(asked[0]?.getAll("statuses")).toEqual(statuses);
    expect(asked[0]?.has("status")).toBe(false);
    expect(asked[0]?.get("limit")).toBe(limit);
  });

  it("appends the next page below the first on Load more", async () => {
    server.use(
      getApprovalsListMockHandler(({ request }) =>
        new URL(request.url).searchParams.get("cursor") === "c2"
          ? page("Second page actor")
          : page("First page actor", "c2"),
      ),
    );
    await renderSection();

    expect(await screen.findByText("First page actor")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(await screen.findByText("Second page actor")).toBeInTheDocument();
    expect(screen.getByText("First page actor")).toBeInTheDocument();
  });

  it("shows the denied state with the Problem's title, and no table", async () => {
    server.use(
      problem("no-role", 403, "The approvals list needs the admin, approver or auditor role."),
    );
    await renderSection();

    expect(
      await screen.findByText("The approvals list needs the admin, approver or auditor role."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("grid")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
  });

  it("shows the error state with the Problem's title and a retry, and no status code", async () => {
    server.use(problem("internal", 500, "Something went wrong on our side."));
    await renderSection(undefined, noRetry());

    expect(await screen.findByText("Something went wrong on our side.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(screen.queryByText(/500/)).not.toBeInTheDocument();
  });

  // "an empty tab", and Waiting's own empty state.
  it.each([
    ["waiting", "No pending approvals", "Nothing is waiting for an approver."],
    [
      "decided",
      "No decided approvals",
      "None has been approved, denied, expired or cancelled yet.",
    ],
    ["all", "No approvals", "Nothing has asked for approval yet."],
  ] as const)("says the %s tab is empty in its own words", async (tab, title, description) => {
    server.use(getApprovalsListMockHandler({ items: [] }));
    await renderSection(tab);

    expect(await screen.findByRole("heading", { name: title })).toBeInTheDocument();
    expect(screen.getByText(description)).toBeInTheDocument();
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
    // In the viewer's pool, an hour before it expires, so the panel offers the buttons.
    expiresAt: new Date(Date.now() + 60 * 60_000).toISOString(),
    canDecide: true,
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

// The dialog's tests that its panel versions in ApprovalPanel.test.tsx don't
// cover: what a decision refreshes, the panel while one is in flight, offline,
// and the note per approval. Each decides through the panel (task 4.1).
describe("ApprovalInboxSection: deciding in the panel", () => {
  const panel = () => screen.findByRole("region");

  it("refreshes the pending decision after a success", async () => {
    const user = userEvent.setup();
    inbox({ ...pending("a1", "Intake assistant"), pendingDecisionId: "d1" });
    const client = createQueryClient();
    const invalidate = vi.spyOn(client, "invalidateQueries");
    await renderHosted(undefined, "a1", client);

    await user.click(within(await panel()).getByRole("button", { name: "Approve" }));

    await waitFor(() => expect(screen.queryByRole("region")).not.toBeInTheDocument());
    expect(invalidate).toHaveBeenCalledWith({ queryKey: getDecisionsGetQueryKey("d1") });
  });

  // AURO-38's "the count after a decision", now deciding through the panel.
  it("refreshes the sidebar's waiting count after a decision", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    const client = createQueryClient();
    const invalidate = vi.spyOn(client, "invalidateQueries");
    await renderHosted(undefined, "a1", client);

    await user.click(within(await panel()).getByRole("button", { name: "Deny with reason" }));

    await waitFor(() => expect(screen.queryByRole("region")).not.toBeInTheDocument());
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
    await renderHosted(undefined, "a1", client);

    const open = await panel();
    await user.click(within(open).getByRole("button", { name: "Approve" }));

    await within(open).findByRole("alert");
    expect(invalidate).toHaveBeenCalledWith({ queryKey: getGetSummaryQueryKey() });
  });

  it.each([
    ["already-decided", 409, "This approval has already been decided."],
    ["not-found", 404, "No approval has this ID."],
  ])(
    "after %s, the list drops the row, and Close moves focus as after a decision",
    async (type, code, title) => {
      const user = userEvent.setup();
      const { decided } = inbox(pending("a1", "Intake assistant"));
      server.use(
        http.post("*/api/v1/approvals/:id/approve", () => {
          decided.add("a1");
          return HttpResponse.json({ type, status: code, title }, { status: code });
        }),
      );
      await renderHosted(undefined, "a1");

      const open = await panel();
      await user.click(within(open).getByRole("button", { name: "Approve" }));
      expect(await within(open).findByRole("alert")).toHaveTextContent(title);
      expect(await screen.findByText("No pending approvals")).toBeInTheDocument();
      await user.click(within(open).getByRole("button", { name: "Close" }));

      await waitFor(() =>
        expect(screen.getByRole("heading", { name: "No pending approvals" })).toHaveFocus(),
      );
      expect(screen.queryByRole("region")).not.toBeInTheDocument();
    },
  );

  it("holds the panel while a decision is in flight, then shows a refusal in it", async () => {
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
    await renderHosted(undefined, "a1");

    const open = await panel();
    const approve = within(open).getByRole("button", { name: "Approve" });
    await user.click(approve);
    await waitFor(() => expect(approve).toHaveAttribute("aria-disabled", "true"));
    await user.click(within(open).getByRole("button", { name: "Close" }));
    await user.keyboard("{Escape}");
    expect(screen.getByRole("region")).toBe(open);

    release();
    expect(await within(open).findByRole("alert")).toHaveTextContent(title);
    expect(approve).toBeEnabled();
  });

  it("fails a decision at once when offline, rather than locking the panel", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"));
    server.use(http.post("*/api/v1/approvals/:id/approve", () => HttpResponse.error()));
    await renderHosted(undefined, "a1");

    const open = await panel();
    onlineManager.setOnline(false);
    try {
      await user.click(within(open).getByRole("button", { name: "Approve" }));
      expect(await within(open).findByRole("alert")).toHaveTextContent(
        "The decision didn't go through. Try again.",
      );
      expect(within(open).getByRole("button", { name: "Approve" })).toBeEnabled();
    } finally {
      onlineManager.setOnline(true);
    }
  });

  it("starts another approval's panel with an empty note", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"), pending("a2", "Repairs triage"));
    await renderHosted(undefined, "a1");

    const first = await panel();
    await user.type(within(first).getByRole("textbox", { name: "Reason (optional)" }), "Not yet.");
    await user.click(screen.getByText("Repairs triage"));

    const second = await panel();
    expect(within(second).getByRole("textbox", { name: "Reason (optional)" })).toHaveValue("");
  });
});

describe("ApprovalInboxSection: the panel", () => {
  const scene4Id = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d";
  const scene4 = (): ApprovalSummary => ({
    ...pending(scene4Id, "Applicant helper"),
    action: "call",
    resource: { id: "r1", type: "tool", displayName: "Update a case" },
  });

  it("opens the approval a shared link names, beside the list", async () => {
    inbox(scene4());
    await renderSection(undefined, createQueryClient(), { selectedId: scene4Id });

    expect(await screen.findByRole("region", { name: "Update a case" })).toBeInTheDocument();
    expect(screen.getByRole("grid", { name: "Approvals" })).toBeInTheDocument();
  });

  it("says an id the list never had isn't in it, and Close asks to drop it", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    inbox(scene4());
    await renderSection(undefined, createQueryClient(), {
      selectedId: "2b3c4d5e-6f70-4182-93a4-b5c6d7e8f901",
      onClose,
    });

    const panel = await screen.findByRole("region", { name: "Approval" });
    expect(within(panel).getByText(/isn't in this list/)).toBeInTheDocument();
    await user.click(within(panel).getByRole("button", { name: "Close" }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  // "focus after a decision".
  it("moves focus to the row now first after a decision in the panel, then to the empty state", async () => {
    const user = userEvent.setup();
    inbox(pending("a1", "Intake assistant"), pending("a2", "Repairs triage"));
    await renderHosted(undefined, "a1");

    const first = await screen.findByRole("region");
    await user.click(within(first).getByRole("button", { name: "Approve" }));
    await waitFor(() =>
      expect(screen.getByText("Repairs triage").closest('[role="row"]')).toHaveFocus(),
    );
    expect(screen.queryByRole("region")).not.toBeInTheDocument();

    await user.keyboard("{Enter}");
    const second = await screen.findByRole("region");
    await user.click(within(second).getByRole("button", { name: "Approve" }));
    await waitFor(() =>
      expect(screen.getByRole("heading", { name: "No pending approvals" })).toHaveFocus(),
    );
  });

  // "focus after a decision", from the middle: focus goes to the row now in the
  // decided row's place, not always to the first.
  it("moves focus to the row now second after deciding the second of three", async () => {
    const user = userEvent.setup();
    inbox(
      pending("a1", "Intake assistant"),
      pending("a2", "Repairs triage"),
      pending("a3", "Rent helper"),
    );
    await renderHosted(undefined, "a2");

    const open = await screen.findByRole("region");
    await user.click(within(open).getByRole("button", { name: "Approve" }));

    await waitFor(() =>
      expect(screen.getByText("Rent helper").closest('[role="row"]')).toHaveFocus(),
    );
  });

  // The Decided tab's part of "Jordan approves scene 4's approval" and "Jordan
  // denies, with a note".
  it.each([
    ["approve", "Approve", "", "approved", "Approved"],
    ["deny", "Deny with reason", "Add the case number first.", "denied", "Denied"],
  ] as const)(
    "lists an approval Jordan decides in the panel (%s) under Decided, with who decided it",
    async (choice, button, typed, status, label) => {
      const user = userEvent.setup();
      const row = scene4();
      const decided = new Map<string, ApprovalSummary>();
      const decide = async ({ params }: { params: { id: string } }) => {
        const done: ApprovalSummary = {
          ...row,
          status,
          decidedAt: "2026-11-26T09:30:00Z",
          decidedBy: { id: "p-jordan", type: "person", displayName: "Jordan Blake" },
        };
        decided.set(params.id, done);
        return done;
      };
      server.use(
        getApprovalsListMockHandler(({ request }) => {
          // Waiting sends no statuses, so the API lists pending ones.
          const asked = new URL(request.url).searchParams.getAll("statuses");
          if (asked.length === 0) return { items: decided.has(row.id) ? [] : [row] };
          return { items: [...decided.values()].filter((done) => asked.includes(done.status)) };
        }),
        choice === "approve"
          ? getApprovalsApproveMockHandler(decide)
          : getApprovalsDenyMockHandler(decide),
      );
      await renderHosted(undefined, scene4Id);

      const panel = await screen.findByRole("region", { name: "Update a case" });
      if (typed) {
        await user.type(within(panel).getByRole("textbox", { name: "Reason (optional)" }), typed);
      }
      await user.click(within(panel).getByRole("button", { name: button }));
      expect(
        await screen.findByRole("heading", { name: "No pending approvals" }),
      ).toBeInTheDocument();

      cleanup();
      await renderSection("decided", createQueryClient(), { selectedId: scene4Id });

      const listed = await screen.findByRole("region", { name: "Update a case" });
      expect(within(listed).getByText(label)).toBeInTheDocument();
      // The time before it is its own element now, so the text starts at "by" (AURO-191).
      expect(within(listed).getByText(/by Jordan Blake$/)).toBeInTheDocument();
      expect(within(listed).queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
    },
  );

  // "the row leaves the list with the panel open".
  it("keeps the open approval, its buttons and the note when a refetch drops its row", async () => {
    const user = userEvent.setup();
    const client = createQueryClient();
    const { decided } = inbox(scene4());
    await renderSection(undefined, client, { selectedId: scene4Id });
    const panel = await screen.findByRole("region", { name: "Update a case" });
    await user.type(within(panel).getByRole("textbox", { name: "Reason (optional)" }), "Checked.");

    // Decided elsewhere, such as in Teams, so the next refetch lists nothing.
    decided.add(scene4Id);
    await client.invalidateQueries();

    expect(
      await screen.findByRole("heading", { name: "No pending approvals" }),
    ).toBeInTheDocument();
    const kept = screen.getByRole("region", { name: "Update a case" });
    expect(within(kept).getByText("Needs approval")).toBeInTheDocument();
    expect(within(kept).getByRole("button", { name: "Approve" })).toBeInTheDocument();
    expect(within(kept).getByRole("button", { name: "Deny with reason" })).toBeInTheDocument();
    expect(within(kept).getByRole("textbox", { name: "Reason (optional)" })).toHaveValue(
      "Checked.",
    );
    expect(within(kept).queryByText(/isn't in this list/)).not.toBeInTheDocument();
  });

  // "a refusal shows the Problem's title" on All, where a decided approval
  // comes back with its new status rather than leaving the list (#454's S1).
  it("keeps the panel's copy and the note on All when a 409 lists the row as decided", async () => {
    const user = userEvent.setup();
    let decidedElsewhere = false;
    server.use(
      getApprovalsListMockHandler(() => ({
        items: [decidedElsewhere ? { ...scene4(), status: "approved" as const } : scene4()],
      })),
      http.post("*/api/v1/approvals/:id/approve", () => {
        decidedElsewhere = true;
        return HttpResponse.json(
          {
            type: "already-decided",
            status: 409,
            title: "This approval has already been decided.",
          },
          { status: 409 },
        );
      }),
    );
    await renderHosted("all", scene4Id);
    const panel = await screen.findByRole("region", { name: "Update a case" });
    await user.type(within(panel).getByRole("textbox", { name: "Reason (optional)" }), "Checked.");

    await user.click(within(panel).getByRole("button", { name: "Approve" }));

    expect(await within(panel).findByRole("alert")).toHaveTextContent(
      "This approval has already been decided.",
    );
    // The refetch after the 409 lists the row as Approved...
    await waitFor(() =>
      expect(within(screen.getByRole("grid")).getByText("Approved")).toBeInTheDocument(),
    );
    // ...and the panel keeps the copy it opened with, and what was typed.
    expect(within(panel).getByText("Needs approval")).toBeInTheDocument();
    expect(within(panel).getByRole("textbox", { name: "Reason (optional)" })).toHaveValue(
      "Checked.",
    );
    expect(within(panel).queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
  });

  it("keeps the panel's copy and the note on All when a refetch lists the row as decided", async () => {
    const user = userEvent.setup();
    const client = createQueryClient();
    let decidedElsewhere = false;
    server.use(
      getApprovalsListMockHandler(() => ({
        items: [decidedElsewhere ? { ...scene4(), status: "approved" as const } : scene4()],
      })),
    );
    await renderSection("all", client, { selectedId: scene4Id });
    const panel = await screen.findByRole("region", { name: "Update a case" });
    await user.type(within(panel).getByRole("textbox", { name: "Reason (optional)" }), "Checked.");

    // Decided elsewhere, such as in Teams, so the next refetch lists it as Approved.
    decidedElsewhere = true;
    await client.invalidateQueries();

    await waitFor(() =>
      expect(within(screen.getByRole("grid")).getByText("Approved")).toBeInTheDocument(),
    );
    expect(within(panel).getByRole("button", { name: "Approve" })).toBeInTheDocument();
    expect(within(panel).getByRole("textbox", { name: "Reason (optional)" })).toHaveValue(
      "Checked.",
    );
  });
});
