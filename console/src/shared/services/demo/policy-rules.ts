import { readGrant } from "../../utils/grants";
import type { AccessItem, Tool } from "../access/access-types";
import { approverGroups, dataSources, modelCountries, vendorReads } from "./policy-library";
import {
  ANY,
  type BuiltRule,
  type DemoPolicy,
  type DiffLine,
  type PolicyContent,
  type RuleAction,
  type Trigger,
} from "./policy-types";

// How a policy reads, what's wrong with it, and what it would change. Plain
// functions over Access Control's records, so the builder and its tests share them.

type Who = Pick<PolicyContent, "scope" | "agents">;
type Agent = { name: string; isVendor: boolean };

/** What an agent does today, as a rule sees it. */
export type Doing = { agent: string; trigger: Trigger; target: string; data: string };

export const actionWords: Record<RuleAction, { badge: string; sentence: string }> = {
  block: { badge: "Blocks", sentence: "block it" },
  ask: { badge: "Asks a person", sentence: "ask" },
  route: { badge: "Uses another model", sentence: "use another model" },
  hide: { badge: "Hides personal info", sentence: "hide personal information first" },
  flag: { badge: "Flags it afterwards", sentence: "flag it afterwards" },
};

export const capitalize = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

export const inUse = (items: AccessItem[]) => items.filter((item) => item.status === "active");

export function agentsIn(items: AccessItem[]): Agent[] {
  return inUse(items)
    .filter((item) => item.kind !== "mcp_server")
    .map((item) => ({ name: item.name, isVendor: item.kind === "vendor_agent" }));
}

export function serversIn(items: AccessItem[]): { id: string; name: string; tools: Tool[] }[] {
  return inUse(items).flatMap((item) =>
    item.connection ? [{ id: item.id, name: item.name, tools: item.connection.tools }] : [],
  );
}

export function whoText({ scope, agents }: Who) {
  if (scope === "all") return "any agent or vendor agent";
  if (scope === "agents") return "any agent";
  if (scope === "vendor") return "any vendor agent";
  return agents.length > 0 ? agents.join(" or ") : "nobody yet";
}

function appliesTo(who: Who, agent: Agent) {
  if (who.scope === "all") return true;
  if (who.scope === "some") return who.agents.includes(agent.name);
  return agent.isVendor === (who.scope === "vendor");
}

export function coveredAgents(who: Who, items: AccessItem[]) {
  return agentsIn(items)
    .filter((agent) => appliesTo(who, agent))
    .map((agent) => agent.name);
}

const splitTool = (target: string) => {
  const at = target.indexOf("|");
  return { server: target.slice(0, at), tool: target.slice(at + 1) };
};

/** A tool's target in words: "Update a case in Case system". */
export function toolText(target: string) {
  if (target === ANY) return "any tool";
  const { server, tool } = splitTool(target);
  return tool === ANY ? `any tool in ${server}` : `${tool} in ${server}`;
}

function whenText(rule: BuiltRule) {
  const { trigger, target, data } = rule;
  if (trigger === "tool") {
    return `uses ${target ? toolText(target) : "(choose a tool)"}${data ? ` that holds ${data}` : ""}`;
  }
  if (trigger === "model") {
    const model = target === ANY ? "any model" : target || "(choose a model)";
    return `sends a prompt${data ? ` that holds ${data}` : ""} to ${model}`;
  }
  const source = target === ANY ? "any data source" : target || "(choose a data source)";
  const verb = trigger === "read" ? "reads" : "sends something from";
  return `${verb} ${source}${data ? ` holding ${data}` : ""}`;
}

function thenText({ action, to }: BuiltRule) {
  if (action === "ask") return `ask ${to || "(choose a group)"} first`;
  if (action === "route") return `use ${to || "(choose a model)"} instead`;
  return action ? actionWords[action].sentence : "(choose what happens)";
}

/** A rule as a sentence. */
export function ruleText(rule: BuiltRule, who: Who) {
  if (rule.fixed) return rule.fixed;
  const expiry =
    rule.action === "ask" && rule.wait
      ? ` If nobody answers within ${rule.wait}, the request expires.`
      : "";
  return `When ${whoText(who)} ${whenText(rule)}, ${thenText(rule)}.${expiry}`;
}

/** The choices a rule still needs. */
export function missingFrom(rule: BuiltRule): string[] {
  if (rule.fixed) return [];
  const what = { tool: "a tool", model: "a model", read: "a data source", send: "a data source" };
  return [
    rule.target ? undefined : what[rule.trigger],
    rule.action ? undefined : "what happens",
    rule.action === "ask" && !rule.to ? "who to ask" : undefined,
    rule.action === "ask" && !rule.wait ? "how long to wait" : undefined,
    rule.action === "route" && !rule.to ? "the model to use instead" : undefined,
  ].filter((one) => one !== undefined);
}

export type UnknownName = { kind: "tool" | "model" | "source" | "group"; name: string };

function isKnownTool(target: string, items: AccessItem[]) {
  if (target === ANY) return true;
  const { server, tool } = splitTool(target);
  const found = serversIn(items).find((one) => one.name === server);
  return found !== undefined && (tool === ANY || found.tools.some((one) => one.name === tool));
}

/** The names a rule uses that this Auro doesn't have, as one from another Auro's file can. */
export function unknownIn(rules: BuiltRule[], items: AccessItem[]): UnknownName[] {
  const found: UnknownName[] = [];
  const add = (one: UnknownName) => {
    if (!found.some((other) => other.kind === one.kind && other.name === one.name)) found.push(one);
  };
  for (const rule of rules) {
    if (rule.fixed) continue;
    const { trigger, target, action, to } = rule;
    const isNamed = target !== "" && target !== ANY;
    if (trigger === "tool" && isNamed && !isKnownTool(target, items)) {
      add({ kind: "tool", name: target });
    }
    if (trigger === "model" && isNamed && !(target in modelCountries)) {
      add({ kind: "model", name: target });
    }
    if ((trigger === "read" || trigger === "send") && isNamed && !(target in dataSources)) {
      add({ kind: "source", name: target });
    }
    if (action === "ask" && to && !(to in approverGroups)) add({ kind: "group", name: to });
    if (action === "route" && to && !(to in modelCountries)) add({ kind: "model", name: to });
  }
  return found;
}

export type PolicyCheck = { label: string; problem?: string };

/** What a policy must pass before it can be switched on. */
export function checksOf(policy: PolicyContent, items: AccessItem[]): PolicyCheck[] {
  const unfinished = policy.rules.flatMap((rule, index) => {
    const missing = missingFrom(rule);
    return missing.length > 0 ? [`Rule ${index + 1}: choose ${missing.join(" and ")}.`] : [];
  });
  const unknown = unknownIn(policy.rules, items).map(({ kind, name }) =>
    kind === "tool" ? toolText(name) : name,
  );
  const empty = new Set(
    policy.rules
      .filter((rule) => rule.action === "ask" && approverGroups[rule.to]?.length === 0)
      .map((rule) => rule.to),
  );
  const check = (label: string, problem: string | false): PolicyCheck =>
    problem ? { label, problem } : { label };
  return [
    check(
      "Every rule is complete",
      policy.rules.length === 0 ? "Add at least one rule." : unfinished.join(" ") || false,
    ),
    check(
      "Everything it names is in Auro",
      unknown.length > 0 && `Not in this Auro: ${unknown.join(", ")}.`,
    ),
    check(
      "Someone can answer each approval",
      empty.size > 0 && `${[...empty].join(", ")} has no people in it, so nobody could approve.`,
    ),
    check(
      "It applies to someone",
      policy.scope === "some" && policy.agents.length === 0 && "Choose at least one agent.",
    ),
  ];
}

export const passesChecks = (policy: PolicyContent, items: AccessItem[]) =>
  checksOf(policy, items).every((check) => !check.problem);

/** What agents do through Auro today: the models and tools they may use, and what they read. */
export function doingNow(items: AccessItem[]): Doing[] {
  const servers = serversIn(items);
  const granted = inUse(items).flatMap((item) =>
    item.grants.flatMap((grant): Doing[] => {
      const { source, name } = readGrant(grant);
      if (source === "models") {
        return ["Personal info", "Internal"].map((data) => ({
          agent: item.name,
          trigger: "model",
          target: name,
          data,
        }));
      }
      const server = servers.find((one) => one.id === source);
      const tool = server?.tools.find((one) => one.name === name);
      if (!server || !tool) return [];
      // Once for each kind of data, as for models, so a rule on any one of them applies.
      return tool.data.map((data) => ({
        agent: item.name,
        trigger: "tool",
        target: `${server.name}|${name}`,
        data,
      }));
    }),
  );
  const reads = vendorReads.flatMap(([id, source]): Doing[] => {
    const item = inUse(items).find((one) => one.id === id);
    if (!item) return [];
    return [{ agent: item.name, trigger: "read", target: source, data: dataSources[source] ?? "" }];
  });
  return [...granted, ...reads];
}

function matches(rule: BuiltRule, doing: Doing, agent: Agent) {
  if (rule.fixed) {
    if (doing.data !== "Personal info") return false;
    if (rule.check?.kind === "vendor-reads-personal") {
      return doing.trigger === "read" && agent.isVendor;
    }
    return (
      rule.check?.kind === "hosted-in" &&
      doing.trigger === "model" &&
      modelCountries[doing.target] !== rule.check.country
    );
  }
  if (rule.trigger !== doing.trigger) return false;
  if (rule.data && rule.data !== doing.data) return false;
  if (rule.target === ANY || rule.target === doing.target) return true;
  return (
    rule.trigger === "tool" &&
    rule.target.endsWith(`|${ANY}`) &&
    splitTool(rule.target).server === splitTool(doing.target).server
  );
}

/**
 * What Auro would answer. It changes the model first, then checks every other rule
 * against the new one, and blocking wins over asking.
 */
export function answerTo(doing: Doing, policies: PolicyContent[], items: AccessItem[]) {
  const agent = agentsIn(items).find((one) => one.name === doing.agent);
  if (!agent) return "Blocked";
  const rulesFor = (what: Doing) =>
    policies
      .filter((policy) => appliesTo(policy, agent))
      .flatMap((policy) => policy.rules.filter((rule) => matches(rule, what, agent)));
  const newModels = new Set(
    rulesFor(doing)
      .filter((rule) => rule.action === "route")
      .map((rule) => rule.to),
  );
  if (newModels.size > 1) return "Blocked. Two rules pick different models";
  const [newModel] = newModels;
  const rules = rulesFor(newModel ? { ...doing, target: newModel } : doing);
  const has = (action: RuleAction) => rules.find((rule) => rule.action === action);
  const moved = newModel && newModel !== doing.target ? `Uses ${newModel} instead` : undefined;
  if (has("block")) return moved ? `Blocked. ${newModel} is not allowed either` : "Blocked";
  const ask = has("ask");
  if (ask) return `Asks ${ask.to} first`;
  if (has("flag")) return "Flagged afterwards";
  if (has("hide")) return `${moved ?? "Goes ahead"}, personal info hidden`;
  return moved ?? "Goes ahead";
}

export type Effect = { doing: Doing; before: string; after: string };

/** What agents do today that a policy would answer differently, once it's on or off. */
export function effectOf(
  policy: PolicyContent & { id?: string },
  isOn: boolean,
  { policies, items }: { policies: DemoPolicy[]; items: AccessItem[] },
): Effect[] {
  const on = policies.filter((one) => one.mode === "on");
  const others = on.filter((one) => one.id !== policy.id);
  return doingNow(items)
    .map((doing) => ({
      doing,
      before: answerTo(doing, on, items),
      after: answerTo(doing, isOn ? [...others, policy] : others, items),
    }))
    .filter(({ before, after }) => before !== after);
}

export function doingText({ agent, trigger, target, data }: Doing) {
  if (trigger === "tool") return `${agent} uses ${toolText(target)}, with ${data}`;
  if (trigger === "model") return `${agent} sends ${data} to ${target}`;
  return `${agent} reads ${data} from ${target}`;
}

/** What differs between two versions of a policy, for its audit log. */
export function diffOf(before: PolicyContent, after: PolicyContent): DiffLine[] {
  const lines: DiffLine[] = [];
  const facts = (policy: PolicyContent) => [
    `Name: ${policy.name}`,
    `What it is for: ${policy.purpose}`,
    `Applies to: ${capitalize(whoText(policy))}`,
  ];
  const now = facts(after);
  for (const [index, text] of facts(before).entries()) {
    const next = now[index];
    if (next !== undefined && next !== text) {
      lines.push({ when: "before", text }, { when: "after", text: next });
    }
  }
  // Compared without who they apply to, so changing that doesn't mark every rule changed.
  const all: Who = { scope: "all", agents: [] };
  const had = new Set(before.rules.map((rule) => ruleText(rule, all)));
  const has = new Set(after.rules.map((rule) => ruleText(rule, all)));
  for (const rule of before.rules) {
    if (!has.has(ruleText(rule, all))) lines.push({ when: "before", text: ruleText(rule, before) });
  }
  for (const rule of after.rules) {
    if (!had.has(ruleText(rule, all))) lines.push({ when: "after", text: ruleText(rule, after) });
  }
  return lines;
}
