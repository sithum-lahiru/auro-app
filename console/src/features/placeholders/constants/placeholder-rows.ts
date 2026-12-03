// The mockup's own content, hard-coded until the real screens replace these
// pages (AURO-213). Every name here is fictional Northwind.

export type RuleSource = "Auro" | "Custom";

export type PlaceholderRule = {
  number: string;
  sentence: string;
  policies: string[];
  source: RuleSource;
};

export const rules: PlaceholderRule[] = [
  {
    number: "2",
    sentence: "Personal information only to approved, Canadian-hosted models",
    policies: ["Privacy Act starter", "Approved models baseline", "Case decision workflow"],
    source: "Auro",
  },
  {
    number: "14",
    sentence: "Only approved models, at pinned versions",
    policies: ["Approved models baseline"],
    source: "Auro",
  },
  {
    number: "15",
    sentence: "A model is used only for the use cases it is approved for",
    policies: ["Approved models baseline"],
    source: "Auro",
  },
  {
    number: "31",
    sentence: "Finance data never goes to open-source models",
    policies: ["Finance AI use (draft)"],
    source: "Custom",
  },
];

/** Rule 2 as the mockup draws it open. */
export const openRule = {
  number: "2",
  text: "Personal information may only be sent to approved models hosted in Canada. Anything else is rerouted or blocked.",
  who: "Any app or agent",
  does: "Use a model",
  what: "Models not approved for personal info",
  when: "Data class = personal info",
  usedIn: [
    { name: "Privacy Act starter", source: "Auro" },
    { name: "Approved models baseline", source: "Auro" },
    { name: "Case decision workflow", source: "Custom" },
  ] satisfies { name: string; source: RuleSource }[],
  tests: [
    "Case notes + personal info → Claude (Canadian region): allowed",
    "Intake assistant + personal info → unapproved model: blocked",
  ],
  note: "Changing this rule changes all 3 policies; the pull request lists them. To change it for one policy only, copy it as a custom rule.",
};

export type DecisionResult = "Allowed" | "Blocked" | "Flagged";

export type LiveDecision = { action: string; why: string; result: DecisionResult; time: string };

/** The Microsoft page's four figures, in the mockup's order. */
export const microsoftFigures = {
  interactions: 1284,
  touchedLabelled: 37,
  brokeARule: 3,
  agentChecks: 212,
  p95: "140 ms p95",
  blockedLive: 4,
};

export const liveDecisions: LiveDecision[] = [
  {
    action: "Applicant helper → email applicant file to an outside address",
    why: "Rule 4 · Microsoft hook, 96 ms",
    result: "Blocked",
    time: "10:51",
  },
  {
    action: "Applicant helper → read letter template (SharePoint)",
    why: "Rule 22 · program ops agents may read templates",
    result: "Allowed",
    time: "10:50",
  },
];

export const flaggedInteractions: LiveDecision[] = [
  {
    action: 'Copilot in Word summarized "Personal information – applicants" for a Finance user',
    why: "Rule 7 · personal info limited to the program team · interaction export, 10:12",
    result: "Flagged",
    time: "10:12",
  },
];

export type RegistryEntry = {
  name: string;
  type: string;
  owner: string;
  canReach: string;
  model?: string;
  review: string;
  reviewDue: boolean;
};

export const registry: RegistryEntry[] = [
  {
    name: "Intake assistant",
    type: "Agent · ours",
    owner: "Programs · M. Lopez",
    canReach: "Applications (read, create)",
    model: "Claude (Canada)",
    review: "Signed 1 Oct",
    reviewDue: false,
  },
  {
    name: "Case update assistant",
    type: "Agent · ours",
    owner: "Programs · D. Patel",
    canReach: "Case decisions (write with approval)",
    model: "Claude (Canada)",
    review: "Signed 1 Oct",
    reviewDue: false,
  },
  {
    name: "Applicant helper",
    type: "Copilot Studio agent",
    owner: "Program ops · K. Wu",
    canReach: "Outlook send, SharePoint read",
    model: "Microsoft",
    review: "Signed 1 Oct",
    reviewDue: false,
  },
  {
    name: "Case system",
    type: "MCP server",
    owner: "Program IT · R. Chen",
    canReach: "4 tools: read, search, create, update",
    review: "Due 1 Jan",
    reviewDue: true,
  },
  {
    name: "HR payroll",
    type: "MCP server",
    owner: "HR · A. Singh",
    canReach: "2 tools · HR agents only",
    review: "Signed 1 Oct",
    reviewDue: false,
  },
];

export type UnregisteredEntry = { name: string; note: string; whereFound: string; seen: string };

export const unregistered: UnregisteredEntry[] = [
  {
    name: "Finance FAQ bot",
    note: "no owner",
    whereFound: "Copilot Studio · Finance environment",
    seen: "63 runs / 7 days",
  },
  {
    name: "local-files MCP",
    note: "developer laptop",
    whereFound: "Gateway · blocked calls",
    seen: "12 attempts",
  },
];
