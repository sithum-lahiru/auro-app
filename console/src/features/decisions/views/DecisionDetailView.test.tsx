import { render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getDecisionsGetResponseMock } from "../../../shared/api/mocks/index.msw";
import { DecisionDetailView } from "./DecisionDetailView";

/** A blocked gateway decision by an agent for a person, with a rule, a policy and a hash. */
function blocked(overrides: Parameters<typeof getDecisionsGetResponseMock>[0] = {}) {
  return getDecisionsGetResponseMock({
    kind: "decision",
    result: "deny",
    entryPoint: "gateway",
    at: "2026-11-12T10:20:00Z",
    actor: { id: "a1", type: "agent", displayName: "Applicant helper" },
    onBehalfOf: { id: "p1", type: "person", displayName: "Megan Carter" },
    action: "export",
    resource: { id: "r1", type: "data_source", displayName: "Applicant files" },
    identification: "signed",
    reason: "Case files stay inside Northwind Housing Agency.",
    rule: { id: "ru1", key: "case-files-stay-inside", description: "Case files never leave" },
    policy: { id: "po1", key: "northwind-privacy", name: "Northwind privacy", version: "9" },
    hash: `4be1${"0".repeat(56)}09af`,
    prevHash: `77aa${"0".repeat(56)}c001`,
    approval: undefined,
    history: [],
    ...overrides,
  });
}

/** The value beside a row's label. */
function row(label: string) {
  const value = screen.getByText(label, { selector: "dt" }).nextElementSibling;
  if (!(value instanceof HTMLElement)) throw new Error(`no value for ${label}`);
  return within(value);
}

describe("DecisionDetailView", () => {
  it("lists the mockup's five rows in order, with the entry point in Request", () => {
    render(<DecisionDetailView decision={blocked()} />);

    const labels = screen.getAllByRole("term").map((term) => term.textContent);
    expect(labels).toEqual(["Request", "Identity checked", "Rule matched", "Answer", "Recorded"]);
    const request = row("Request");
    expect(request.getByText("Applicant helper")).toBeInTheDocument();
    expect(request.getByText("for Megan Carter", { exact: false })).toBeInTheDocument();
    expect(request.getByText("Tried to export Applicant files")).toBeInTheDocument();
    expect(request.getByText("Auro gateway")).toBeInTheDocument();
    expect(
      row("Identity checked").getByText("Identity verified · signed token"),
    ).toBeInTheDocument();
    const rule = row("Rule matched");
    expect(rule.getByText("case-files-stay-inside")).toBeInTheDocument();
    expect(rule.getByText("“Case files never leave”")).toBeInTheDocument();
    expect(rule.getByText("Northwind privacy, version 9")).toBeInTheDocument();
    const answer = row("Answer");
    expect(answer.getByText("Blocked ·")).toBeInTheDocument();
    expect(
      answer.getByText("Case files stay inside Northwind Housing Agency."),
    ).toBeInTheDocument();
  });

  it("doesn't repeat the result when the reason already opens with it", () => {
    const reason = "Blocked by case-files-stay-inside in Northwind privacy.";
    const { rerender } = render(<DecisionDetailView decision={blocked({ reason })} />);
    expect(screen.getByText("Answer", { selector: "dt" }).nextElementSibling).toHaveTextContent(
      new RegExp(`^${reason}$`),
    );

    // A pending decision's reason opens with other words, so the result stays.
    rerender(
      <DecisionDetailView
        decision={blocked({ result: "pending", reason: "Waiting for approval under a rule." })}
      />,
    );
    expect(screen.getByText("Answer", { selector: "dt" }).nextElementSibling).toHaveTextContent(
      "Sent for approval · Waiting for approval under a rule.",
    );
  });

  it("says so when no rule matched", () => {
    render(<DecisionDetailView decision={blocked({ rule: undefined, policy: undefined })} />);

    expect(row("Rule matched").getByText("No rule matched")).toBeInTheDocument();
  });

  it("shows the time alone when the record has no hash", () => {
    render(<DecisionDetailView decision={blocked({ hash: undefined, prevHash: undefined })} />);

    const recorded = screen.getByText("Recorded", { selector: "dt" }).nextElementSibling;
    // 10:20 UTC is 02:20 in the suite's zone. The year shows only once 2026 is past.
    expect(recorded).toHaveTextContent(/^12 Nov( 2026)?, 02:20$/);
    expect(recorded).not.toHaveTextContent(/hash|chained/);
  });

  it("shortens the hash, and says it's chained only with a previous hash", () => {
    const { rerender } = render(<DecisionDetailView decision={blocked()} />);
    expect(
      row("Recorded").getByText("hash 4be1…09af · chained to the previous record"),
    ).toBeInTheDocument();

    rerender(<DecisionDetailView decision={blocked({ prevHash: undefined })} />);
    expect(row("Recorded").getByText("hash 4be1…09af")).toBeInTheDocument();
    expect(screen.queryByText(/chained/)).not.toBeInTheDocument();
  });

  it.each([
    ["signed", "Identity verified · signed token"],
    ["asserted", "Identity asserted by the calling app"],
    ["observed", "Identity observed"],
  ] as const)(
    "says how a %s identity was checked, and names no vendor",
    (identification, label) => {
      const { container } = render(<DecisionDetailView decision={blocked({ identification })} />);

      expect(row("Identity checked").getByText(label)).toBeInTheDocument();
      expect(container).not.toHaveTextContent(/microsoft|copilot|purview|entra|openai/i);
    },
  );

  it("shows a pending decision's approval and when it expires", () => {
    const decision = getDecisionsGetResponseMock({
      kind: "decision",
      result: "pending",
      history: [],
      approval: {
        id: "ap1",
        status: "pending",
        requestedAt: "2026-11-10T09:00:00Z",
        expiresAt: "2026-11-10T10:00:00Z",
        actor: { id: "a1", type: "agent" },
        action: "invoke",
        canDecide: false,
      },
    });
    render(<DecisionDetailView decision={decision} />);

    expect(screen.getByText("Sent for approval")).toBeInTheDocument();
    // Approvals' word for a pending approval, not a second name for it.
    expect(row("Approval").getByText("Needs approval")).toBeInTheDocument();
    expect(screen.getByText("Expires")).toBeInTheDocument();
  });

  it("shows who decided an approval and when, instead of its expiry", () => {
    const decision = getDecisionsGetResponseMock({
      kind: "decision",
      result: "pending",
      history: [],
      approval: {
        id: "ap1",
        status: "approved",
        requestedAt: "2026-11-10T09:00:00Z",
        expiresAt: "2026-11-10T10:00:00Z",
        decidedAt: "2026-11-10T09:05:00Z",
        decidedBy: { id: "p2", type: "person", displayName: "Jordan Blake" },
        actor: { id: "a1", type: "agent" },
        action: "invoke",
        canDecide: false,
      },
    });
    render(<DecisionDetailView decision={decision} />);

    expect(screen.getByText("Approved")).toBeInTheDocument();
    expect(screen.getByText(/by Jordan Blake$/)).toBeInTheDocument();
    expect(screen.queryByText("Expires")).not.toBeInTheDocument();
  });

  it("says a blocked action was only tried", () => {
    const decision = getDecisionsGetResponseMock({
      kind: "decision",
      result: "deny",
      action: "export",
      resource: { id: "r1", type: "data_source", displayName: "Applicant files" },
      approval: undefined,
      history: [],
    });
    render(<DecisionDetailView decision={decision} />);

    expect(screen.getByText("Tried to export Applicant files")).toBeInTheDocument();
  });

  it("lists a corrected observation's earlier rows", () => {
    const [earlier] = getDecisionsGetResponseMock().history;
    if (!earlier) throw new Error("the mock has no history");
    const decision = getDecisionsGetResponseMock({
      kind: "observation",
      result: "allow",
      approval: undefined,
      history: [
        { ...earlier, kind: "observation", result: "deny", reason: "Labelled file, no label seen" },
      ],
    });
    render(<DecisionDetailView decision={decision} />);

    expect(screen.getByText("Earlier records")).toBeInTheDocument();
    expect(screen.getByText("Flagged")).toBeInTheDocument();
    expect(screen.getByText("Labelled file, no label seen")).toBeInTheDocument();
  });
});

describe("DecisionDetailView's Recorded", () => {
  // Noon on 30 Nov 2026. Only Date is faked, so React Aria's own timers run as usual.
  beforeEach(() => {
    vi.useFakeTimers({ now: new Date(2026, 10, 30, 12, 0), toFake: ["Date"] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it.each([
    [new Date(2026, 10, 24, 10, 39), "24 Nov, 10:39"],
    [new Date(2025, 10, 24, 14, 2), "24 Nov 2025, 14:02"],
  ])("reads a record from %s as %s, with the year only outside this one", (at, text) => {
    const decision = blocked({ at: at.toISOString(), hash: undefined, prevHash: undefined });
    render(<DecisionDetailView decision={decision} />);

    expect(row("Recorded").getByText(text)).toBeInTheDocument();
  });

  // "a decision's detail".
  it("writes the recorded time in a time element that holds the decision's timestamp", () => {
    const at = new Date(2026, 10, 24, 10, 39).toISOString();
    render(<DecisionDetailView decision={blocked({ at, hash: undefined, prevHash: undefined })} />);

    const time = row("Recorded").getByText("24 Nov, 10:39");
    expect(time.tagName).toBe("TIME");
    expect(time).toHaveAttribute("datetime", at);
  });
});
