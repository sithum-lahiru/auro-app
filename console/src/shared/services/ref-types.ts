// The contract's types that more than one feature shows, re-exported so shared
// Views and utils name them without importing the generated client (ADR-017).
export type { PrincipalRef, ResourceRef } from "../api/model";
export { Action, DecisionKind, EvidencePackStatus, PolicyOrigin, Result } from "../api/model";
