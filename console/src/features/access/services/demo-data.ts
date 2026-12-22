import type { AccessState, HistoryEntry, HistoryKind } from "./access-types";

// Made-up data for the fictional Northwind Housing Agency. Nothing here is real,
// and nothing here comes from the API. Times count back from now, as the
// database seed's do, so the requests are always recent.

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

export const people = [
  "Adam Miller",
  "Jordan Blake",
  "Laura Bennett",
  "Megan Carter",
  "Paige Nelson",
  "Sam Oakley",
];

export const models = ["Model X", "Model Y"];

export const dataKinds = ["Health info", "Personal info", "Card data", "Internal", "Public"];

export const countries = ["Canada", "Germany", "Ireland", "United Kingdom", "United States"];

const askPolicy = "Case updates need approval";

export function demoState(now = Date.now()): AccessState {
  const ago = (ms: number) => new Date(now - ms).toISOString();
  const entry = (
    kind: HistoryKind,
    what: string,
    who: string,
    ms: number,
    why?: string,
  ): HistoryEntry => ({ kind, what, who, at: ago(ms), ...(why ? { why } : {}) });

  const asked = (ms: number, to: string[]) => [
    entry("waiting", `Sent to ${to.join(" and ")}`, "Auro", ms),
    entry("waiting", "Asked for approval", "Intake agent", ms),
  ];
  const request = {
    agent: "Intake agent",
    tool: "Update a case",
    server: "Case system",
    policy: askPolicy,
  };

  return {
    items: [
      {
        id: "intake-agent",
        name: "Intake agent",
        kind: "agent",
        platform: "In-house",
        status: "active",
        createdBy: "Megan Carter",
        owner: "Megan Carter",
        lastReviewed: ago(43 * day),
        grants: ["models:Model Y", "case-system:Search cases", "case-system:Update a case"],
        history: [
          entry("allowed", "Unblocked", "Megan Carter", 43 * day, "Fixed and tested by the owner."),
          entry(
            "refused",
            "Blocked",
            "Jordan Blake",
            46 * day,
            "Changed cases it should only have read.",
          ),
          entry(
            "allowed",
            "Approved, with Model Y, Search cases, Update a case",
            "Megan Carter",
            200 * day,
          ),
        ],
      },
      {
        id: "repairs-triage",
        name: "Repairs triage",
        kind: "agent",
        platform: "In-house",
        status: "active",
        createdBy: "Rose Lindley",
        owner: "Rose Lindley",
        ownerHasLeft: true,
        lastReviewed: ago(165 * day),
        grants: ["models:Model Y", "housing-register:Search homes"],
        history: [
          entry("changed", "Access changed: allowed Search homes", "Jordan Blake", 161 * day),
          entry("allowed", "Approved, with Model Y", "Megan Carter", 165 * day),
        ],
      },
      {
        id: "applicant-helper",
        name: "Applicant helper",
        kind: "vendor_agent",
        platform: "Copilot Studio",
        status: "active",
        createdBy: "Jordan Blake",
        owner: "Jordan Blake",
        lastReviewed: ago(110 * day),
        grants: [],
        history: [
          entry(
            "allowed",
            "Approved",
            "Megan Carter",
            110 * day,
            "Checked with the applications team.",
          ),
          entry("seen", "First seen", "Auro", 110 * day + 90 * minute),
        ],
      },
      {
        id: "m365-copilot",
        name: "Microsoft 365 Copilot",
        kind: "vendor_agent",
        platform: "Microsoft 365",
        status: "active",
        createdBy: "Microsoft",
        owner: "Megan Carter",
        lastReviewed: ago(142 * day),
        grants: [],
        history: [],
      },
      {
        id: "waitlist-letters",
        name: "Waitlist letter drafter",
        kind: "vendor_agent",
        platform: "Copilot Studio",
        status: "active",
        createdBy: "Laura Bennett",
        owner: "Laura Bennett",
        lastReviewed: ago(190 * day),
        grants: [],
        history: [],
      },
      {
        id: "rent-estimator",
        name: "Rent estimator",
        kind: "agent",
        platform: "In-house",
        status: "blocked",
        createdBy: "Sam Oakley",
        owner: "Sam Oakley",
        lastReviewed: ago(260 * day),
        grants: ["models:Model X"],
        history: [
          entry(
            "refused",
            "Blocked",
            "Jordan Blake",
            19 * day,
            "Estimates did not match the rent tables.",
          ),
          entry("allowed", "Approved, with Model X", "Megan Carter", 260 * day),
        ],
      },
      {
        id: "case-system",
        name: "Case system",
        kind: "mcp_server",
        platform: "In-house",
        status: "active",
        createdBy: "Jordan Blake",
        owner: "Jordan Blake",
        lastReviewed: ago(51 * day),
        grants: [],
        connection: {
          url: "https://cases.northwind.example/mcp",
          signIn: "API key",
          headerName: "Authorization",
          country: "Canada",
          tools: [
            { name: "Search cases", data: "Personal info" },
            { name: "Update a case", data: "Personal info", askPolicy },
            { name: "Send a case file", data: "Personal info" },
          ],
        },
        history: [
          entry("allowed", "MCP server connected, with 3 tools", "Megan Carter", 204 * day),
        ],
      },
      {
        id: "housing-register",
        name: "Housing register",
        kind: "mcp_server",
        platform: "In-house",
        status: "active",
        createdBy: "Rose Lindley",
        owner: "Rose Lindley",
        ownerHasLeft: true,
        lastReviewed: ago(204 * day),
        grants: [],
        connection: {
          url: "https://register.northwind.example/mcp",
          signIn: "None",
          headerName: "",
          country: "Canada",
          tools: [
            { name: "Search homes", data: "Internal" },
            { name: "Read a home's record", data: "Internal" },
          ],
        },
        history: [
          entry("changed", "Connection changed: server address", "Rose Lindley", 81 * day),
          entry("allowed", "MCP server connected, with 2 tools", "Jordan Blake", 204 * day),
        ],
      },
      {
        id: "finance-faq-bot",
        name: "Finance FAQ bot",
        kind: "vendor_agent",
        platform: "Copilot Studio",
        status: "new",
        createdBy: "Adam Miller",
        found: { at: ago(20 * day), through: "Audit log", activity: "63 uses by 7 people" },
        grants: [],
        history: [entry("seen", "First seen", "Auro", 20 * day)],
      },
      {
        id: "renewals-helper",
        name: "Renewals helper",
        kind: "vendor_agent",
        platform: "Copilot Studio",
        status: "new",
        createdBy: "Laura Bennett",
        found: { at: ago(13 * day), through: "Audit log", activity: "21 uses by 3 people" },
        grants: [],
        history: [entry("seen", "First seen", "Auro", 13 * day)],
      },
      {
        id: "tenant-letter-writer",
        name: "Tenant letter writer",
        kind: "vendor_agent",
        platform: "Copilot Studio",
        status: "new",
        createdBy: "Sam Oakley",
        found: { at: ago(10 * day), through: "Audit log", activity: "18 uses by 4 people" },
        grants: [],
        history: [entry("seen", "First seen", "Auro", 10 * day)],
      },
      {
        id: "doc-scan-client",
        name: "doc-scan-client",
        kind: "agent",
        platform: "In-house",
        status: "new",
        createdBy: "Unknown",
        found: { at: ago(9 * day), through: "Auro gateway", activity: "14 refused calls" },
        grants: [],
        history: [entry("seen", "First seen", "Auro", 9 * day)],
      },
      {
        id: "meeting-notes-assistant",
        name: "Meeting notes assistant",
        kind: "vendor_agent",
        platform: "Microsoft 365",
        status: "new",
        createdBy: "Paige Nelson",
        found: { at: ago(7 * day), through: "Audit log", activity: "35 uses by 9 people" },
        grants: [],
        history: [entry("seen", "First seen", "Auro", 7 * day)],
      },
      {
        id: "invoice-checker",
        name: "Invoice checker",
        kind: "vendor_agent",
        platform: "Copilot Studio",
        status: "new",
        createdBy: "Adam Miller",
        found: { at: ago(6 * day), through: "Audit log", activity: "12 uses by 2 people" },
        grants: [],
        history: [entry("seen", "First seen", "Auro", 6 * day)],
      },
      {
        id: "parking-permit-bot",
        name: "parking-permit-bot",
        kind: "agent",
        platform: "In-house",
        status: "new",
        createdBy: "Unknown",
        found: { at: ago(4 * day), through: "Auro gateway", activity: "8 refused calls" },
        grants: [],
        history: [entry("seen", "First seen", "Auro", 4 * day)],
      },
      {
        id: "inspection-scheduler",
        name: "Inspection scheduler",
        kind: "vendor_agent",
        platform: "Copilot Studio",
        status: "new",
        createdBy: "Jordan Blake",
        found: { at: ago(2 * day), through: "Audit log", activity: "9 uses by 3 people" },
        grants: [],
        history: [entry("seen", "First seen", "Auro", 2 * day)],
      },
    ],
    requests: [
      {
        ...request,
        id: "request-1",
        askedOf: ["Jordan Blake", "Laura Bennett"],
        status: "waiting",
        askedAt: ago(20 * minute),
        expiresAt: ago(20 * minute - day),
        history: asked(20 * minute, ["Jordan Blake", "Laura Bennett"]),
      },
      {
        ...request,
        id: "request-2",
        askedOf: ["Megan Carter", "Jordan Blake"],
        status: "waiting",
        askedAt: ago(hour),
        expiresAt: ago(hour - day),
        history: asked(hour, ["Megan Carter", "Jordan Blake"]),
      },
      {
        ...request,
        id: "request-3",
        askedOf: ["Jordan Blake", "Laura Bennett"],
        status: "approved",
        decidedBy: "Laura Bennett",
        askedAt: ago(day + 4 * hour),
        expiresAt: ago(4 * hour),
        history: [
          entry("allowed", "Used: the agent went ahead", "Intake agent", day + 3.8 * hour),
          entry(
            "allowed",
            "Approved",
            "Laura Bennett",
            day + 3.9 * hour,
            "Matches the application.",
          ),
          ...asked(day + 4 * hour, ["Jordan Blake", "Laura Bennett"]),
        ],
      },
      {
        ...request,
        id: "request-4",
        askedOf: ["Megan Carter", "Jordan Blake"],
        status: "denied",
        decidedBy: "Megan Carter",
        askedAt: ago(4 * day),
        expiresAt: ago(3 * day),
        history: [
          entry(
            "refused",
            "Denied",
            "Megan Carter",
            4 * day - 30 * minute,
            "Needs a second look first.",
          ),
          ...asked(4 * day, ["Megan Carter", "Jordan Blake"]),
        ],
      },
      {
        ...request,
        id: "request-5",
        askedOf: ["Jordan Blake", "Laura Bennett"],
        status: "expired",
        askedAt: ago(8 * day),
        expiresAt: ago(7 * day),
        history: [
          entry("waiting", "Expired: nobody decided in time", "Auro", 7 * day),
          ...asked(8 * day, ["Jordan Blake", "Laura Bennett"]),
        ],
      },
    ],
  };
}
