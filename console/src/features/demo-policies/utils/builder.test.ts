import { beforeAll, describe, expect, it } from "vitest";
import { demoState } from "../../../shared/services/access/demo-data";
import { createDemoService } from "../../../shared/services/demo/demo-service";
import { blankRule } from "../../../shared/services/demo/policy-library";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import {
  changeDraft,
  changeRule,
  copyDraft,
  type Draft,
  leaveStep,
  libraryDraft,
  matchName,
  namesToMatch,
  newDraft,
  newPolicyOf,
  type Records,
  saveProblem,
  stepsOf,
} from "./draft";
import { policyFile, readPolicyFile, sampleFile } from "./policy-file";
import { validatePolicySearch } from "./search-params";

let records: Records;
const policyNamed = (id: string): DemoPolicy => {
  const policy = records.policies.find((one) => one.id === id);
  if (!policy) throw new Error(`the demo has no ${id}`);
  return policy;
};
const asDraft = (next: Draft | string): Draft => {
  if (typeof next === "string") throw new Error(next);
  return next;
};
beforeAll(async () => {
  records = {
    policies: (await createDemoService().load()).policies,
    items: demoState().items,
  };
});

describe("the builder's steps", () => {
  it("follow how the policy starts", () => {
    expect(stepsOf(newDraft({ start: "library" }))).toEqual([
      "start",
      "settings",
      "check",
      "review",
    ]);
    expect(stepsOf(copyDraft(policyNamed("approved-models"), records.policies))[0]).toBe("name");
    expect(stepsOf(changeDraft(policyNamed("approved-models")))).toEqual([
      "settings",
      "check",
      "review",
    ]);
  });

  it("don't go on without what they need", () => {
    expect(leaveStep("start", newDraft(), records)).toBe("Choose how to start.");
    const taken = newDraft({ name: " approved MODELS ", purpose: "x" });
    expect(leaveStep("name", taken, records)).toBe("Another policy already has this name.");
    expect(leaveStep("rules", newDraft(), records)).toBe("Finish the rules marked below.");
    expect(leaveStep("who", newDraft({ scope: "some" }), records)).toBe(
      "Choose at least one agent.",
    );
    const asking = libraryDraft(newDraft({ start: "library" }), "ask-before-changes");
    expect(leaveStep("settings", asking, records)).toBe("Fill in every setting to go on.");
  });

  it("let a policy being changed keep its own name", () => {
    const draft = changeDraft(policyNamed("case-updates-need-approval"));
    expect(leaveStep("name", draft, records)).toEqual(draft);
  });
});

describe("saving", () => {
  it("needs a change and a reason", () => {
    const draft = changeDraft(policyNamed("case-updates-need-approval"));
    expect(saveProblem(draft, records)).toBe("Nothing has changed, so there is nothing to save.");
    const wider: Draft = { ...draft, scope: "all" };
    expect(saveProblem(wider, records)).toBe("Say why. It is kept in the audit log.");
    expect(saveProblem({ ...wider, why: "Wider" }, records)).toBeUndefined();
  });

  it("won't leave a live policy failing a check", () => {
    const draft = changeDraft(policyNamed("case-updates-need-approval"));
    const rules = draft.rules.map((rule) => ({ ...rule, to: "Night cover" }));
    expect(saveProblem({ ...draft, rules, why: "x" }, records)).toMatch(/^This policy is On/);
  });

  it("saves a new policy that fails a check as Off, whatever was chosen", () => {
    const draft = newDraft({ start: "own", name: "A", mode: "on" });
    expect(newPolicyOf(draft, records.items).mode).toBe("off");
  });

  it("numbers a second copy", () => {
    const policy = policyNamed("approved-models");
    const copy = { ...policy, id: "copy", name: "Copy of Approved models" };
    expect(copyDraft(policy, [...records.policies, copy]).name).toBe("Copy of Approved models 2");
  });
});

describe("changing a rule", () => {
  const ask = {
    ...blankRule("r"),
    target: "Case system|*",
    action: "ask",
    to: "Case leads",
  } as const;

  it("clears what no longer fits", () => {
    expect(changeRule(ask, { trigger: "read" })).toMatchObject({
      target: "",
      action: "flag",
      to: "",
    });
    expect(changeRule(ask, { action: "block" })).toMatchObject({ to: "", wait: "" });
  });

  it("hides personal information only", () => {
    const hide = changeRule(
      { ...blankRule("r"), trigger: "model", target: "*" },
      { action: "hide" },
    );
    expect(hide.data).toBe("Personal info");
    expect(changeRule(hide, { data: "Internal" }).action).toBe("");
  });
});

describe("a policy file", () => {
  it("reads back as the policy it came from", () => {
    for (const { name, purpose, scope, agents, rules, ...rest } of records.policies) {
      const read = readPolicyFile(policyFile({ name, purpose, scope, agents, rules, ...rest }));
      if ("problem" in read) throw new Error(read.problem);
      expect(read.policy).toMatchObject({ name, purpose, scope, agents });
      expect(read.policy.rules.map(({ id: _, ...rule }) => rule)).toEqual(
        rules.map(({ id: _, ...rule }) => rule),
      );
    }
  });

  const line = (rules: unknown[], more = {}) =>
    JSON.stringify({ auro: "policy", version: 1, name: "X", scope: "all", rules, ...more });

  it.each([
    ["hello", "This isn't an Auro policy file."],
    ['{"auro":"policy",', "This file is damaged, so Auro can't read it. Export it again."],
    [line([]), "This isn't an Auro policy file."],
    [line([{ fixed: "Every agent may do anything." }]), "Auro doesn't know rule 1 in this file."],
    // Auro can't stop a read, so a file can't say it does.
    [
      line([{ trigger: "read", target: "*", action: "block" }]),
      "Auro doesn't know rule 1 in this file.",
    ],
  ])("refuses %s", (text, problem) => {
    expect(readPolicyFile(text)).toEqual({ problem });
  });

  it("asks what each unknown name is here, and passes once they're matched", () => {
    const start = newDraft({ start: "file", fileText: sampleFile() });
    let draft = asDraft(leaveStep("file", start, records));
    const names = namesToMatch(draft, records.items);
    expect(names).toEqual([
      { kind: "tool", name: "Payments|Make a payment" },
      { kind: "group", name: "Payments team" },
    ]);
    expect(newPolicyOf({ ...draft, mode: "on" }, records.items).mode).toBe("off");
    const [tool, group] = names;
    if (!tool || !group) throw new Error("the sample has two unknown names");
    draft = matchName(draft, tool, "Case system|Update a case");
    draft = matchName(draft, group, "Finance leads");
    expect(newPolicyOf({ ...draft, mode: "on" }, records.items)).toMatchObject({
      mode: "on",
      isFromFile: true,
    });
  });

  it("marks a name that's taken", () => {
    const fileText = policyFile(policyNamed("approved-models"));
    const draft = asDraft(leaveStep("file", newDraft({ start: "file", fileText }), records));
    expect(draft.name).toBe("Approved models (added)");
  });
});

describe("validatePolicySearch", () => {
  it("opens the builder only with what it needs", () => {
    expect(validatePolicySearch({ build: "change" })).toEqual({});
    expect(validatePolicySearch({ build: "change", policy: "a", view: "log" })).toEqual({
      build: "change",
      policy: "a",
    });
    expect(validatePolicySearch({ build: "new", library: "card-data" })).toEqual({
      build: "new",
      library: "card-data",
    });
    expect(validatePolicySearch({ policy: "../x", mode: "maybe", q: 365 })).toEqual({ q: "365" });
  });
});
