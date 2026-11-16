// The contract's types and values the decisions feature uses, re-exported so
// Views and utils name them without importing the generated client (ADR-017).
export type {
  ApprovalSummary,
  DecisionDetail,
  DecisionSummary,
  PrincipalRef,
  ResourceRef,
} from "../../../shared/api/model";
export { Action, DecisionKind, EntryPoint, Result } from "../../../shared/api/model";
