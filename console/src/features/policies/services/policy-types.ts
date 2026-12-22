import type { PolicySummary } from "../../../shared/api/model";

// The contract's types and values the policies feature uses, re-exported so
// Views name them without importing the generated client (ADR-017).
export type {
  ApplyRef,
  PolicyDetail,
  PolicyRule,
  PolicySummary,
} from "../../../shared/api/model";
export { Effect, PolicyOrigin, PolicyStatus } from "../../../shared/api/model";

/** A policy as a row. Astryx's Table takes a type, which the generated interface isn't. */
export type PolicyRow = Pick<PolicySummary, keyof PolicySummary>;
