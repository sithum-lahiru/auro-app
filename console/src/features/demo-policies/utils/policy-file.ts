import { emptySettings, library, waits } from "../../../shared/services/demo/policy-library";
import { capitalize, ruleText, whoText } from "../../../shared/services/demo/policy-rules";
import {
  type BuiltRule,
  type DemoPolicy,
  type PolicyContent,
  RuleAction,
  Scope,
  Trigger,
} from "../../../shared/services/demo/policy-types";
import { formatUtc } from "../../../shared/utils/format";
import { oneOf } from "../../../shared/utils/search-params";
import { actionsFor, countries } from "../constants/choices";

// A policy as a file: sentences for people, then a line for another Auro to read.

export type FilePolicy = Pick<PolicyContent, "name" | "purpose" | "scope" | "agents" | "rules">;

const mark = '{"auro":"policy"';

export function policyFile(policy: DemoPolicy, now = new Date()) {
  const { name, purpose, scope, agents, version } = policy;
  const rules = policy.rules.map(({ trigger, target, data, action, to, wait, fixed }) =>
    fixed ? { fixed } : { trigger, target, data, action, to, wait },
  );
  return [
    "AURO POLICY",
    "",
    `Name: ${name}`,
    `What it is for: ${purpose}`,
    `Applies to: ${capitalize(whoText(policy))}`,
    `Version: ${version}`,
    `Exported: ${formatUtc(now.toISOString())}`,
    "",
    "Rules",
    ...policy.rules.map((rule, index) => `${index + 1}. ${ruleText(rule, policy)}`),
    "",
    "For Auro (do not edit below this line)",
    JSON.stringify({ auro: "policy", version: 1, name, purpose, scope, agents, rules }),
    "",
  ].join("\n");
}

/**
 * Auro's own rule with this sentence. A file only names one, so it can't bring in a
 * sentence that reads as Auro's but isn't.
 */
function libraryRule(sentence: string) {
  const settings = [emptySettings, ...countries.map((country) => ({ ...emptySettings, country }))];
  return library
    .flatMap((policy) => settings.flatMap((one) => policy.rules(one)))
    .find((rule) => rule.fixed === sentence);
}

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);
const textOf = (value: unknown, max: number) =>
  typeof value === "string" ? value.replace(/\s+/g, " ").trim().slice(0, max) : "";

function ruleOf(raw: unknown, index: number): BuiltRule | undefined {
  if (!isObject(raw)) return undefined;
  const id = `file-${index + 1}`;
  if (raw.fixed !== undefined) {
    const known = typeof raw.fixed === "string" ? libraryRule(raw.fixed) : undefined;
    return known && { ...known, id };
  }
  const trigger = oneOf(Trigger, raw.trigger);
  const action = raw.action === "" ? "" : oneOf(RuleAction, raw.action);
  if (!trigger || action === undefined) return undefined;
  if (action && !actionsFor[trigger].includes(action)) return undefined;
  const wait = textOf(raw.wait, 20);
  return {
    id,
    trigger,
    target: textOf(raw.target, 120),
    data: textOf(raw.data, 40),
    action,
    to: textOf(raw.to, 80),
    wait: action !== "ask" ? "" : waits.includes(wait) ? wait : "1 day",
  };
}

const notOurs = "This isn't an Auro policy file.";

/** Reads a policy file. It's from outside Auro, so every value is checked. */
export function readPolicyFile(text: string): { policy: FilePolicy } | { problem: string } {
  const start = text.indexOf(mark);
  if (start < 0) return { problem: notOurs };
  let raw: unknown;
  try {
    raw = JSON.parse(text.slice(start));
  } catch {
    return { problem: "This file is damaged, so Auro can't read it. Export it again." };
  }
  if (!isObject(raw) || raw.auro !== "policy" || !Array.isArray(raw.rules)) {
    return { problem: notOurs };
  }
  const name = textOf(raw.name, 80);
  const scope = oneOf(Scope, raw.scope);
  const rules = raw.rules.slice(0, 50).map(ruleOf);
  if (!name || !scope || rules.length === 0) return { problem: notOurs };
  const unread = rules.indexOf(undefined);
  if (unread >= 0) return { problem: `Auro doesn't know rule ${unread + 1} in this file.` };
  return {
    policy: {
      name,
      purpose: textOf(raw.purpose, 200),
      scope,
      agents: Array.isArray(raw.agents)
        ? raw.agents.map((agent) => textOf(agent, 80)).filter((agent) => agent !== "")
        : [],
      rules: rules.filter((rule) => rule !== undefined),
    },
  };
}

/** A made-up file from another agency's Auro, whose names this one doesn't have. */
export function sampleFile() {
  return policyFile({
    id: "sample",
    name: "Payments need a person",
    purpose: "A person approves before an agent pays anyone.",
    scope: Scope.agents,
    agents: [],
    settings: emptySettings,
    rules: [
      {
        id: "sample-1",
        trigger: "tool",
        target: "Payments|Make a payment",
        data: "",
        action: "ask",
        to: "Payments team",
        wait: "4 hours",
      },
      {
        id: "sample-2",
        trigger: "model",
        target: "Model X",
        data: "Personal info",
        action: "block",
        to: "",
        wait: "",
      },
    ],
    mode: "on",
    version: 3,
    activity: "",
    history: [],
  });
}
