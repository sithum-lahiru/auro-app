import type { AccessItem } from "../../../shared/services/access/access-types";
import type { NewPolicy } from "../../../shared/services/demo/demo-service";
import { blankRule, emptySettings, library } from "../../../shared/services/demo/policy-library";
import {
  agentsIn,
  diffOf,
  missingFrom,
  passesChecks,
  type UnknownName,
  unknownIn,
} from "../../../shared/services/demo/policy-rules";
import {
  type BuiltRule,
  type DemoPolicy,
  type PolicyContent,
  PolicyMode,
  Scope,
} from "../../../shared/services/demo/policy-types";
import { type FilePolicy, readPolicyFile } from "./policy-file";

// What the builder holds while a policy is written, and what each step needs. Plain
// functions, so the steps can be tested without drawing them.

export const Start = { library: "library", own: "own", file: "file" } as const;
export type Start = (typeof Start)[keyof typeof Start];

export const Step = {
  start: "start",
  name: "name",
  who: "who",
  rules: "rules",
  settings: "settings",
  file: "file",
  match: "match",
  check: "check",
  review: "review",
} as const;
export type Step = (typeof Step)[keyof typeof Step];

export type Draft = PolicyContent & {
  /** How it starts, once chosen. */
  start?: Start;
  /** The policy being changed. */
  changing?: string;
  /** The name of the policy this is a copy of. */
  copyOf?: string;
  /** The library policy it's from. */
  libraryId: string;
  fileText: string;
  /** The policy in the file, once it's read. */
  file?: FilePolicy;
  /** What each name in the file is here, by its kind and name. */
  matches: Record<string, string>;
  mode: PolicyMode;
  why: string;
};

export type Records = { policies: DemoPolicy[]; items: AccessItem[] };

export function newDraft(from: Partial<Draft> = {}): Draft {
  return {
    name: "",
    purpose: "",
    scope: Scope.all,
    agents: [],
    rules: [blankRule("rule-1")],
    settings: emptySettings,
    libraryId: "",
    fileText: "",
    matches: {},
    // It stops nothing at first, so a mistake can be seen before it matters.
    mode: PolicyMode.record,
    why: "",
    ...from,
  };
}

const contentIn = ({ name, purpose, scope, agents, rules, settings }: PolicyContent) => ({
  name,
  purpose,
  scope,
  agents,
  rules,
  settings,
});

export function changeDraft(policy: DemoPolicy) {
  return newDraft({
    ...contentIn(policy),
    start: policy.libraryId ? Start.library : Start.own,
    libraryId: policy.libraryId ?? "",
    changing: policy.id,
    mode: policy.mode,
  });
}

const isTaken = (name: string, policies: DemoPolicy[], except?: string) =>
  policies.some(
    (policy) => policy.id !== except && policy.name.toLowerCase() === name.toLowerCase(),
  );

/** The first of these names that no policy has. */
function freeName(names: (count: number) => string, policies: DemoPolicy[]) {
  let count = 1;
  while (isTaken(names(count), policies)) count += 1;
  return names(count);
}

export function copyDraft(policy: DemoPolicy, policies: DemoPolicy[]) {
  return newDraft({
    ...contentIn(policy),
    start: Start.own,
    copyOf: policy.name,
    name: freeName((count) => `Copy of ${policy.name}${count > 1 ? ` ${count}` : ""}`, policies),
  });
}

/** Fills a draft from a library policy, with the settings chosen so far. */
export function libraryDraft(draft: Draft, libraryId: string): Draft {
  const source = library.find((one) => one.id === libraryId);
  if (!source) return { ...draft, libraryId: "" };
  const { name, purpose, scope } = source;
  return { ...draft, libraryId, name, purpose, scope, rules: source.rules(draft.settings) };
}

const pathOf: Record<Start, Step[]> = {
  library: ["settings", "check", "review"],
  own: ["name", "who", "rules", "check", "review"],
  file: ["file", "match", "check", "review"],
};

/** The steps, in order. A change or a copy already has its start. */
export function stepsOf({ start, changing, copyOf }: Draft): Step[] {
  const path = pathOf[start ?? "own"];
  return changing || copyOf ? path : ["start", ...path];
}

export const matchKey = ({ kind, name }: UnknownName) => `${kind} ${name}`;

/** The names in the draft's file that this Auro doesn't have. */
export const namesToMatch = (draft: Draft, items: AccessItem[]) =>
  unknownIn(draft.file?.rules ?? [], items);

/** The file's rules, with the names that have been matched. */
function matchedRules({ file, matches }: Draft): BuiltRule[] {
  const targetKinds = { tool: "tool", model: "model", read: "source", send: "source" } as const;
  return (file?.rules ?? []).map((rule) => {
    if (rule.fixed) return rule;
    const target = matches[matchKey({ kind: targetKinds[rule.trigger], name: rule.target })];
    const to =
      matches[matchKey({ kind: rule.action === "ask" ? "group" : "model", name: rule.to })];
    return { ...rule, target: target || rule.target, to: to || rule.to };
  });
}

export function matchName(draft: Draft, name: UnknownName, value: string): Draft {
  const next = { ...draft, matches: { ...draft.matches, [matchKey(name)]: value } };
  return { ...next, rules: matchedRules(next) };
}

function readFile(draft: Draft, { policies, items }: Records): Draft | string {
  if (!draft.fileText.trim()) return "Choose a file, or paste its text.";
  const read = readPolicyFile(draft.fileText);
  if ("problem" in read) return read.problem;
  const { policy } = read;
  const known = agentsIn(items).map((agent) => agent.name);
  const next: Draft = {
    ...draft,
    purpose: policy.purpose,
    scope: policy.scope,
    file: policy,
    agents: policy.agents.filter((agent) => known.includes(agent)),
    name: freeName(
      (count) => `${policy.name}${count > 1 ? ` (added${count > 2 ? ` ${count - 1}` : ""})` : ""}`,
      policies,
    ),
  };
  return { ...next, rules: matchedRules(next) };
}

/** Leaves a step: the draft to go on with, or what's still needed. */
export function leaveStep(step: Step, draft: Draft, records: Records): Draft | string {
  switch (step) {
    case "start":
      if (!draft.start) return "Choose how to start.";
      return draft.start === "library" && !draft.libraryId ? "Choose a policy." : draft;
    case "name": {
      const name = draft.name.trim();
      const purpose = draft.purpose.trim();
      if (!name) return "Give the policy a name.";
      if (isTaken(name, records.policies, draft.changing)) {
        return "Another policy already has this name.";
      }
      return purpose ? { ...draft, name, purpose } : "Say what it is for.";
    }
    case "who":
      return draft.scope === "some" && draft.agents.length === 0
        ? "Choose at least one agent."
        : draft;
    case "rules":
      return draft.rules.some((rule) => missingFrom(rule).length > 0)
        ? "Finish the rules marked below."
        : draft;
    case "settings": {
      const needs = library.find((one) => one.id === draft.libraryId)?.needs ?? [];
      return needs.some((need) => !draft.settings[need])
        ? "Fill in every setting to go on."
        : draft;
    }
    case "file":
      return readFile(draft, records);
    default:
      return draft;
  }
}

/** The policy as it was, when it's being changed. */
export const changedPolicy = (draft: Draft, policies: DemoPolicy[]) =>
  policies.find((policy) => policy.id === draft.changing);

/** Why a draft can't be saved yet, or nothing. */
export function saveProblem(draft: Draft, { policies, items }: Records) {
  const before = changedPolicy(draft, policies);
  if (before && diffOf(before, draft).length === 0) {
    return "Nothing has changed, so there is nothing to save.";
  }
  if (before && before.mode !== "off" && !passesChecks(draft, items)) {
    const isOn = before.mode === "on" ? "On" : "Record only";
    return `This policy is ${isOn}, so it has to pass every check. Fix it, or switch it off first.`;
  }
  return draft.why.trim() ? undefined : "Say why. It is kept in the audit log.";
}

/** The status it's saved with. One that fails a check can only be off. */
export const savedMode = (draft: Draft, items: AccessItem[]): PolicyMode =>
  passesChecks(draft, items) ? draft.mode : PolicyMode.off;

export const contentOf = (draft: Draft): PolicyContent => contentIn(draft);

export function newPolicyOf(draft: Draft, items: AccessItem[]): NewPolicy {
  const law = library.find((one) => one.id === draft.libraryId)?.law;
  return {
    ...contentIn(draft),
    mode: savedMode(draft, items),
    ...(draft.start === "library" ? { libraryId: draft.libraryId } : {}),
    ...(draft.start === "file" ? { isFromFile: true } : {}),
    ...(draft.copyOf ? { copyOf: draft.copyOf } : {}),
    ...(law ? { law } : {}),
  };
}

/** Changes one part of a rule, and clears what no longer fits it. */
export function changeRule(rule: BuiltRule, change: Partial<BuiltRule>): BuiltRule {
  if (change.trigger && change.trigger !== rule.trigger) {
    const { trigger } = change;
    // Auro can only flag a read or a send, so there's nothing to choose.
    const action = trigger === "read" || trigger === "send" ? "flag" : "";
    return { ...blankRule(rule.id), trigger, data: rule.data, action };
  }
  if (change.action !== undefined && change.action !== rule.action) {
    return {
      ...rule,
      action: change.action,
      to: "",
      wait: change.action === "ask" ? "1 day" : "",
      data: change.action === "hide" ? "Personal info" : rule.data,
    };
  }
  const next = { ...rule, ...change };
  // Only personal information can be hidden.
  if (next.action === "hide" && next.data !== "Personal info") return { ...next, action: "" };
  // A prompt can't move to the model it's already for.
  return next.action === "route" && next.to === next.target ? { ...next, to: "" } : next;
}
