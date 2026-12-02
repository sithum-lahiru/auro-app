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

/** The bot's reply when it is sent a card, a notice or a card's update. */
model CardDelivery {
  /**
   * False when the channel can't reach the person it's for, approver or
   * requester, as when they hold no identity it knows. For an update, false
   * when the channel can no longer change the card.
   */
  delivered: boolean;

  /** The channel's ids for what it sent, such as the conversation and the activity. Never content. */
  refs: Record<string>;
}

/**
 * What the registry sends the bot once an approval closes, for each card it
 * delivered, so the card shows the outcome in place of its buttons
 * (AURO-193). Answered with a CardDelivery. Metadata only
 * (ADR-022): names, keys and the outcome, never a tool's arguments, the
 * pending reason or the approver's note.
 */
model CardUpdate {
  notificationId: uuid;
  approvalId: uuid;

  /** The channel's ids for the card, as its CardDelivery gave them. */
  refs: Record<string>;

  /** approved, denied or expired. An update is never sent for any other status. */
  status: ApprovalStatus;

  /** Who decided, and when. Both absent when it expired. */
  decidedBy?: PrincipalRef;
  decidedAt?: utcDateTime;

  actor: PrincipalRef;
  onBehalfOf?: PrincipalRef;
  action: Action;
  resource?: ResourceRef;
  rule?: RuleRef;
}

/**
 * What the registry sends the bot once an approval that acted for a person is
 * decided, so that person knows to ask again (AURO-163). Sent once for each
 * approval, and answered with a CardDelivery. Metadata only (ADR-022): names,
 * keys and the outcome, never a tool's arguments or the approver's note.
 */
model RequesterNotice {
  noticeId: uuid;
  approvalId: uuid;

  /** Every identity the person holds. The bot uses the one its channel reaches. */
  recipient: IdentityRef[];

  /** approved or denied. A notice is never sent for any other status. */
  status: ApprovalStatus;

  decidedBy: PrincipalRef;
  decidedAt: utcDateTime;

  /** The agent whose call waited. */
  actor: PrincipalRef;

  action: Action;
  resource?: ResourceRef;

  /** When asking again stops working: the approval token's expiry. Only when approved. */
  retryExpiresAt?: utcDateTime;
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
