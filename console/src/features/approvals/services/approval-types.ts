// The contract's types and values the approvals feature uses, re-exported so
// Views and utils name them without importing the generated client (ADR-017).
export type { ApprovalSummary } from "../../../shared/api/model";
export { ApprovalStatus } from "../../../shared/api/model";

/** What an approver can decide in the console. */
export type DecisionChoice = "approve" | "deny";
