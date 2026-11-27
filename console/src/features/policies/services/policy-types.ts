// The contract's types and values the policies feature uses, re-exported so
// Views name them without importing the generated client (ADR-017).
export type {
  ApplyRef,
  PolicyCounts,
  PolicyDetail,
  PolicyRule,
  PolicySummary,
} from "../../../shared/api/model";
export { Effect, PolicyOrigin, PolicyStatus } from "../../../shared/api/model";
