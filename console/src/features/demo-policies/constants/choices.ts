import type { StatusTone } from "../../../shared/components/astryx/StatusFilter";
import type { ChipTone } from "../../../shared/components/ui";
import {
  type PolicyMode,
  type RuleAction,
  Scope,
  type SettingName,
  type Trigger,
} from "../../../shared/services/demo/policy-types";

/** What a rule can do about each thing an agent does. Auro sees reads and sends only afterwards. */
export const actionsFor: Record<Trigger, RuleAction[]> = {
  tool: ["block", "ask"],
  model: ["block", "route", "hide"],
  read: ["flag"],
  send: ["flag"],
};

export const triggerLabels: Record<Trigger, string> = {
  tool: "uses",
  model: "sends a prompt to",
  read: "reads",
  send: "sends something from",
};

export const actionLabels: Record<RuleAction, string> = {
  block: "block it",
  ask: "ask a person first",
  route: "use another model",
  hide: "hide personal information first",
  flag: "flag it afterwards",
};

export const actionTones: Record<RuleAction, ChipTone> = {
  block: "danger",
  ask: "warning",
  route: "neutral",
  hide: "neutral",
  flag: "warning",
};

export const dataKinds = ["Health info", "Personal info", "Card data", "Internal", "Public"];

export const countries = [
  "Australia",
  "Canada",
  "Ireland",
  "New Zealand",
  "United Kingdom",
  "United States",
];

export const scopes: { value: Scope; label: string; description?: string }[] = [
  {
    value: Scope.all,
    label: "Any agent or vendor agent",
    description: "Includes ones added later.",
  },
  { value: Scope.agents, label: "Any agent", description: "Your organization's own agents." },
  {
    value: Scope.vendor,
    label: "Any vendor agent",
    description: "Assistants inside a vendor's product.",
  },
  { value: Scope.some, label: "Only the ones I choose" },
];

/** What each status means, for the panel and the last step of the builder. */
export const modeMeanings: Record<PolicyMode, string> = {
  on: "The policy applies to every action it covers.",
  record: "Auro records what the policy would have done. It stops nothing.",
  off: "The policy does nothing. Its rules and history stay.",
};

export const modeTones: Record<PolicyMode, StatusTone> = {
  on: "allowed",
  record: "waiting",
  off: "over",
};

/** What a library policy asks for: the setting's label, and how a card lists it. */
export const settingLabels: Record<SettingName, { label: string; short: string }> = {
  country: { label: "Your country", short: "your country" },
  tool: { label: "The tool that needs a person's approval", short: "a tool" },
  group: { label: "Who approves", short: "who approves" },
  wait: { label: "How long to wait for an answer", short: "how long to wait" },
};

export const strictestWins =
  "Auro changes the model first. After that the strictest rule wins: block it, then ask a person.";
export const whenItApplies = {
  status: "info",
  title: "It takes effect within 5 minutes. The other admins will be told.",
} as const;
