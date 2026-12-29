import {
  ANY,
  type BuiltRule,
  type LibraryPolicy,
  type PolicySettings,
  type RuleAction,
} from "./policy-types";

export const emptySettings: PolicySettings = { country: "", tool: "", group: "", wait: "1 day" };

/** A rule with nothing chosen but what it watches. */
export function blankRule(id: string): BuiltRule {
  return { id, trigger: "tool", target: "", data: "", action: "", to: "", wait: "" };
}

const built = (id: string, rule: Partial<BuiltRule>): BuiltRule => ({ ...blankRule(id), ...rule });
const fixed = (
  id: string,
  action: RuleAction,
  sentence: string,
  check?: BuiltRule["check"],
): BuiltRule => ({ ...blankRule(id), action, fixed: sentence, ...(check ? { check } : {}) });

/** Auro's ready-made policies. */
export const library: LibraryPolicy[] = [
  {
    id: "privacy-act-starter",
    name: "Privacy Act starter",
    purpose: "Basic limits on personal information for agents and vendor agents.",
    scope: "all",
    needs: [],
    law: "Privacy Act",
    rules: () => [
      fixed("privacy-1", "block", "A vendor agent acts only for a person."),
      fixed(
        "privacy-2",
        "flag",
        "A vendor agent may not send personal information outside your organization.",
      ),
      fixed(
        "privacy-3",
        "flag",
        "A vendor agent may not read sources that hold personal information.",
        { kind: "vendor-reads-personal" },
      ),
      fixed("privacy-4", "flag", "A data source has a named owner before a vendor agent reads it."),
    ],
  },
  {
    id: "approved-models",
    name: "Approved models",
    purpose:
      "Agents use only models you have approved, and personal information stays in your country.",
    scope: "all",
    needs: ["country"],
    rules: ({ country }) => [
      fixed(
        "models-1",
        "block",
        "A model is used only while it is approved, and only for the kinds of data it is approved for.",
      ),
      fixed(
        "models-2",
        "block",
        `Personal information goes only to models hosted in ${country || "your country"}.`,
        country ? { kind: "hosted-in", country } : undefined,
      ),
    ],
  },
  {
    id: "ask-before-changes",
    name: "Ask before changing records",
    purpose: "A person approves before an agent uses a tool that changes something.",
    scope: "all",
    needs: ["tool", "group", "wait"],
    rules: ({ tool, group, wait }) => [
      built("ask-1", { target: tool, action: "ask", to: group, wait: wait || "1 day" }),
    ],
  },
  {
    id: "hide-personal-information",
    name: "Hide personal information",
    purpose: "Takes personal information out of prompts before they reach a model.",
    scope: "all",
    needs: [],
    rules: () => [
      built("hide-1", { trigger: "model", target: ANY, data: "Personal info", action: "hide" }),
    ],
  },
  {
    id: "card-data",
    name: "Keep card data out of AI",
    purpose: "Stops prompts and tools that hold card data.",
    scope: "all",
    needs: [],
    rules: () => [
      built("card-1", { trigger: "model", target: ANY, data: "Card data", action: "block" }),
      built("card-2", { target: ANY, data: "Card data", action: "block" }),
    ],
  },
  {
    id: "health-information",
    name: "Health information",
    purpose: "Keeps health information out of models, and out of agents' tools.",
    scope: "all",
    needs: [],
    rules: () => [
      built("health-1", { trigger: "model", target: ANY, data: "Health info", action: "block" }),
      built("health-2", { target: ANY, data: "Health info", action: "block" }),
    ],
  },
];

/** Groups that can approve, with who is in each. */
export const approverGroups: Record<string, string[]> = {
  "Case leads": ["Jordan Blake", "Laura Bennett", "Megan Carter"],
  "Finance leads": ["Adam Miller"],
  "Privacy office": ["Megan Carter", "Paige Nelson"],
  "Night cover": [],
};

/** Every model agents can ask for, and where it's hosted. */
export const modelCountries: Record<string, string> = {
  "Model X": "United States",
  "Model Y": "Canada",
};

/** The data sources vendor agents read, and the kind of data each holds. */
export const dataSources: Record<string, string> = {
  "Applicant files": "Personal info",
  "Letter templates": "Internal",
  "Tenant handbook": "Public",
};

/** Which vendor agent reads what, by item id. */
export const vendorReads: [itemId: string, source: string][] = [
  ["applicant-helper", "Applicant files"],
  ["m365-copilot", "Tenant handbook"],
  ["waitlist-letters", "Letter templates"],
];

export const waits = ["1 hour", "4 hours", "1 day", "3 days", "7 days"];
