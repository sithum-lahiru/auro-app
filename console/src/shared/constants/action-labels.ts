import type { Action } from "../services/ref-types";

/** What an actor did, in the past tense, as a decision or an approval shows it. */
export const actionLabels: Record<Action, string> = {
  invoke: "Invoked",
  read: "Read",
  write: "Wrote",
  call: "Called",
  export: "Exported",
};
