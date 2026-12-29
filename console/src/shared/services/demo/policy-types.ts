export const PolicyMode = { on: "on", record: "record", off: "off" } as const;
export type PolicyMode = (typeof PolicyMode)[keyof typeof PolicyMode];

/** Who a policy applies to. `some` names each agent. */
export const Scope = { all: "all", agents: "agents", vendor: "vendor", some: "some" } as const;
export type Scope = (typeof Scope)[keyof typeof Scope];

/** What an agent does that a rule can watch. */
export const Trigger = { tool: "tool", model: "model", read: "read", send: "send" } as const;
export type Trigger = (typeof Trigger)[keyof typeof Trigger];

export const RuleAction = {
  block: "block",
  ask: "ask",
  route: "route",
  hide: "hide",
  flag: "flag",
} as const;
export type RuleAction = (typeof RuleAction)[keyof typeof RuleAction];

/** Any tool, model or data source. */
export const ANY = "*";

/** One rule, as the builder's dropdowns hold it. An empty string is a choice not made yet. */
export type BuiltRule = {
  /** Names the rule while it's edited, since two can read the same. */
  id: string;
  trigger: Trigger;
  /** A model or source by name, a tool as "Server|Tool", a whole server as "Server|*", or ANY. */
  target: string;
  /** The kind of data, or empty for any. */
  data: string;
  action: RuleAction | "";
  /** Who to ask, or the model to use instead. */
  to: string;
  /** How long a request waits. */
  wait: string;
  /** Set on a rule Auro wrote: its sentence, which can't be reworded. */
  fixed?: string;
  /** What a fixed rule checks, when the preview can tell. */
  check?: { kind: "vendor-reads-personal" } | { kind: "hosted-in"; country: string };
};

/** The settings a library policy asks for. */
export type PolicySettings = { country: string; tool: string; group: string; wait: string };
export type SettingName = keyof PolicySettings;

export type DiffLine = { when: "before" | "after"; text: string };

export type PolicyChange = {
  id: string;
  what: string;
  who: string;
  /** ISO 8601. */
  at: string;
  why?: string;
  diff?: DiffLine[];
};

/** What the builder edits. */
export type PolicyContent = {
  name: string;
  purpose: string;
  scope: Scope;
  /** The agents it names, when the scope is `some`. */
  agents: string[];
  rules: BuiltRule[];
  settings: PolicySettings;
};

export type DemoPolicy = PolicyContent & {
  id: string;
  mode: PolicyMode;
  version: number;
  /** The library policy it came from. */
  libraryId?: string;
  isFromFile?: boolean;
  /** The law it helps with, when it names one. */
  law?: string;
  /** What it did in the last 7 days. */
  activity: string;
  /** Newest first. */
  history: PolicyChange[];
};

export type LibraryPolicy = {
  id: string;
  name: string;
  purpose: string;
  scope: Scope;
  needs: SettingName[];
  law?: string;
  rules: (settings: PolicySettings) => BuiltRule[];
};
