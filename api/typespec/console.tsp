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
  /** Newest first, by requestedAt then id. */
  @get list(
    ...PageParams,
    @query status?: ApprovalStatus = ApprovalStatus.pending,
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
