import { emptySettings, library } from "./policy-library";
import {
  type BuiltRule,
  type DemoPolicy,
  type PolicyChange,
  type PolicySettings,
  Scope,
} from "./policy-types";

// The made-up client's own policies. Times count back from now.

const day = 24 * 60 * 60_000;

function fromLibrary(id: string, settings: Partial<PolicySettings> = {}) {
  const source = library.find((one) => one.id === id);
  if (!source) throw new Error(`The library has no policy called ${id}.`);
  const all = { ...emptySettings, ...settings };
  return {
    id,
    libraryId: id,
    name: source.name,
    purpose: source.purpose,
    scope: source.scope,
    agents: [],
    settings: all,
    rules: source.rules(all),
    ...(source.law ? { law: source.law } : {}),
  };
}

const onTool = (id: string, target: string, rest: Partial<BuiltRule>): BuiltRule => ({
  id,
  trigger: "tool",
  target,
  data: "",
  action: "",
  to: "",
  wait: "",
  ...rest,
});

export function demoPolicies(now = Date.now()): DemoPolicy[] {
  const change = (
    policy: string,
    days: number,
    what: string,
    who: string,
    why: string,
    diff?: PolicyChange["diff"],
  ): PolicyChange => {
    // At some time in the working day, since a person made it.
    const at = new Date(now - days * day);
    at.setHours(9 + (days % 8), (days * 13) % 60, 0, 0);
    return {
      id: `${policy}-${days}`,
      what,
      who,
      at: at.toISOString(),
      why,
      ...(diff ? { diff } : {}),
    };
  };
  return [
    {
      ...fromLibrary("privacy-act-starter"),
      mode: "on",
      version: 1,
      activity: "Flagged 3 actions",
      history: [
        change(
          "privacy",
          47,
          "Switched on",
          "Megan Carter",
          "No surprises in two weeks of Record only.",
          [
            { when: "before", text: "Record only" },
            { when: "after", text: "On" },
          ],
        ),
        change(
          "privacy",
          61,
          "Added from the Auro library, as Record only",
          "Megan Carter",
          "Starting point for all agents.",
        ),
      ],
    },
    {
      ...fromLibrary("approved-models", { country: "Canada" }),
      mode: "on",
      version: 1,
      activity: "Blocked 2 actions",
      history: [
        change(
          "models",
          57,
          "Added from the Auro library, as On",
          "Megan Carter",
          "Agreed with the privacy office.",
        ),
      ],
    },
    {
      id: "case-updates-need-approval",
      name: "Case updates need approval",
      purpose: "A case lead checks before any agent changes a case.",
      scope: Scope.agents,
      agents: [],
      settings: emptySettings,
      rules: [
        onTool("cases-1", "Case system|Update a case", {
          action: "ask",
          to: "Case leads",
          wait: "1 day",
        }),
      ],
      mode: "on",
      version: 2,
      activity: "Asked a person 3 times",
      history: [
        change(
          "cases",
          50,
          "Changed who it applies to",
          "Megan Carter",
          "Any new agent should follow this too.",
          [
            { when: "before", text: "Applies to: Intake agent" },
            { when: "after", text: "Applies to: Any agent" },
          ],
        ),
        change(
          "cases",
          203,
          "Added with the form, as On",
          "Megan Carter",
          "The case team asked for a check before each change.",
        ),
      ],
    },
    {
      ...fromLibrary("hide-personal-information"),
      mode: "record",
      version: 1,
      activity: "Would have hidden information in 128 prompts",
      history: [
        change(
          "hide",
          21,
          "Added from the Auro library, as Record only",
          "Megan Carter",
          "See how often it happens first.",
        ),
      ],
    },
    {
      id: "no-case-files-sent",
      name: "No case files sent by agents",
      purpose: "Only people send a case file to someone outside the agency.",
      scope: Scope.agents,
      agents: [],
      settings: emptySettings,
      rules: [onTool("files-1", "Case system|Send a case file", { action: "block" })],
      mode: "off",
      version: 1,
      activity: "Nothing. It is off",
      history: [
        change(
          "files",
          28,
          "Switched off",
          "Megan Carter",
          "The case team wants to try sending files with an agent in the new year.",
          [
            { when: "before", text: "On" },
            { when: "after", text: "Off" },
          ],
        ),
        change(
          "files",
          39,
          "Added with the form, as On",
          "Megan Carter",
          "Asked for by the privacy office.",
        ),
      ],
    },
  ];
}
