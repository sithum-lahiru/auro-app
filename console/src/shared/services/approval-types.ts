// The contract's approval types and values, re-exported so shared Views,
// constants and utils name them without importing the generated client (ADR-017).
export type { ApprovalSummary, Identification } from "../api/model";
export { ApprovalStatus } from "../api/model";

/** What an approver can decide in the console. */
export type DecisionChoice = "approve" | "deny";
