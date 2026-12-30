import { QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import {
  getApprovalsListResponseMock,
  getDecisionsGetMockHandler,
  getDecisionsGetResponseMock,
  getGetMeMockHandler,
} from "../../api/mocks/index.msw";
import type { Role } from "../../api/model";
import { meQueryOptions } from "../../hooks/use-me-query";
import type { ApprovalSummary } from "../../services/approval-types";
import { createQueryClient } from "../../services/query-client";
import { ApprovalPanel } from "./ApprovalPanel";

const pendingDecisionId = "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a12";
const decisionRequests: string[] = [];
const server = setupServer(
  getDecisionsGetMockHandler(({ params }) => {
    decisionRequests.push(String(params.id));
    return getDecisionsGetResponseMock({ id: String(params.id), identification: "signed" });
  }),
);
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  decisionRequests.length = 0;
});
afterAll(() => server.close());

function scene4(overrides: Partial<ApprovalSummary> = {}): ApprovalSummary {
  const [base] = getApprovalsListResponseMock().items;
  if (!base) throw new Error("the mock has no items");
  return {
    ...base,
    status: "pending",
    action: "call",
    resource: { id: "r1", type: "tool", displayName: "Update a case" },
    pendingDecisionId,
    // Jordan's view of it: in the pool, an hour before it expires.
    expiresAt: new Date(Date.now() + 60 * 60_000).toISOString(),
    approverGroup: { id: "g1", key: "finance-leads", displayName: "Finance leads" },
    canDecide: true,
    ...overrides,
  };
}

type Options = { approval?: ApprovalSummary; onClose?: () => void; onDecided?: () => void };

/** Renders the panel for a person with these roles, loaded first, as the root route does. */
async function renderPanel(roles: Role[], options: Options = {}) {
  server.use(getGetMeMockHandler({ displayName: "Jordan Blake", roles }));
  const client = createQueryClient();
  await client.prefetchQuery(meQueryOptions());
  render(
    <QueryClientProvider client={client}>
      <ApprovalPanel
        approval={options.approval ?? scene4()}
        onClose={options.onClose ?? (() => {})}
        onDecided={options.onDecided ?? (() => {})}
      />
    </QueryClientProvider>,
  );
}

/** Answers approve or deny as the registry does, and keeps each request's body. */
function answer(choice: "approve" | "deny", bodies: unknown[]) {
  return http.post(`*/api/v1/approvals/:id/${choice}`, async ({ request }) => {
    bodies.push(await request.json());
    return HttpResponse.json(scene4({ status: choice === "approve" ? "approved" : "denied" }));
  });
}

function refuse(choice: "approve" | "deny", type: string, status: number, title: string) {
  return http.post(`*/api/v1/approvals/:id/${choice}`, () =>
    HttpResponse.json({ type, status, title }, { status }),
  );
}

/** Holds the answer until release, and counts the posts. */
function hold(choice: "approve" | "deny", respond: () => Response) {
  let posts = 0;
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  server.use(
    http.post(`*/api/v1/approvals/:id/${choice}`, async () => {
      posts += 1;
      await held;
      return respond();
    }),
  );
  return { release, posts: () => posts };
}

const note = () => screen.getByRole("textbox", { name: "Reason (optional)" });

/** The value beside the panel's Approver label. */
const approver = () =>
  screen.getByText("Approver", { selector: "dt" }).nextElementSibling?.textContent;

describe("ApprovalPanel", () => {
  it("is headed by the request, and takes focus there when it opens", async () => {
    await renderPanel(["approver"]);

    const heading = screen.getByRole("heading", { level: 2, name: "Update a case" });
    expect(heading).toHaveFocus();
    expect(screen.getByRole("region", { name: "Update a case" })).toBeInTheDocument();
  });

  it("is headed by a write's request, with the word between", async () => {
    const write = scene4({
      action: "write",
      resource: { id: "r2", type: "system", displayName: "Case system" },
    });
    await renderPanel(["approver"], { approval: write });

    expect(screen.getByRole("heading", { level: 2, name: "Write to Case system" })).toBeVisible();
  });

  it("asks its host to close it, from Close or Escape, and never closes itself", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    await renderPanel(["approver"], { onClose });

    await user.click(screen.getByRole("button", { name: "Close" }));
    await user.keyboard("{Escape}");

    expect(onClose).toHaveBeenCalledTimes(2);
    expect(screen.getByRole("region", { name: "Update a case" })).toBeInTheDocument();
  });

  it.each([["admin"], ["auditor"]] as const)(
    "shows an %s the identity check, from the pending decision",
    async (role) => {
      await renderPanel([role]);

      expect(await screen.findByText("Identity verified · signed token")).toBeInTheDocument();
      expect(decisionRequests).toEqual([pendingDecisionId]);
    },
  );

  it("shows an approver no identity check, and asks for no decision", async () => {
    await renderPanel(["approver"]);
    await screen.findByText("Needs approval");

    expect(screen.queryByText(/^Identity /)).not.toBeInTheDocument();
    expect(decisionRequests).toEqual([]);
  });
});

describe("ApprovalPanel: deciding", () => {
  // "the pool member sees the buttons", and "an approver reads the inbox".
  it.each([["approver"], ["admin"]] as const)(
    "gives an %s in the pool the note, Deny with reason and Approve",
    async (role) => {
      await renderPanel([role]);

      expect(note()).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Deny with reason" })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Approve" })).toBeInTheDocument();
      expect(approver()).toBe("Finance leads");
    },
  );

  // "a pool member without a deciding role": the API checks the role before the pool.
  it("gives an auditor no note and no buttons, even in the pool", async () => {
    await renderPanel(["auditor"]);

    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
  });

  // "a deciding role outside the pool", and "an admin reads the inbox".
  it("gives an admin and approver outside the pool no buttons, and says who decides", async () => {
    await renderPanel(["admin", "approver"], { approval: scene4({ canDecide: false }) });

    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
    expect(approver()).toBe("Finance leads");
  });

  // "no buttons on other statuses".
  it("offers nothing to decide on an approval that isn't pending", async () => {
    await renderPanel(["approver"], { approval: scene4({ status: "approved" }) });

    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
  });

  // "Jordan approves scene 4's approval".
  it("approves with an empty body, then tells its host", async () => {
    const user = userEvent.setup();
    const bodies: unknown[] = [];
    const onDecided = vi.fn();
    server.use(answer("approve", bodies));
    await renderPanel(["approver"], { onDecided });

    await user.click(screen.getByRole("button", { name: "Approve" }));

    await waitFor(() => expect(onDecided).toHaveBeenCalledTimes(1));
    expect(bodies).toEqual([{}]);
  });

  // "Jordan denies, with a note".
  it("denies with the note that was typed, then tells its host", async () => {
    const user = userEvent.setup();
    const bodies: unknown[] = [];
    const onDecided = vi.fn();
    server.use(answer("deny", bodies));
    await renderPanel(["approver"], { onDecided });

    await user.type(note(), "Add the case number first.");
    await user.click(screen.getByRole("button", { name: "Deny with reason" }));

    await waitFor(() => expect(onDecided).toHaveBeenCalledTimes(1));
    expect(bodies).toEqual([{ note: "Add the case number first." }]);
  });

  // "the note is capped".
  it("holds no more than 500 characters in the note", async () => {
    const user = userEvent.setup();
    await renderPanel(["approver"]);

    await user.click(note());
    await user.paste("x".repeat(501));

    expect(note()).toHaveValue("x".repeat(500));
    expect(screen.getByText("500 of 500")).toBeInTheDocument();
  });

  // "a refusal shows the Problem's title".
  it.each([
    ["not-an-approver", 403, "Only someone this approval asked can decide it."],
    ["already-decided", 409, "This approval has already been decided."],
    ["expired", 409, "This approval has expired."],
  ])("on %s, stays open with the note, and shows the title", async (type, code, title) => {
    const user = userEvent.setup();
    const onDecided = vi.fn();
    server.use(refuse("approve", type, code, title));
    await renderPanel(["approver"], { onDecided });

    await user.type(note(), "Checked with Sam.");
    await user.click(screen.getByRole("button", { name: "Approve" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(title);
    expect(onDecided).not.toHaveBeenCalled();
    expect(screen.getByRole("region", { name: "Update a case" })).toBeInTheDocument();
    expect(note()).toHaveValue("Checked with Sam.");
  });

  // "decided elsewhere first", "decided elsewhere, the note stays read-only", and their 404
  // twins: either means the row is stale.
  it.each([
    ["already-decided", 409, "This approval has already been decided."],
    ["not-found", 404, "No approval has this ID."],
  ])(
    "after %s, hides the buttons, keeps the note, and Close tells the host as a decision",
    async (type, code, title) => {
      const user = userEvent.setup();
      const onClose = vi.fn();
      const onDecided = vi.fn();
      server.use(refuse("approve", type, code, title));
      await renderPanel(["approver"], { onClose, onDecided });

      await user.type(note(), "Checked with Sam.");
      await user.click(screen.getByRole("button", { name: "Approve" }));

      expect(await screen.findByRole("alert")).toHaveTextContent(title);
      expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
      expect(note()).toHaveAttribute("readonly");
      expect(note()).toHaveValue("Checked with Sam.");
      await user.click(screen.getByRole("button", { name: "Close" }));
      expect(onDecided).toHaveBeenCalledTimes(1);
      expect(onClose).not.toHaveBeenCalled();
    },
  );

  // "the pressed answer is pending".
  it("shows Approve pending while it saves, with focus kept, and Deny disabled", async () => {
    const user = userEvent.setup();
    const held = hold("approve", () => HttpResponse.json(scene4({ status: "approved" })));
    await renderPanel(["approver"]);

    const approve = screen.getByRole("button", { name: "Approve" });
    await user.click(approve);

    await waitFor(() => expect(approve).toHaveAttribute("data-pending"));
    expect(approve).toHaveAttribute("aria-disabled", "true");
    expect(approve).toHaveFocus();
    expect(within(approve).getByRole("progressbar")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Deny with reason" })).toBeDisabled();
    held.release();
  });

  // "Deny is pending".
  it("shows Deny with reason pending while it saves, and Approve disabled", async () => {
    const user = userEvent.setup();
    const held = hold("deny", () => HttpResponse.json(scene4({ status: "denied" })));
    await renderPanel(["approver"]);

    const deny = screen.getByRole("button", { name: "Deny with reason" });
    await user.click(deny);

    await waitFor(() => expect(deny).toHaveAttribute("data-pending"));
    expect(deny).toHaveFocus();
    expect(within(deny).getByRole("progressbar")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Approve" })).toBeDisabled();
    held.release();
  });

  // "one press, one post".
  it("posts once when Approve is pressed twice before the API answers", async () => {
    const user = userEvent.setup();
    const onDecided = vi.fn();
    const held = hold("approve", () => HttpResponse.json(scene4({ status: "approved" })));
    await renderPanel(["approver"], { onDecided });

    const approve = screen.getByRole("button", { name: "Approve" });
    await user.click(approve);
    await waitFor(() => expect(approve).toHaveAttribute("data-pending"));
    await user.click(approve);
    await user.keyboard("{Enter}");

    held.release();
    await waitFor(() => expect(onDecided).toHaveBeenCalledTimes(1));
    expect(held.posts()).toBe(1);
  });

  // "the note is held".
  it("makes the note read-only while it saves, so later typing isn't lost unseen", async () => {
    const user = userEvent.setup();
    const held = hold("deny", () => HttpResponse.json(scene4({ status: "denied" })));
    await renderPanel(["approver"]);

    await user.type(note(), "Add the case number first.");
    await user.click(screen.getByRole("button", { name: "Deny with reason" }));
    await waitFor(() => expect(note()).toHaveAttribute("readonly"));
    await user.type(note(), " Ref 4471.");

    expect(note()).toHaveValue("Add the case number first.");
    held.release();
  });

  // "Close is held" and "it ends on success".
  it("holds Close and Escape while it saves, then tells its host once", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    const onDecided = vi.fn();
    const held = hold("approve", () => HttpResponse.json(scene4({ status: "approved" })));
    await renderPanel(["approver"], { onClose, onDecided });

    await user.click(screen.getByRole("button", { name: "Approve" }));
    const close = screen.getByRole("button", { name: "Close" });
    await waitFor(() => expect(close).toBeDisabled());
    await user.click(close);
    await user.keyboard("{Escape}");
    expect(onClose).not.toHaveBeenCalled();
    expect(onDecided).not.toHaveBeenCalled();

    held.release();
    await waitFor(() => expect(onDecided).toHaveBeenCalledTimes(1));
    expect(onClose).not.toHaveBeenCalled();
  });

  // "it ends on a refusal".
  it("lets go on a 403: the title shows, everything is enabled, and Approve keeps focus", async () => {
    const user = userEvent.setup();
    const title = "Only someone this approval asked can decide it.";
    const held = hold("approve", () =>
      HttpResponse.json({ type: "not-an-approver", status: 403, title }, { status: 403 }),
    );
    await renderPanel(["approver"]);

    await user.type(note(), "Checked with Sam.");
    const approve = screen.getByRole("button", { name: "Approve" });
    await user.click(approve);
    await waitFor(() => expect(approve).toHaveAttribute("data-pending"));
    held.release();

    expect(await screen.findByRole("alert")).toHaveTextContent(title);
    expect(approve).not.toHaveAttribute("aria-disabled");
    expect(approve).toHaveFocus();
    expect(screen.getByRole("button", { name: "Deny with reason" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Close" })).toBeEnabled();
    expect(note()).not.toHaveAttribute("readonly");
    expect(note()).toHaveValue("Checked with Sam.");
  });

  // "the session ended".
  it("says the session ended on a 401, and keeps the note", async () => {
    const user = userEvent.setup();
    server.use(refuse("deny", "no-session", 401, "Sign in first."));
    await renderPanel(["approver"]);

    await user.type(note(), "Not yet.");
    await user.click(screen.getByRole("button", { name: "Deny with reason" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Your session ended");
    expect(note()).toHaveValue("Not yet.");
  });
});

describe("ApprovalPanel: time", () => {
  afterEach(() => vi.useRealTimers());

  // "an expiry counts down", in the panel.
  it("counts the expiry down at the next minute, with no data change", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-11-25T14:00:30Z"));
    await renderPanel(["admin"], { approval: scene4({ expiresAt: "2026-11-25T14:02:50Z" }) });
    expect(await screen.findByText("Expires in 2 minutes")).toBeInTheDocument();

    await act(() => vi.advanceTimersByTimeAsync(30_000));

    expect(screen.getByText("Expires in 1 minute")).toBeInTheDocument();
  });

  // "past its expiry, still pending".
  it("offers nothing to decide past the expiry, though the last poll said it could", async () => {
    const expiresAt = new Date(Date.now() - 60_000).toISOString();
    await renderPanel(["approver"], { approval: scene4({ expiresAt }) });

    // The badge follows the registry, and the box follows the clock.
    expect(screen.getByText("Needs approval")).toBeInTheDocument();
    expect(screen.getByText("Expired")).toBeInTheDocument();
    expect(screen.getByText(/Nobody can decide it now\./)).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Approve" })).not.toBeInTheDocument();
  });

  // "the clock passes the expiry mid-save".
  it("keeps the buttons, and focus on Approve, when the expiry passes while it saves", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-11-25T14:00:30Z"));
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const held = hold("approve", () => HttpResponse.json(scene4({ status: "approved" })));
    await renderPanel(["approver"], { approval: scene4({ expiresAt: "2026-11-25T14:00:50Z" }) });

    const approve = screen.getByRole("button", { name: "Approve" });
    await user.click(approve);
    await waitFor(() => expect(approve).toHaveAttribute("data-pending"));
    await act(() => vi.advanceTimersByTimeAsync(30_000));

    expect(screen.getByText("Expired")).toBeInTheDocument();
    expect(approve).toBeInTheDocument();
    expect(approve).toHaveFocus();
    held.release();
  });
});
