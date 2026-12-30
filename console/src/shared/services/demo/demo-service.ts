import { RefusedError } from "../../utils/refusal";
import type { AccessItem } from "../access/access-types";
import { demoState } from "../access/demo-data";
import { demoPacks } from "./demo-packs";
import { demoPolicies } from "./demo-policies";
import { diffOf } from "./policy-rules";
import type { DemoPolicy, PolicyChange, PolicyContent, PolicyMode } from "./policy-types";
import { madeUpActions } from "./trail-records";
import type { ConsoleEvent, DemoPack, TrailRecord } from "./trail-types";

export type DemoRecords = {
  policies: DemoPolicy[];
  /** Newest first. */
  packs: DemoPack[];
  /** What agents did, newest first. The requests of the last few days are Access Control's. */
  actions: TrailRecord[];
  events: ConsoleEvent[];
};

export const modeLabels: Record<PolicyMode, string> = {
  on: "On",
  record: "Record only",
  off: "Off",
};

export type NewPolicy = PolicyContent & {
  mode: PolicyMode;
  libraryId?: string;
  isFromFile?: boolean;
  law?: string;
  /** The policy it was copied from. */
  copyOf?: string;
};

/** A change to the demo's records that was refused. */
export class DemoError extends RefusedError {
  override name = "DemoError";
}

const buildingMs = 2_600;

function addedText({ mode, libraryId, isFromFile, copyOf }: NewPolicy) {
  const how = libraryId
    ? "from the Auro library"
    : isFromFile
      ? "from a policy file"
      : copyOf
        ? `as a copy of ${copyOf}`
        : "with the form";
  return `Added ${how}, as ${modeLabels[mode]}`;
}

/**
 * What the demo has and the API doesn't yet: policies that can be written, evidence
 * packs that can be made, and the record of both. It's kept in memory, as Access
 * Control's data is, so a reload starts it again.
 */
export function createDemoService(now = Date.now()) {
  const policies = demoPolicies(now);
  let state: DemoRecords = {
    policies,
    packs: demoPacks(demoState(now).items, policies, now),
    actions: madeUpActions(now),
    events: [],
  };
  let count = 0;
  const nextId = (prefix: string) => `${prefix}-${Date.now().toString(36)}-${++count}`;
  const change = (what: string, who: string, why: string, diff?: PolicyChange["diff"]) => ({
    id: nextId("change"),
    what,
    who,
    at: new Date().toISOString(),
    why,
    ...(diff ? { diff } : {}),
  });
  const policyWith = (id: string) => {
    const policy = state.policies.find((one) => one.id === id);
    if (!policy)
      throw new DemoError(
        "This policy is gone",
        "Close this panel to see the policies that are left.",
      );
    return policy;
  };
  const replacePolicy = (next: DemoPolicy) => {
    state = {
      ...state,
      policies: state.policies.map((one) => (one.id === next.id ? next : one)),
    };
  };
  const addEvent = (event: Omit<ConsoleEvent, "at">) => {
    state = { ...state, events: [{ ...event, at: new Date().toISOString() }, ...state.events] };
  };

  return {
    async load() {
      if (state.packs.some((pack) => pack.readyAt !== undefined && pack.readyAt <= Date.now())) {
        state = {
          ...state,
          packs: state.packs.map((pack) => {
            if (pack.readyAt === undefined || pack.readyAt > Date.now()) return pack;
            const { readyAt: _, ...done } = pack;
            return { ...done, status: "ready" };
          }),
        };
      }
      return state;
    },

    async addPolicy(draft: NewPolicy, who: string, why: string) {
      const isTaken = state.policies.some(
        (one) => one.name.toLowerCase() === draft.name.toLowerCase(),
      );
      if (isTaken)
        throw new DemoError("Another policy already has this name.", "Choose another name.");
      const { copyOf: _, ...content } = draft;
      const policy: DemoPolicy = {
        ...content,
        id: draft.libraryId ?? nextId("policy"),
        version: 1,
        activity: draft.mode === "off" ? "Nothing. It is off" : "Nothing yet",
        history: [change(addedText(draft), who, why)],
      };
      state = { ...state, policies: [policy, ...state.policies] };
      return policy.id;
    },

    async changePolicy(id: string, content: PolicyContent, who: string, why: string) {
      const policy = policyWith(id);
      const isTaken = state.policies.some(
        (one) => one.id !== id && one.name.toLowerCase() === content.name.toLowerCase(),
      );
      if (isTaken)
        throw new DemoError("Another policy already has this name.", "Choose another name.");
      const diff = diffOf(policy, content);
      if (diff.length === 0) {
        throw new DemoError(
          "Nothing has changed, so there is nothing to save.",
          "Change something first.",
        );
      }
      replacePolicy({
        ...policy,
        ...content,
        version: policy.version + 1,
        history: [change("Changed", who, why, diff), ...policy.history],
      });
      return id;
    },

    async setMode(id: string, mode: PolicyMode, who: string, why: string) {
      const policy = policyWith(id);
      const what = { on: "Switched on", record: "Changed to Record only", off: "Switched off" };
      const diff = [
        { when: "before", text: modeLabels[policy.mode] },
        { when: "after", text: modeLabels[mode] },
      ] as const;
      replacePolicy({
        ...policy,
        mode,
        activity: policy.mode === "off" ? "Nothing yet" : policy.activity,
        history: [change(what[mode], who, why, [...diff]), ...policy.history],
      });
    },

    /** Starts a pack. It's ready a moment later. */
    async addPack(
      pack: Pick<DemoPack, "from" | "to" | "policy"> & { items: AccessItem[] },
      who: string,
    ) {
      const id = nextId("pack");
      const made: DemoPack = {
        ...pack,
        id,
        createdAt: new Date().toISOString(),
        createdBy: who,
        status: "building",
        readyAt: Date.now() + buildingMs,
        policies: state.policies,
      };
      state = { ...state, packs: [made, ...state.packs] };
      return id;
    },

    async retryPack(id: string, items: AccessItem[], who: string) {
      state = {
        ...state,
        packs: state.packs.map((pack) =>
          pack.id === id
            ? {
                ...pack,
                createdAt: new Date().toISOString(),
                createdBy: who,
                status: "building",
                readyAt: Date.now() + buildingMs,
                items,
                policies: state.policies,
              }
            : pack,
        ),
      };
    },

    async log(event: Omit<ConsoleEvent, "at">) {
      addEvent(event);
    },
  };
}

export type DemoService = ReturnType<typeof createDemoService>;

let shared: DemoService | undefined;
/** The one the console uses. Made on first use, since the product never needs its records. */
export function demoService() {
  shared ??= createDemoService();
  return shared;
}
