// Made-up data for the fictional Northwind Housing Agency, for `yarn demo`.
// Nothing here is real. It follows the API's contract, uses the same agents and
// people as /access, and its counts come from its own lists, so the pages agree.
// Times count back from now. Approve and Deny work, until the server stops.

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;
const ago = (ms) => new Date(Date.now() - ms).toISOString();
const monthDay = (months, date) => {
  const now = new Date();
  return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + months, date))
    .toISOString()
    .slice(0, 10);
};
const uuid = (group, n) => `${group}0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

const person = (n, displayName) => ({ id: uuid("a", n), type: "person", displayName });
const megan = person(1, "Megan Carter");
const jordan = person(2, "Jordan Blake");
const laura = person(3, "Laura Bennett");
const sam = person(4, "Sam Oakley");
const rose = person(5, "Rose Lindley");

const agent = (n, type, key, displayName, owner) => ({
  id: uuid("b", n),
  type,
  key,
  displayName,
  owner,
  source: "declared",
  firstSeenAt: ago(200 * day),
});
const agents = [
  agent(1, "agent", "intake-agent", "Intake agent", megan),
  agent(2, "agent", "repairs-triage", "Repairs triage", rose),
  agent(3, "vendor_agent", "applicant-helper", "Applicant helper", jordan),
  agent(4, "vendor_agent", "m365-copilot", "Microsoft 365 Copilot", megan),
  agent(5, "vendor_agent", "waitlist-letters", "Waitlist letter drafter", laura),
  agent(6, "agent", "rent-estimator", "Rent estimator", sam),
];
const found = (n, type, name, days) => ({
  id: uuid("b", n),
  type,
  ...(type === "agent" ? { externalId: name } : { displayName: name }),
  source: "observed",
  firstSeenAt: ago(days * day),
});
const docScan = found(11, "agent", "doc-scan-client", 9);
// Newest first. Access Control's own data has the same ones (features/access).
const foundAgents = [
  found(18, "vendor_agent", "Inspection scheduler", 2),
  found(17, "agent", "parking-permit-bot", 4),
  found(16, "vendor_agent", "Invoice checker", 6),
  found(15, "vendor_agent", "Meeting notes assistant", 7),
  docScan,
  found(12, "vendor_agent", "Tenant letter writer", 10),
  found(13, "vendor_agent", "Renewals helper", 13),
  found(14, "vendor_agent", "Finance FAQ bot", 20),
];
const server = (n, key, displayName, owner, toolCount) => ({
  id: uuid("c", n),
  key,
  displayName,
  owner,
  source: "declared",
  toolCount,
});
const servers = [
  server(1, "case-system", "Case system", jordan, 3),
  server(2, "housing-register", "Housing register", rose, 2),
];

const lastApply = {
  id: uuid("d", 1),
  repo: "northwind/policy",
  ref: "main",
  commitSha: "4f2a9c1e7b3d5f60718293a4b5c6d7e8f9012345",
  finishedAt: ago(6 * day),
};
const rules = {
  "pi.no-external-email": ["Personal information is never emailed outside the agency.", "deny"],
  "pi.redact-in-prompts": ["Personal information is redacted before it reaches a model.", "redact"],
  "pi.keep-in-canada": [
    "Requests with personal information go to a model hosted in Canada.",
    "route",
  ],
  "case.update-needs-approval": ["A person approves every change to a case.", "require_approval"],
  "case.read-allowed": ["Registered agents may search and read cases.", "allow"],
  "health.no-export": ["Health information is never exported.", "deny"],
  "agent.registered-only": ["Only registered agents may call a tool.", "deny"],
  "letters.approved-templates": ["Letters use an approved template.", "allow"],
  "card.no-card-data": ["Card data never reaches a model.", "deny"],
};
const policy = (n, key, name, status, ruleKeys, more) => ({
  id: uuid("e", n),
  key,
  name,
  origin: "auro_default",
  mapsTo: [],
  status,
  ruleKeys,
  ...more,
});
const policies = [
  policy(
    1,
    "privacy-act-starter",
    "Privacy Act starter",
    "active",
    ["pi.no-external-email", "pi.redact-in-prompts", "pi.keep-in-canada"],
    { version: "14", baseVersion: "14", mapsTo: ["Privacy Act"], lastApply },
  ),
  policy(
    2,
    "agent-basics",
    "Agent basics",
    "active",
    ["agent.registered-only", "pi.no-external-email"],
    { version: "6", baseVersion: "6", lastApply },
  ),
  policy(
    3,
    "northwind-cases",
    "Northwind case handling",
    "active",
    ["case.read-allowed", "case.update-needs-approval", "letters.approved-templates"],
    { origin: "custom", version: "3", lastApply },
  ),
  policy(4, "health-information", "Health information", "not_applied", ["health.no-export"], {
    version: "2",
    baseVersion: "2",
    mapsTo: ["Health information law"],
  }),
  policy(5, "card-data", "Card data", "not_applied", ["card.no-card-data"], {
    version: "4",
    baseVersion: "4",
  }),
];
// Read each time, since adding one from the library changes them.
const activePolicies = () => policies.filter((one) => one.status === "active");
const holders = (key) => activePolicies().filter((one) => one.ruleKeys.includes(key)).length;
const summarize = ({ ruleKeys, ...one }) => ({ ...one, ruleCount: ruleKeys.length });
const detail = (one) => ({
  ...summarize(one),
  rules: one.ruleKeys.map((key, index) => ({
    id: uuid("f", Object.keys(rules).indexOf(key) + 1),
    key,
    position: index + 1,
    description: rules[key][0],
    effect: rules[key][1],
    activePolicyCount: holders(key),
  })),
});
const ruleRef = (key) => ({
  id: uuid("f", Object.keys(rules).indexOf(key) + 1),
  key,
  description: rules[key][0],
});
const policyRef = ({ id, key, name, version }) => ({ id, key, name, version });

const resource = (n, type, displayName) => ({ id: uuid("9", n), type, displayName });
const [intake, , applicantHelper, copilot, letters] = agents;
const [privacy, basics, cases] = policies;

const request = (n, minutes, pool) => ({
  id: uuid("7", n),
  status: "pending",
  requestedAt: ago(minutes * minute),
  expiresAt: ago(minutes * minute - 4 * hour),
  actor: intake,
  onBehalfOf: laura,
  action: "call",
  resource: resource(1, "tool", "Update a case"),
  rule: ruleRef("case.update-needs-approval"),
  policy: policyRef(cases),
  pendingDecisionId: uuid("8", n),
  pool,
});
const approvals = [request(1, 40, [jordan, laura]), request(2, 80, [megan, jordan])];

const decision = (n, minutes, actor, action, on, result, ruleKey, from, more) => ({
  id: uuid("8", n),
  at: ago(minutes * minute),
  entryPoint: "gateway",
  kind: "decision",
  actor,
  action,
  resource: on,
  dataClasses: ["internal"],
  result,
  reason: rules[ruleKey][0],
  rule: ruleRef(ruleKey),
  policy: policyRef(from),
  ...more,
});
const decisions = [
  decision(
    11,
    6,
    applicantHelper,
    "export",
    resource(2, "data_source", "Applicant files"),
    "deny",
    "pi.no-external-email",
    privacy,
    { entryPoint: "hook", onBehalfOf: megan, dataClasses: ["pii"] },
  ),
  decision(
    12,
    14,
    intake,
    "call",
    resource(3, "tool", "Search cases"),
    "allow",
    "case.read-allowed",
    cases,
    { onBehalfOf: laura },
  ),
  decision(
    1,
    40,
    intake,
    "call",
    resource(1, "tool", "Update a case"),
    "pending",
    "case.update-needs-approval",
    cases,
    { onBehalfOf: laura, approvalId: uuid("7", 1) },
  ),
  decision(
    13,
    52,
    letters,
    "read",
    resource(4, "data_source", "Letter templates"),
    "allow",
    "letters.approved-templates",
    cases,
    { entryPoint: "hook", onBehalfOf: laura },
  ),
  decision(
    14,
    66,
    { ...docScan, displayName: docScan.externalId },
    "call",
    resource(5, "tool", "Search homes"),
    "deny",
    "agent.registered-only",
    basics,
  ),
  decision(
    2,
    80,
    intake,
    "call",
    resource(1, "tool", "Update a case"),
    "pending",
    "case.update-needs-approval",
    cases,
    { onBehalfOf: laura, approvalId: uuid("7", 2) },
  ),
  decision(
    15,
    95,
    copilot,
    "read",
    resource(2, "data_source", "Applicant files"),
    "allow",
    "case.read-allowed",
    cases,
    { entryPoint: "connect", onBehalfOf: sam, dataClasses: ["pii"] },
  ),
];

const packs = [
  {
    id: uuid("6", 1),
    packKey: "northwind/privacy-act-monthly",
    periodStart: monthDay(-1, 1),
    periodEnd: monthDay(0, 0),
    status: "generating",
    createdAt: ago(25 * minute),
  },
];

const pending = () => approvals.filter((one) => one.status === "pending");

function summary(query) {
  // The Overview also asks for yesterday, to show the change.
  const to = Date.parse(query.get("to") ?? "") || Date.now();
  const rulesInUse = Object.keys(rules).filter((key) => holders(key) > 0);
  const isToday = to > Date.now() - 12 * hour;
  return {
    decisions: isToday
      ? { all: 148, blocked: 9, rerouted: 4, flagged: 3, pending: pending().length }
      : { all: 126, blocked: 7, rerouted: 2, flagged: 1, pending: 0 },
    approvalsWaiting: pending().length,
    aiInUse: {
      apps: 2,
      agents: agents.filter((one) => one.type === "agent").length,
      vendorAgents: agents.filter((one) => one.type === "vendor_agent").length,
    },
    policies: {
      activeAuroDefault: activePolicies().filter((one) => one.origin === "auro_default").length,
      activeCustom: activePolicies().filter((one) => one.origin === "custom").length,
      notApplied: policies.filter((one) => one.status === "not_applied").length,
      rulesInUse: rulesInUse.length,
      rulesShared: rulesInUse.filter((key) => holders(key) > 1).length,
    },
  };
}

const ok = (body) => ({ status: 200, body });
const problem = (status, title, type = "about:blank") => ({
  status,
  body: { type, status, title },
});
const page = (items, query) => {
  const limit = Number(query.get("limit") ?? 50);
  return ok({ items: items.slice(0, limit) });
};

function showApproval({ pool, ...one }, me) {
  const isInPool = pool.some((member) => member.displayName === me.displayName);
  return { ...one, canDecide: one.status === "pending" && isInPool };
}

function decide(id, choice, me) {
  const one = approvals.find((approval) => approval.id === id);
  if (!one) return problem(404, "No approval has that id.");
  if (one.status !== "pending") return problem(409, "This was already decided.");
  if (!showApproval(one, me).canDecide) return problem(403, "You can't decide this one.");
  one.status = choice === "approve" ? "approved" : "denied";
  one.decidedAt = ago(0);
  one.decidedBy = { ...megan, displayName: me.displayName };
  return ok(showApproval(one, me));
}

// Not in the API: the demo's own way to switch a library policy on.
function addPolicy(key, me) {
  if (!me.roles.includes("admin")) return problem(403, "You can't add a policy.");
  const one = policies.find((entry) => entry.key === key && entry.origin === "auro_default");
  if (!one) return problem(404, "The library has no policy with that key.");
  Object.assign(one, { status: "active", lastApply: { ...lastApply, finishedAt: ago(0) } });
  return ok(summarize(one));
}

/** The demo's answer to an API request, or undefined for one it doesn't have. */
export function answer(method, pathname, query, me) {
  const decided = pathname.match(/^\/api\/v1\/approvals\/([^/]+)\/(approve|deny)$/);
  const added = pathname.match(/^\/api\/demo\/policies\/([^/]+)\/add$/);
  if (method === "POST" && added) return addPolicy(added[1], me);
  if (method === "POST") return decided ? decide(decided[1], decided[2], me) : undefined;
  if (method !== "GET") return undefined;
  const [, name, id] = pathname.match(/^\/api\/v1\/([\w-]+)(?:\/([^/]+))?$/) ?? [];
  switch (name) {
    case "me":
      return ok(me);
    case "deployment":
      return ok({ organisationName: "Northwind Housing Agency" });
    case "summary":
      return ok(summary(query));
    case "approvals": {
      const shown = query.has("statuses") ? approvals : pending();
      return page(
        shown.map((one) => showApproval(one, me)),
        query,
      );
    }
    case "decisions": {
      if (!id) return page(decisions, query);
      const one = decisions.find((entry) => entry.id === id);
      return one
        ? ok({ ...one, identification: "asserted", failure: false, latencyMs: 4, history: [] })
        : problem(404, "No decision has that id.");
    }
    case "agents":
      return page(query.getAll("source").includes("observed") ? foundAgents : agents, query);
    case "mcp-servers":
      return page(servers, query);
    case "policies": {
      if (!id) {
        const statuses = query.getAll("status");
        const shown = policies.filter((one) => !statuses.length || statuses.includes(one.status));
        return page(shown.map(summarize), query);
      }
      const one = policies.find((entry) => entry.key === id);
      return one ? ok(detail(one)) : problem(404, "No policy has that key.");
    }
    case "evidence-packs":
      return id ? undefined : page(packs, query);
  }
}
