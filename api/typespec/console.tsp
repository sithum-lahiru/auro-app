import "@typespec/http";
import "./common.tsp";
import "./http.tsp";
import "./vocab.tsp";

using Http;
using AuroHttp;

namespace Auro;

/** decisions.decision.kind */
enum DecisionKind { decision, observation }

/** approvals.approval.status */
enum ApprovalStatus { pending, approved, denied, expired, cancelled }

/** evidence.pack.status */
enum EvidencePackStatus { queued, generating, ready, failed }

/** registry.policy.origin and registry.rule.origin: Auro's library, or the client's own. Not an object_source. */
enum PolicyOrigin { auro_default, custom }

/** registry.policy.status. not_applied is an Auro default the client hasn't adopted. */
enum PolicyStatus { active, not_applied, retired }

/** registry.rule.status. */
enum RuleStatus { active, retired }

/** A principal as the console names it. displayName is absent for an observed principal with no name. */
model PrincipalRef {
  id: uuid;
  type: PrincipalType;
  displayName?: string;
}

model ResourceRef {
  id: uuid;
  type: ResourceType;
  displayName?: string;
}

/** The winning rule. description is the plain-language line from the policy repo. */
model RuleRef {
  id: uuid;
  key: string;
  description?: string;
}

/** A registry group, by its key and display name. */
model GroupRef {
  id: uuid;
  key: string;
  displayName?: string;
}

model PolicyRef {
  id: uuid;
  key: string;
  name?: string;
  version?: string;
}

/** One row of the decision log, as a list shows it. Metadata only (ADR-022). */
model DecisionSummary {
  id: uuid;
  at: utcDateTime;
  entryPoint: EntryPoint;
  kind: DecisionKind;
  actor: PrincipalRef;
  onBehalfOf?: PrincipalRef;
  action: Action;
  resource?: ResourceRef;
  dataClasses: DataClass[];
  result: Result;
  reason: string;
  rule?: RuleRef;
  policy?: PolicyRef;
  approvalId?: uuid;
}

model DecisionDetail {
  ...DecisionSummary;
  identification: Identification;
  routedTo?: ResourceRef;
  applyId?: uuid;
  latencyMs?: int32;
  failure: boolean;

  /** Lower-case hex. Absent until V-001 fills the chain. */
  hash?: string;

  prevHash?: string;
  approval?: ApprovalSummary;

  /** Earlier rows of the same chain, oldest first: a superseded observation, or the pending row an approval closed. */
  history: DecisionSummary[];
}

model DecisionSummaryPage is Page<DecisionSummary>;

model ApprovalSummary {
  id: uuid;
  status: ApprovalStatus;
  requestedAt: utcDateTime;
  expiresAt: utcDateTime;
  decidedAt?: utcDateTime;
  decidedBy?: PrincipalRef;
  actor: PrincipalRef;
  onBehalfOf?: PrincipalRef;
  action: Action;
  resource?: ResourceRef;
  rule?: RuleRef;
  policy?: PolicyRef;
  pendingDecisionId?: uuid;

  /**
   * The gate's @approvers group, whose active people, less the actor and the
   * person acted for, made up the pool when the approval opened. Absent on an
   * approval opened before AURO-238.
   */
  approverGroup?: GroupRef;

  /**
   * Whether the person who asked can decide it now: it's pending, expiresAt
   * is after now, and they're an active person in its pool. A hint for
   * what to show. Approve and deny still check, and answer 403
   * not-an-approver or 409 if it no longer holds.
   */
  canDecide: boolean;
}

model ApprovalSummaryPage is Page<ApprovalSummary>;

model EvidencePack {
  id: uuid;
  packKey: string;
  periodStart: plainDate;
  periodEnd: plainDate;
  status: EvidencePackStatus;
  createdAt: utcDateTime;
  finishedAt?: utcDateTime;

  /** Lower-case hex, present when status is ready. */
  sha256?: string;
}

model EvidencePackPage is Page<EvidencePack>;

@route("decisions")
@tag("Decisions")
interface Decisions {
  /**
   * Newest first, by at then id. Only the latest row of each correction chain.
   * from defaults to 30 days before now, and to to now.
   */
  @get list(
    ...PageParams,
    @query entryPoint?: EntryPoint,
    @query result?: Result,
    @query kind?: DecisionKind,
    @query from?: utcDateTime,
    @query to?: utcDateTime,
  ): DecisionSummaryPage | ProblemResponse;

  @get @route("{id}") get(@path id: uuid): DecisionDetail | ProblemResponse;
}

@route("approvals")
@tag("Approvals")
interface Approvals {
  /**
   * Newest first, by requestedAt then id. One status, or several through
   * statuses: the Decided tab sends every status but pending, and All sends all
   * five. With neither, pending. status and statuses together are refused with
   * 400 invalid-request.
   */
  @get list(
    ...PageParams,
    @query status?: ApprovalStatus,
    @query(#{ explode: true }) statuses?: ApprovalStatus[],
  ): ApprovalSummaryPage | ProblemResponse;

  /**
   * Approves a pending approval, and issues the token its retry uses. Needs the
   * admin or approver role, and the caller in the approval's pool: 403
   * not-an-approver otherwise. 409 already-decided or expired.
   */
  @route("{id}/approve")
  @post
  approve(@path id: uuid, @body body: ApprovalDecision): ApprovalSummary | ProblemResponse;

  /** Denies a pending approval. The same rules as approve, and no token. */
  @route("{id}/deny")
  @post
  deny(@path id: uuid, @body body: ApprovalDecision): ApprovalSummary | ProblemResponse;
}

@route("evidence-packs")
@tag("Evidence")
interface EvidencePacks {
  /** Newest first, by createdAt then id. */
  @get list(...PageParams): EvidencePackPage | ProblemResponse;

  /** A ready pack as an attachment, after checking its SHA-256. A pack that isn't ready answers 409 not-ready. */
  @get @route("{id}/file") download(@path id: uuid): {
    @header contentType: "application/pdf";
    @header contentDisposition: string;
    @body file: bytes;
  } | ProblemResponse;
}

/** The apply that last wrote a row: which commit of which policy repository, and when (registry.apply). */
model ApplyRef {
  id: uuid;

  /** The policy repository, as config names it, such as northwind/policy. */
  repo?: string;

  /** What the apply asked for: a branch, tag or commit. */
  ref?: string;

  /** The commit applied, as lower-case hex. */
  commitSha: string;

  /** Absent while the apply runs. */
  finishedAt?: utcDateTime;
}

/** One policy, as a list shows it (registry.policy). */
model PolicySummary {
  id: uuid;
  key: string;
  name?: string;
  origin: PolicyOrigin;

  /** The number in the policy's YAML, shown as a label. */
  version?: string;

  /** The Auro library version a copy came from. Absent for a policy the client wrote. */
  baseVersion?: string;

  /** The regulations the policy maps to, such as Privacy Act. Empty when it names none. */
  mapsTo: string[];

  status: PolicyStatus;

  /** How many rules the policy holds. */
  ruleCount: int32;

  /** Absent when no apply has written the policy. */
  lastApply?: ApplyRef;
}

model PolicySummaryPage is Page<PolicySummary>;

/** One rule, as a policy holds it (registry.rule, through registry.policy_rule). */
model PolicyRule {
  id: uuid;
  key: string;

  /** Its place in the policy's file, from 1. Absent when the apply recorded none, as registry.policy_rule.position allows. */
  position?: int32;

  /** The rule's plain sentence, its `@rule` annotation, which reasons and evidence use. */
  description?: string;

  effect?: Effect;
  action?: Action;

  /** The rule's Cedar source, annotations included (ADR-031). */
  cedar?: string;

  /** How many active policies hold this rule, this one included when it's active. */
  activePolicyCount: int32;
}

model PolicyDetail {
  ...PolicySummary;

  /** In the policy's order: by position, then key, with a rule that has no position last. */
  rules: PolicyRule[];
}

/**
 * Decision counts over a range. Each counts the latest row of each correction
 * chain, as the decision list does, so a superseded observation isn't counted.
 */
model DecisionCounts {
  /** Every row, decisions and observations. */
  all: int32;

  /** Decisions whose result is deny. */
  blocked: int32;

  /** Decisions whose routedTo is set: a route rule sent the call to another resource. */
  rerouted: int32;

  /** Observations whose result is deny. */
  flagged: int32;

  /** Decisions whose result is pending: sent for approval. */
  pending: int32;
}

/**
 * Active principals, by type. Observed ones count. Auro's own principals don't:
 * the connect and teams-bot apps the registry makes for itself.
 */
model AiInUse {
  apps: int32;
  agents: int32;
  vendorAgents: int32;
}

/** Policies and their rules, as of now. */
model PolicyCounts {
  activeAuroDefault: int32;
  activeCustom: int32;

  /** Auro defaults the client hasn't adopted. */
  notApplied: int32;

  /** Distinct rules held by at least one active policy. */
  rulesInUse: int32;

  /** Distinct rules held by two or more active policies. */
  rulesShared: int32;
}

/** The Overview's numbers. The decision counts cover the request's [from, to), or its defaults. The rest are as of now. */
model Summary {
  decisions: DecisionCounts;

  /** Approvals pending now, whatever the range. */
  approvalsWaiting: int32;

  aiInUse: AiInUse;
  policies: PolicyCounts;
}

/** What this deployment calls itself. Set per deployment. */
model Deployment {
  /** The client organisation's display name, such as Northwind Housing Agency. Absent when the deployment sets none. */
  organisationName?: string;
}

@route("policies")
@tag("Policies")
interface Policies {
  /** Ordered by key. Every status, unless status names some. */
  @get list(
    ...PageParams,
    @query(#{ explode: true }) status?: PolicyStatus[],
  ): PolicySummaryPage | ProblemResponse;

  /** 404 not-found when no policy has the key, whatever its status. */
  @get @route("{key}") get(@path @maxLength(128) key: string): PolicyDetail | ProblemResponse;
}

/**
 * Counts for the Overview and the Policies screen. to defaults to now, and from
 * to 24 hours before to. A from that isn't before to, or a range longer than 31
 * days, is refused with 400 invalid-request.
 */
@route("summary")
@get
op getSummary(@query from?: utcDateTime, @query to?: utcDateTime): Summary | ProblemResponse;

/** The deployment's display values, for anyone with a role. */
@route("deployment")
@get
op getDeployment(): Deployment | ProblemResponse;

/** A policy that holds a rule, with the policy's own origin and status. */
model RulePolicy {
  ...PolicyRef;
  origin: PolicyOrigin;
  status: PolicyStatus;
}

/** One rule, as a list shows it (registry.rule). */
model RuleSummary {
  id: uuid;
  key: string;

  /** The rule's plain sentence, its `@rule` annotation, which reasons and evidence use. */
  description?: string;

  origin: PolicyOrigin;
  effect?: Effect;
  action?: Action;
  status: RuleStatus;

  /** Every policy that holds the rule, whatever the policy's status, ordered by key. Empty when none does. */
  policies: RulePolicy[];
}

model RuleSummaryPage is Page<RuleSummary>;

model RuleDetail {
  ...RuleSummary;

  /** The rule's Cedar source, annotations included (ADR-031). */
  cedar?: string;

  /** Absent when no apply has written the rule. */
  lastApply?: ApplyRef;
}

/** An agent or vendor agent in the registry (registry.principal). */
model AgentSummary {
  id: uuid;

  /** agent or vendor_agent. */
  type: PrincipalType;

  /** Absent for an observed agent with none. */
  key?: string;

  displayName?: string;

  /**
   * The subject of its earliest identity (registry.principal_identity), the client
   * id a way in names it by. Absent for one with no identity. It names an observed
   * agent, which has no key or name.
   */
  externalId?: string;

  /** Absent when the registry names no owner. */
  owner?: PrincipalRef;

  /** observed is an agent Auro has seen that nobody declared. */
  source: ObjectSource;

  /** When Auro first saw it. Absent for one it has never seen. */
  firstSeenAt?: utcDateTime;
}

model AgentSummaryPage is Page<AgentSummary>;

/** A system a gateway route exposes as MCP tools (registry.resource of type system, with registry.tool rows). */
model McpServerSummary {
  id: uuid;
  key?: string;
  displayName?: string;
  owner?: PrincipalRef;
  source: ObjectSource;

  /** How many of its active tools have a gateway route (a registry.tool row). */
  toolCount: int32;
}

model McpServerSummaryPage is Page<McpServerSummary>;

@route("rules")
@tag("Rules")
interface Rules {
  /**
   * Ordered by key. Every origin and status, unless origin or status names some.
   * policy keeps the rules that at least one of the named policies holds.
   */
  @get list(
    ...PageParams,
    @query(#{ explode: true }) origin?: PolicyOrigin[],
    @query(#{ explode: true }) status?: RuleStatus[],
    @query(#{ explode: true }) @maxItems(50) policy?: string[],
  ): RuleSummaryPage | ProblemResponse;

  /** 404 not-found when no rule has the key, whatever its status. */
  @get @route("{key}") get(@path @maxLength(128) key: string): RuleDetail | ProblemResponse;
}

@route("agents")
@tag("Agents")
interface Agents {
  /**
   * Active agents and vendor agents, ordered by key, then id, with an agent that
   * has no key last. Every source, unless source names some.
   */
  @get list(
    ...PageParams,
    @query(#{ explode: true }) source?: ObjectSource[],
  ): AgentSummaryPage | ProblemResponse;
}

@route("mcp-servers")
@tag("McpServers")
interface McpServers {
  /**
   * Active systems with at least one active tool that has a gateway route (a
   * registry.tool row), ordered by key, then id, with one that has no key last.
   */
  @get list(...PageParams): McpServerSummaryPage | ProblemResponse;
}
