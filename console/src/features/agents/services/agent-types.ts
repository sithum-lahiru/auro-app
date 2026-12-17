// The contract's types and values the agents feature uses, re-exported so
// Views name them without importing the generated client (ADR-017).
export type {
  AgentSummary,
  AgentsListParams,
  McpServerSummary,
  PrincipalRef,
} from "../../../shared/api/model";
export { ObjectSource, PrincipalType } from "../../../shared/api/model";
