import "@typespec/http";
import "./common.tsp";
import "./http.tsp";
import "./vocab.tsp";
import "./console.tsp";

using Http;
using AuroHttp;

namespace Auro;

/** What an approver may add when deciding in the console. */
model ApprovalDecision {
  /** The approver's own words, kept on the approval. Never sent to the agent or logged. */
  @maxLength(500)
  note?: string;
}

/** An identity as its issuer names it (ADR-012): the issuer URL, and the value of its subject claim. */
model IdentityRef {
  @maxLength(512)
  issuer: string;

  @maxLength(256)
  subject: string;
}

/**
 * The bot's answer to one card: who answered, as the bot verified them, and
 * the channel's own references to that answer, which its audit can resolve
 * (ADR-025, as ADR-032 amends it).
 */
model CardResponse {
  approver: IdentityRef;

  /** The channel's id for the answer it verified, such as the Teams invoke activity's id. */
  @minLength(1)
  @maxLength(256)
  answerRef: string;

  /** The channel's id for the conversation the card was in. */
  @minLength(1)
  @maxLength(256)
  conversationRef: string;

  @maxLength(500)
  note?: string;
}

/**
 * What the registry sends the bot, once for each approver. Metadata only
 * (ADR-022): names, keys and the rule's line, never a tool's arguments.
 */
model ApprovalCard {
  notificationId: uuid;
  approvalId: uuid;

  /** Every identity the approver holds. The bot uses the one its channel reaches. */
  recipient: IdentityRef[];

  actor: PrincipalRef;
  onBehalfOf?: PrincipalRef;
  action: Action;
  resource?: ResourceRef;
  rule?: RuleRef;

  /** The pending decision's reason: one plain sentence that names the rule. */
  reason: string;

  requestedAt: utcDateTime;
  expiresAt: utcDateTime;

  /** The console's inbox, which is the fallback when the channel fails (ADR-024). */
  inboxUrl: url;
}

/** The bot's reply when it is sent a card. */
model CardDelivery {
  /** False when the channel can't reach the approver, as when they hold no identity it knows. */
  delivered: boolean;

  /** The channel's ids for the card, such as the conversation and the activity. Never content. */
  refs: Record<string>;
}

/** The Teams bot's answers. Its token only, on the internal listener only. */
@route("approval-notifications")
@tag("ApprovalNotifications")
interface ApprovalNotifications {
  /**
   * Approves the approval this card was sent for, as the approver it was sent
   * to. 403 not-an-approver when the identity isn't theirs. 409 already-decided
   * or expired.
   */
  @route("{id}/approve")
  @post
  approve(@path id: uuid, @body body: CardResponse): ApprovalSummary | ProblemResponse;

  /** Denies, with the same rules. */
  @route("{id}/deny")
  @post
  deny(@path id: uuid, @body body: CardResponse): ApprovalSummary | ProblemResponse;
}
