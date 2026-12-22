import { expect, type Page, test } from "@playwright/test";
import type {
  AgentSummary,
  ApprovalSummary,
  DecisionDetail,
  DecisionSummary,
  EvidencePack,
  McpServerSummary,
  Me,
  PolicyDetail,
  PolicyRef,
  PolicySummary,
  PrincipalRef,
  ResourceRef,
  RuleRef,
  Summary,
} from "../src/shared/api/model";

// A link someone shares opens the same view (ADR-017), and a value the screen
// doesn't understand leaves the URL. The dev server has no Go server behind it,
// so the API is answered in the browser with fictional Northwind rows, and each
// list request is recorded to check the filters it asked for.

const decisionId = "6f1d2c3b-4a5e-4f60-8a71-b2c3d4e5f607";
const approvalId = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d";
const readyPackId = "9e8d7c6b-5a49-4382-9716-a5b4c3d2e1f0";
const generatingPackId = "0f1e2d3c-4b5a-4968-8776-655443322110";

const megan = {
  id: "2b3c4d5e-6f70-4182-93a4-b5c6d7e8f901",
  type: "person",
  displayName: "Megan Carter",
} satisfies PrincipalRef;
const helper = {
  id: "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a12",
  type: "agent",
  displayName: "Applicant helper",
} satisfies PrincipalRef;
const caseFiles = {
  id: "4d5e6f70-8192-43a4-b5c6-d7e8f90a1b23",
  type: "tool",
  displayName: "send_case_file",
} satisfies ResourceRef;
const rule = {
  id: "5e6f7081-92a3-44b5-c6d7-e8f90a1b2c34",
  key: "case-files-stay-in-the-agency",
  description: "Case files never leave the agency.",
} satisfies RuleRef;
const policy = {
  id: "6f708192-a3b4-45c6-d7e8-f90a1b2c3d45",
  key: "northwind-privacy",
  name: "Northwind privacy",
  version: "3",
} satisfies PolicyRef;

const blocked = {
  id: decisionId,
  at: "2026-11-12T10:15:00Z",
  entryPoint: "hook",
  kind: "decision",
  actor: helper,
  onBehalfOf: megan,
  action: "call",
  resource: caseFiles,
  dataClasses: ["pii"],
  result: "deny",
  reason: "Case files stay inside Northwind Housing Agency.",
  rule,
  policy,
} satisfies DecisionSummary;

const pendingApproval = {
  id: approvalId,
  status: "pending",
  requestedAt: "2026-11-12T10:20:00Z",
  expiresAt: "2099-11-12T10:20:00Z",
  actor: helper,
  onBehalfOf: megan,
  action: "call",
  resource: {
    id: "708192a3-b4c5-46d7-e8f9-0a1b2c3d4e56",
    type: "tool",
    displayName: "Update a case",
  },
  rule: { id: "8192a3b4-c5d6-47e8-f90a-1b2c3d4e5f67", key: "case-updates-need-approval" },
  policy,
  canDecide: false,
} satisfies ApprovalSummary;

const packs = [
  {
    id: readyPackId,
    packKey: "northwind/privacy-act-starter-sample",
    periodStart: "2026-10-01",
    periodEnd: "2026-10-31",
    status: "ready",
    createdAt: "2026-11-01T08:00:00Z",
    finishedAt: "2026-11-01T08:02:00Z",
    sha256: "0".repeat(64),
  },
  {
    id: generatingPackId,
    packKey: "northwind/privacy-act-november",
    periodStart: "2026-11-01",
    periodEnd: "2026-11-30",
    status: "generating",
    createdAt: "2026-11-16T08:00:00Z",
  },
] satisfies EvidencePack[];

const starter = {
  id: "5eed0800-0000-4000-8000-000000000001",
  key: "privacy-act-starter",
  name: "Privacy Act starter",
  origin: "auro_default",
  version: "14",
  baseVersion: "14",
  mapsTo: ["Privacy Act"],
  status: "active",
  ruleCount: 1,
} satisfies PolicySummary;
const intakeAgent = {
  id: helper.id,
  type: "agent",
  key: "applicant-helper",
  displayName: helper.displayName,
  owner: megan,
  source: "declared",
} satisfies AgentSummary;
const caseSystem = {
  id: "6f708192-a3b4-45c6-87d8-e9f0a1b2c3d4",
  key: "case-system",
  displayName: "Case system",
  source: "declared",
  toolCount: 3,
} satisfies McpServerSummary;

const summary = {
  decisions: { all: 30, blocked: 2, rerouted: 0, flagged: 1, pending: 1 },
  approvalsWaiting: 1,
  aiInUse: { apps: 3, agents: 2, vendorAgents: 1 },
  policies: {
    activeAuroDefault: 4,
    activeCustom: 1,
    notApplied: 0,
    rulesInUse: 12,
    rulesShared: 0,
  },
} satisfies Summary;

/** Answers /api/v1/me, the summary, the policies and the three lists, and returns what each list was asked. */
async function stubApi(page: Page) {
  const asked = {
    decisions: [] as URLSearchParams[],
    approvals: [] as URLSearchParams[],
    packs: [] as URLSearchParams[],
  };
  await page.route("**/api/v1/me", (route) =>
    route.fulfill({ json: { displayName: "Megan Carter", roles: ["admin"] } satisfies Me }),
  );
  await page.route("**/api/v1/deployment", (route) =>
    route.fulfill({ json: { organisationName: "Northwind Housing Agency" } }),
  );
  await page.route(
    (url) => url.pathname === "/api/v1/decisions",
    (route) => {
      const query = new URL(route.request().url()).searchParams;
      asked.decisions.push(query);
      route.fulfill({ json: { items: [blocked] } });
    },
  );
  await page.route(`**/api/v1/decisions/${decisionId}`, (route) =>
    route.fulfill({
      json: {
        ...blocked,
        identification: "asserted",
        failure: false,
        latencyMs: 4,
        history: [],
      } satisfies DecisionDetail,
    }),
  );
  await page.route(
    (url) => url.pathname === "/api/v1/approvals",
    (route) => {
      const query = new URL(route.request().url()).searchParams;
      asked.approvals.push(query);
      // Waiting sends no statuses, so the API lists pending ones. Decided and All send them.
      const approval = query.has("statuses")
        ? {
            ...pendingApproval,
            status: "approved" as const,
            decidedAt: "2026-11-12T10:25:00Z",
            decidedBy: megan,
          }
        : pendingApproval;
      route.fulfill({ json: { items: [approval] } });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/v1/evidence-packs",
    (route) => {
      asked.packs.push(new URL(route.request().url()).searchParams);
      route.fulfill({ json: { items: packs } });
    },
  );
  // By path, so the Overview's ranged requests match too.
  await page.route(
    (url) => url.pathname === "/api/v1/summary",
    (route) => route.fulfill({ json: summary }),
  );
  await page.route(
    (url) => url.pathname === "/api/v1/agents",
    (route) => {
      const sources = new URL(route.request().url()).searchParams.getAll("source");
      // The found card asks for observed agents, and finds none here.
      route.fulfill({ json: { items: sources.includes("observed") ? [] : [intakeAgent] } });
    },
  );
  await page.route(
    (url) => url.pathname === "/api/v1/mcp-servers",
    (route) => route.fulfill({ json: { items: [caseSystem] } }),
  );
  await page.route(
    (url) => url.pathname.startsWith("/api/v1/policies"),
    (route) => {
      const path = new URL(route.request().url()).pathname;
      if (path === "/api/v1/policies") return route.fulfill({ json: { items: [starter] } });
      if (path === `/api/v1/policies/${starter.key}`) {
        return route.fulfill({
          json: {
            ...starter,
            rules: [
              {
                id: rule.id,
                key: rule.key,
                position: 1,
                description: rule.description,
                effect: "deny",
                activePolicyCount: 1,
              },
            ],
          } satisfies PolicyDetail,
        });
      }
      return route.fulfill({
        status: 404,
        contentType: "application/problem+json",
        body: JSON.stringify({ type: "not-found", status: 404, title: "No policy has that key." }),
      });
    },
  );
  return asked;
}

/** Whether the URL has exactly these search params, in any order. */
function sameParams(url: URL, want: Record<string, string>) {
  const got = Object.fromEntries(url.searchParams);
  return (
    JSON.stringify(got, Object.keys(got).sort()) === JSON.stringify(want, Object.keys(want).sort())
  );
}

// AURO-189: a click leaves focus on the panel's heading, as a keyboard open does,
// so Escape reaches the panel. Only a real browser orders the click's focus.
// Skipped while the page is a stand-in (SkeletonScreen). Unskip with the real one.
test.skip("a decision opened with the mouse puts focus on the panel's heading, and Escape closes it", async ({
  page,
}) => {
  await stubApi(page);

  await page.goto("/decisions");
  await page.getByRole("grid", { name: "Decisions" }).getByText(blocked.reason).click();

  const panel = page.getByRole("region", { name: "Decision" });
  await expect(panel).toBeVisible();
  await expect(panel.getByRole("heading", { level: 2 })).toBeFocused();

  await page.keyboard.press("Escape");
  await expect(panel).toBeHidden();
  // Focus goes back to the pressed row, and the keyboard's Escape leaves it ringed.
  await expect(
    page.getByRole("grid", { name: "Decisions" }).getByRole("row").nth(1),
  ).toHaveAttribute("data-focus-visible-within", "true");
});

// Skipped while the page is a stand-in (SkeletonScreen). Unskip with the real one.
test.skip("a shared /decisions link opens with its filters and its decision", async ({ page }) => {
  const asked = await stubApi(page);

  await page.goto(`/decisions?entryPoint=hook&result=deny&decision=${decisionId}`);

  const panel = page.getByRole("region", { name: "Decision" });
  await expect(panel).toBeVisible();
  await expect(panel.getByText(blocked.reason)).toBeVisible();
  await expect(page.getByRole("button", { name: /Entry point/ })).toContainText("Live hook");
  await expect(page.getByRole("button", { name: /Result/ })).toContainText("Blocked or flagged");
  await expect(
    page.getByRole("grid", { name: "Decisions" }).getByText(blocked.reason),
  ).toBeVisible();

  const query = asked.decisions.at(-1);
  expect(query?.get("entryPoint")).toBe("hook");
  expect(query?.get("result")).toBe("deny");
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === "/decisions" &&
      sameParams(url, { entryPoint: "hook", result: "deny", decision: decisionId }),
  );
});

test("/approvals opens on Waiting, ?tab=decided on Decided, and ?approval= in its panel", async ({
  page,
}) => {
  const asked = await stubApi(page);
  const approvals = page.getByRole("grid", { name: "Approvals" });

  await page.goto("/approvals");

  await expect(approvals.getByText("Applicant helper")).toBeVisible();
  await expect(page.getByRole("tab", { name: /^Waiting/ })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  expect(asked.approvals.some((q) => !q.has("statuses") && q.get("limit") === "200")).toBe(true);
  await expect(page).toHaveURL("/approvals");

  await page.goto("/approvals?tab=decided");

  await expect(page.getByRole("tab", { name: "Decided" })).toHaveAttribute("aria-selected", "true");
  await expect(approvals.getByText("Approved")).toBeVisible();
  const decided = asked.approvals.find((q) => q.has("statuses"));
  expect(decided?.getAll("statuses")).toEqual(["approved", "denied", "expired", "cancelled"]);
  expect(decided?.has("status")).toBe(false);
  await expect(page).toHaveURL("/approvals?tab=decided");

  await page.goto(`/approvals?approval=${approvalId}`);

  await expect(page.getByRole("region", { name: "Update a case" })).toBeVisible();
  await expect(page).toHaveURL(`/approvals?approval=${approvalId}`);
});

// Skipped while the page is a stand-in (SkeletonScreen). Unskip with the real one.
test.skip("/evidence opens on the pack list, with a download only for a ready pack", async ({
  page,
}) => {
  const asked = await stubApi(page);

  await page.goto("/evidence");

  await expect(page.getByRole("heading", { name: "Evidence", exact: true })).toBeVisible();
  const table = page.getByRole("grid", { name: "Evidence packs" });
  await expect(table.getByRole("row")).toHaveCount(3);
  const downloads = table.getByRole("link", { name: "Download" });
  await expect(downloads).toHaveCount(1);
  await expect(downloads).toHaveAttribute("href", `/api/v1/evidence-packs/${readyPackId}/file`);
  await expect(table.getByRole("columnheader")).toHaveText([
    "Pack",
    "Period",
    "Status",
    "Download",
  ]);
  // Every request is for the first page, with no cursor or filter.
  expect(new Set(asked.packs.map(String))).toEqual(new Set([""]));
  await expect(page).toHaveURL("/evidence");
});

// AURO-213: a placeholder page.
test("/rules opens on the rule library, beside the sidebar", async ({ page }) => {
  await stubApi(page);

  await page.goto("/rules");

  await expect(page.getByRole("heading", { name: "Rules", exact: true })).toBeVisible();
  await expect(page.getByRole("grid", { name: "Rules" }).getByRole("row")).toHaveCount(5);
  // Not in the sidebar, but it still opens by address.
  await expect(page.getByRole("navigation", { name: "Primary" })).toBeVisible();
  await expect(page).toHaveURL("/rules");
});

test("/microsoft opens on Copilot activity, beside the sidebar", async ({ page }) => {
  await stubApi(page);

  await page.goto("/microsoft");

  await expect(page.getByRole("heading", { name: "Microsoft", exact: true })).toBeVisible();
  await expect(
    page.getByRole("grid", { name: "Copilot Studio · live decisions" }).getByRole("row"),
  ).toHaveCount(3);
  // Not in the sidebar, but it still opens by address.
  await expect(page.getByRole("navigation", { name: "Primary" })).toBeVisible();
  await expect(page).toHaveURL("/microsoft");
});

test("/agents opens on the approved agents, beside the sidebar", async ({ page }) => {
  await stubApi(page);

  await page.goto("/agents");

  await expect(page.getByRole("heading", { name: "Inventory", exact: true })).toBeVisible();
  const table = page.getByRole("table", { name: "Inventory" });
  await expect(table.getByRole("row", { name: /Applicant helper/ })).toBeVisible();
  // A server is on its own tab.
  await expect(table.getByRole("button", { name: "Case system" })).toHaveCount(0);
  const primary = page.getByRole("navigation", { name: "Primary" });
  await expect(primary.getByRole("link", { name: "Inventory" })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page).toHaveURL("/agents");
});

// Skipped while the page is a stand-in (OverviewSkeleton). Unskip with the real one.
test.skip("/overview opens on the tiles and the cards", async ({ page }) => {
  await stubApi(page);

  await page.goto("/overview");

  await expect(page.getByRole("heading", { name: "Overview", exact: true })).toBeVisible();
  // AURO-191: the sidebar's labels aren't headings, so the outline starts at the page's title.
  const firstHeading = page.getByRole("heading").first();
  await expect(firstHeading).toHaveText("Overview");
  await expect(firstHeading).toHaveJSProperty("tagName", "H1");
  await expect(page.getByText("AI decisions today")).toBeVisible();
  await expect(
    page.getByRole("grid", { name: "Recent decisions" }).getByText("Tried to call send_case_file"),
  ).toBeVisible();
  await expect(page.getByText("Auro default · v14 · 1 rule")).toBeVisible();
  await expect(page.getByText("5 active")).toBeVisible();
  const evidence = page.getByRole("region", { name: "Evidence" });
  await expect(evidence.getByRole("link", { name: "Download" })).toHaveAttribute(
    "href",
    `/api/v1/evidence-packs/${readyPackId}/file`,
  );
  await expect(page).toHaveURL("/overview");
});

// Skipped while the page is a stand-in (SkeletonScreen). Unskip with the real one.
test.skip("a shared /decisions link with a range opens on that range", async ({ page }) => {
  const asked = await stubApi(page);
  await page.goto("/decisions?range=24h&result=deny");

  await expect(
    page.getByRole("grid", { name: "Decisions" }).getByText(blocked.reason),
  ).toBeVisible();
  await expect(page.getByRole("radio", { name: "24 h" })).toBeChecked();
  await expect(page.getByRole("button", { name: /Result/ })).toContainText("Blocked or flagged");
  await expect(page).toHaveURL((url) => sameParams(url, { range: "24h", result: "deny" }));
  const query = asked.decisions.at(-1);
  expect(query?.get("result")).toBe("deny");
  expect(query?.get("from")).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00\.000Z$/);
  expect(query?.has("to")).toBe(false);
});

// Skipped while the page is a stand-in (SkeletonScreen). Unskip with the real one.
test.skip("a bad value leaves the /decisions URL, and the screen shows the default", async ({
  page,
}) => {
  const asked = await stubApi(page);

  await page.goto("/decisions?entryPoint=fax&result=deny&decision=not-a-uuid");

  await expect(
    page.getByRole("grid", { name: "Decisions" }).getByText(blocked.reason),
  ).toBeVisible();
  await expect(page).toHaveURL((url) => sameParams(url, { result: "deny" }));
  await expect(page.getByRole("button", { name: /Entry point/ })).toContainText("All");
  await expect(page.getByRole("button", { name: /Result/ })).toContainText("Blocked or flagged");
  await expect(page.getByRole("region", { name: "Decision" })).toHaveCount(0);
  const query = asked.decisions.at(-1);
  expect(query?.has("entryPoint")).toBe(false);
  expect(query?.get("result")).toBe("deny");
});

test("a bad tab, Waiting spelled out, or an old status leaves the /approvals URL", async ({
  page,
}) => {
  await stubApi(page);

  for (const query of ["tab=maybe", "tab=waiting", "status=approved"]) {
    await page.goto(`/approvals?${query}`);

    await expect(page.getByRole("tab", { name: /^Waiting/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await expect(page).toHaveURL("/approvals");
  }
});

test("/policies opens on the table, and a shared ?policy= link opens its panel", async ({
  page,
}) => {
  await stubApi(page);

  await page.goto("/policies");

  await expect(page.getByRole("heading", { name: "Policies", exact: true })).toBeVisible();
  await expect(page.getByRole("table", { name: "Policies" }).getByText(starter.name)).toBeVisible();
  await expect(page).toHaveURL("/policies");

  await page.goto(`/policies?policy=${starter.key}`);

  const panel = page.getByRole("dialog", { name: "Policy details" });
  await expect(panel).toBeVisible();
  await expect(panel.getByText("Maps to Privacy Act")).toBeVisible();
  await expect(panel.getByText(rule.description)).toBeVisible();
  await expect(page).toHaveURL(`/policies?policy=${starter.key}`);
});

test("an empty or path-like ?policy= leaves the URL, with no request for it", async ({ page }) => {
  await stubApi(page);
  const table = page.getByRole("table", { name: "Policies" }).getByText(starter.name);

  // The paths as the console asks for them. The browser turns
  // /api/v1/policies/../summary into /api/v1/summary before it sends it, so by
  // then a path-like key that got through looks like any summary request.
  const fetched: string[] = [];
  await page.exposeFunction("recordFetch", (url: string) => {
    fetched.push(url);
  });
  await page.addInitScript(() => {
    const send = window.fetch;
    window.fetch = (input, init) => {
      const { recordFetch } = window as unknown as { recordFetch: (url: string) => void };
      recordFetch(input instanceof Request ? input.url : String(input));
      return send(input, init);
    };
  });

  for (const value of ["", "../summary"]) {
    fetched.length = 0;
    await page.goto(`/policies?policy=${value}`);

    await expect(table).toBeVisible();
    await expect(page).toHaveURL("/policies");
    await expect(page.getByRole("button", { name: "Close" })).toHaveCount(0);
    await page.waitForLoadState("networkidle");
    // The list was asked for, so the record works, and no single policy was.
    expect(fetched.some((url) => /\/api\/v1\/policies(\?|$)/.test(url))).toBe(true);
    expect(fetched.filter((url) => url.includes("/api/v1/policies/"))).toEqual([]);
  }
});
