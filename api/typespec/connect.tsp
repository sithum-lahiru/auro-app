import "@typespec/http";
import "./vocab.tsp";
import "./common.tsp";
import "./http.tsp";

using Http;
using AuroHttp;

namespace Auro;

/** Which feed a run reads: connect.source.kind, without inventory. */
enum ConnectSourceKind { labels, interaction_export, audit }

enum ConnectRunStatus { running, succeeded, failed }

/** connect.interaction.status */
enum ConnectInteractionStatus { provisional, confirmed, unmatched, unverified }

/** Opens a run. The source is created on first use, keyed by vendor, kind and account. */
model ConnectRunCreate {
  /** The adapter key, such as `microsoft`. */
  @pattern("^[a-z][a-z0-9-]{0,63}$")
  vendor: string;

  kind: ConnectSourceKind;

  /** The vendor account, such as a tenant id. */
  @minLength(1)
  @maxLength(256)
  accountRef: string;
}

model ConnectRun {
  id: uuid;
  sourceId: uuid;
  kind: ConnectSourceKind;
  status: ConnectRunStatus;

  /** Where the source's last successful run got to. Absent on its first run. Opaque to the registry. */
  cursor?: string;

  startedAt: utcDateTime;
  finishedAt?: utcDateTime;
}

model ConnectLabel {
  /** The vendor's stable id. Never matched on the name. */
  @minLength(1)
  @maxLength(256)
  externalId: string;

  @maxLength(256)
  name?: string;

  priority?: int32;

  @maxLength(256)
  parentExternalId?: string;
}

/**
 * The account's whole label catalogue. A known label missing from it is retired.
 * Never empty: an empty answer from the vendor is far likelier a fault than an
 * account with no labels, and would retire the whole catalogue.
 */
model ConnectLabelBatch {
  @minItems(1)
  @maxItems(1000)
  labels: ConnectLabel[];
}

model ConnectLabelResult {
  upserted: int32;
  retired: int32;
}

/** A principal as the vendor names it: an issuer URI and the vendor's id (ADR-012). */
model ConnectActor {
  type: PrincipalType;

  @minLength(1)
  @maxLength(512)
  issuer: string;

  @minLength(1)
  @maxLength(512)
  subject: string;
}

/** Something the vendor's AI read. */
model ConnectItem {
  /** A stable reference Connect derives, such as a keyed hash of the file's SharePoint id, or of its URL without one. Never a name. */
  @minLength(1)
  @maxLength(128)
  ref: string;

  /** The resource it belongs to, when Connect's config maps it. */
  @pattern("^[a-z0-9][a-z0-9._-]{0,127}$")
  resourceKey?: string;

  /** The label id the vendor's audit says it carried when it was read. A file carries at most one sensitivity label. Audit runs only. */
  @minLength(1)
  @maxLength(256)
  labelAtRead?: string;

  /** The label id Connect saw when it looked the file up itself: every export item, and an audit item for a file the audit lists only in `Contexts`. */
  @minLength(1)
  @maxLength(256)
  labelAtCheck?: string;
}

model ConnectInteraction {
  /** The vendor's conversation id. */
  @minLength(1)
  @maxLength(256)
  threadRef: string;

  /** The vendor's id for the person's prompt. */
  @minLength(1)
  @maxLength(256)
  messageRef: string;

  occurredAt: utcDateTime;

  /** The vendor agent that acted, such as Microsoft 365 Copilot. */
  agent: ConnectActor;

  /** The person it acted for. */
  person?: ConnectActor;

  @maxItems(32)
  items: ConnectItem[];

  /**
   * The vendor's app the person used, such as `word` or `chat`, as Connect's own
   * fixed table names it. Never the vendor's raw value. Copied to the decision's
   * `refs.app_class`.
   */
  @pattern("^[a-z][a-z0-9_]{0,63}$")
  appClass?: string;
}

model ConnectInteractionBatch {
  @minItems(1)
  @maxItems(100)
  interactions: ConnectInteraction[];
}

model ConnectInteractionResult {
  threadRef: string;
  messageRef: string;
  interactionId: uuid;
  status: ConnectInteractionStatus;

  /**
   * The decision this batch wrote or found for the interaction. The nil UUID
   * means nothing has decided it yet: an export sent an audit's row whose
   * Decide failed or hasn't run. The audit's run decides it, or a later one if
   * its Decide failed.
   */
  decisionId: uuid;
}

model ConnectInteractionBatchResult {
  results: ConnectInteractionResult[];
}

model ConnectRunSucceed {
  /** Where the next run starts. Absent leaves the source's cursor as it was. */
  @maxLength(1024)
  cursorAfter?: string;

  @minValue(0)
  recordsRead: int32;
}

model ConnectRunFail {
  /** A stable code, such as microsoft_throttled. Never a message from the vendor. */
  @pattern("^[a-z][a-z0-9_]{0,63}$")
  code: string;

  @minValue(0)
  recordsRead?: int32;
}

/**
 * Connect's runs. Only Connect's service token is accepted here, and that
 * token is accepted nowhere else.
 */
@tag("Connect")
@useAuth(BearerAuth)
@route("connect-runs")
interface ConnectRuns {
  /** Opens a run. 409 `run-in-progress` while another run of the same source is running. */
  @post
  create(@body body: ConnectRunCreate): {
    @statusCode _: 201;
    @body body: ConnectRun;
  } | ProblemResponse;

  /** Replaces the account's label catalogue. Labels runs only, while running. */
  @route("{id}/labels")
  @put
  putLabels(@path id: uuid, @body body: ConnectLabelBatch): ConnectLabelResult | ProblemResponse;

  /** Records interactions and has each one decided. Export and audit runs only, while running. */
  @route("{id}/interactions")
  @put
  putInteractions(@path id: uuid, @body body: ConnectInteractionBatch): ConnectInteractionBatchResult | ProblemResponse;

  /** Closes a run as succeeded and moves the source's cursor. */
  @route("{id}/succeed")
  @post
  succeed(@path id: uuid, @body body: ConnectRunSucceed): ConnectRun | ProblemResponse;

  /** Closes a run as failed. The source's cursor stays where it was. */
  @route("{id}/fail")
  @post
  fail(@path id: uuid, @body body: ConnectRunFail): ConnectRun | ProblemResponse;
}
