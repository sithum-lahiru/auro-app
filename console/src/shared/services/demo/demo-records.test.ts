import { beforeEach, describe, expect, it } from "vitest";
import { demoState } from "../access/demo-data";
import { createDemoService, type DemoService } from "./demo-service";
import { countResults, packRecords } from "./pack-summary";
import { emptySettings } from "./policy-library";
import {
  answerTo,
  checksOf,
  coveredAgents,
  diffOf,
  doingText,
  effectOf,
  missingFrom,
  ruleText,
} from "./policy-rules";
import { ANY, type BuiltRule, type PolicyContent } from "./policy-types";
import { isAction, rulesVersionAt, trailOf } from "./trail";
import { loadUses } from "./usage";

const { items } = demoState();
const rule = (part: Partial<BuiltRule>): BuiltRule => ({
  id: "r",
  trigger: "tool",
  target: "Case system|Update a case",
  data: "",
  action: "block",
  to: "",
  wait: "",
  ...part,
});
const policy = (rules: BuiltRule[], part: Partial<PolicyContent> = {}): PolicyContent => ({
  name: "Test",
  purpose: "A test.",
  scope: "all",
  agents: [],
  settings: emptySettings,
  rules,
  ...part,
});

describe("rules", () => {
  it("reads as a sentence, and says what's still to choose", () => {
    const ask = rule({ action: "ask", to: "Case leads", wait: "1 day" });
    expect(ruleText(ask, policy([ask], { scope: "agents" }))).toBe(
      "When any agent uses Update a case in Case system, ask Case leads first. If nobody answers within 1 day, the request expires.",
    );
    expect(missingFrom(rule({ target: "", action: "" }))).toEqual(["a tool", "what happens"]);
  });

  it("blocks before it asks, and checks other rules against a new model", () => {
    const update = {
      agent: "Intake agent",
      trigger: "tool",
      target: "Case system|Update a case",
      data: "Personal info",
    } as const;
    const ask = policy([rule({ action: "ask", to: "Case leads", wait: "1 day" })]);
    expect(answerTo(update, [ask], items)).toBe("Asks Case leads first");
    expect(answerTo(update, [ask, policy([rule({})])], items)).toBe("Blocked");

    const prompt = { ...update, trigger: "model", target: "Model Y" } as const;
    const move = policy([
      rule({ trigger: "model", target: "Model Y", action: "route", to: "Model X" }),
    ]);
    expect(answerTo(prompt, [move], items)).toBe("Uses Model X instead");
    const noX = policy([rule({ trigger: "model", target: "Model X" })]);
    expect(answerTo(prompt, [move, noX], items)).toBe("Blocked. Model X is not allowed either");
  });

  it("applies to the agents it covers, and no others", () => {
    const vendors = policy([rule({ target: ANY })], { scope: "vendor" });
    expect(coveredAgents(vendors, items)).not.toContain("Intake agent");
    expect(coveredAgents({ scope: "some", agents: ["Intake agent"] }, items)).toEqual([
      "Intake agent",
    ]);
  });

  it("fails a check for a group nobody is in, or a name Auro doesn't have", () => {
    const problems = (one: PolicyContent) =>
      checksOf(one, items).flatMap(({ problem }) => problem ?? []);
    expect(problems(policy([rule({})]))).toEqual([]);
    expect(problems(policy([rule({ action: "ask", to: "Night cover", wait: "1 day" })]))).toEqual([
      "Night cover has no people in it, so nobody could approve.",
    ]);
    expect(problems(policy([rule({ target: "Payments|Pay" })]))).toEqual([
      "Not in this Auro: Pay in Payments.",
    ]);
  });

  it("doesn't mark every rule changed when only who it applies to changes", () => {
    const before = policy([rule({})]);
    expect(diffOf(before, { ...before, scope: "agents" })).toEqual([
      { when: "before", text: "Applies to: Any agent or vendor agent" },
      { when: "after", text: "Applies to: Any agent" },
    ]);
  });
});

describe("the demo service", () => {
  let service: DemoService;
  beforeEach(() => {
    service = createDemoService();
  });
  const load = () => service.load();

  it("adds a policy with who did it and why, and refuses a name that's taken", async () => {
    const id = await service.addPolicy({ ...policy([rule({})]), mode: "record" }, "Megan", "Try");
    const { policies } = await load();
    expect(policies[0]).toMatchObject({ id, version: 1, mode: "record" });
    expect(policies[0]?.history[0]).toMatchObject({ who: "Megan", why: "Try" });
    await expect(
      service.addPolicy({ ...policy([rule({})], { name: "TEST" }), mode: "off" }, "Megan", "Again"),
    ).rejects.toThrow("Another policy already has this name.");
  });

  it("keeps what a change replaced, and refuses one that changes nothing", async () => {
    const id = "case-updates-need-approval";
    const find = async () => (await load()).policies.find((one) => one.id === id);
    const before = await find();
    if (!before) throw new Error("the demo has no such policy");
    await expect(service.changePolicy(id, before, "Megan", "x")).rejects.toThrow("Nothing has");
    await service.changePolicy(id, { ...before, scope: "all" }, "Megan", "Wider");
    const after = await find();
    expect(after?.version).toBe(before.version + 1);
    expect(after?.history[0]?.diff).toHaveLength(2);
  });

  it("changes what agents may do only once a policy is on", async () => {
    const { policies } = await load();
    const off = policies.find((one) => one.id === "no-case-files-sent");
    if (!off) throw new Error("the demo has no such policy");
    expect(effectOf(off, false, { policies, items })).toEqual([]);
  });

  it("applies to a tool when any of its kinds of data match", () => {
    const both = items.map((item) =>
      item.connection
        ? {
            ...item,
            connection: {
              ...item.connection,
              tools: item.connection.tools.map((tool) =>
                tool.name === "Update a case"
                  ? { ...tool, data: ["Personal info", "Internal"] }
                  : tool,
              ),
            },
          }
        : item,
    );
    const block = policy([rule({ data: "Internal" })]);
    const lines = effectOf(block, true, { policies: [], items: both }).map((one) =>
      doingText(one.doing),
    );
    expect(lines).toContain("Intake agent uses Update a case in Case system, with Internal");
    expect(lines.filter((line) => line.includes("Personal info"))).toEqual([]);
    expect(effectOf(block, true, { policies: [], items })).toEqual([]);
  });
});

describe("the trail", () => {
  it("has one record for each ID, newest first, and none from the future", async () => {
    const trail = trailOf(await createDemoService().load(), demoState());
    expect(new Set(trail.map((record) => record.id)).size).toBe(trail.length);
    const times = trail.map((record) => record.at);
    expect(times).toEqual([...times].sort().reverse());
    expect(times[0]?.localeCompare(new Date().toISOString())).toBeLessThanOrEqual(0);
  });

  it("holds the same records each time it's made, as an evidence pack needs", async () => {
    const now = Date.parse("2026-12-30T05:00:00Z");
    const ids = async () =>
      trailOf(await createDemoService(now).load(), demoState(now)).map((record) => record.id);
    expect(await ids()).toEqual(await ids());
  });

  it("names a new rules version after each change to a policy", async () => {
    const { policies } = await createDemoService().load();
    const day = 24 * 60 * 60_000;
    const at = (days: number) => new Date(Date.now() - days * day).toISOString();
    expect(rulesVersionAt(policies, at(1))).toBe(rulesVersionAt(policies, at(2)));
    expect(rulesVersionAt(policies, at(1))).not.toBe(rulesVersionAt(policies, at(100)));
  });

  it("puts only a pack's own days and policy in it, and counts each action once", async () => {
    const state = await createDemoService().load();
    const trail = trailOf(state, demoState());
    const one = state.packs.find((pack) => pack.policy && pack.status === "ready");
    if (!one) throw new Error("the demo has no pack for one policy");
    const records = packRecords(one, trail);
    expect(records.length).toBeGreaterThan(0);
    for (const record of records) {
      expect(record.policyId).toBe(one.policy?.id);
      expect(record.at.slice(0, 10) >= one.from && record.at.slice(0, 10) <= one.to).toBe(true);
      expect(isAction(record)).toBe(true);
    }
    expect(countResults(records).all).toBe(records.filter((record) => !record.isRepeat).length);
  });

  it("gives each item its uses", async () => {
    const uses = await loadUses(demoState());
    expect(uses.get("intake-agent")?.length).toBeGreaterThan(100);
    expect(uses.get("repairs-triage")?.some((use) => use.person)).toBe(false);
    expect(uses.get("doc-scan-client")?.every((use) => use.isRefused)).toBe(true);
  });
});
