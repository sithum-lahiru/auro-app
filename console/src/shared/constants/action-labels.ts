import type { Action } from "../services/ref-types";

/** What an actor did, in the past tense, for an action that happened. */
export const actionLabels: Record<Action, string> = {
  invoke: "Invoked",
  read: "Read",
  write: "Wrote",
  call: "Called",
  export: "Exported",
};

/** An action as a bare verb, for one that didn't happen ("Tried to export"). */
export const actionVerbs: Record<Action, string> = {
  invoke: "invoke",
  read: "read",
  write: "write",
  call: "call",
  export: "export",
};

/** The word between an action and its resource, for an action that needs one. */
export const actionPrepositions: Partial<Record<Action, string>> = {
  write: "to",
};
