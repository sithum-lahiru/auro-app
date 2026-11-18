# ADR-032: Open Approvals in the Authorizer, and Retry by Approval

## Status

Accepted

## Date

2026-11-14

## Context

ADR-024 has the Authorizer answer `pending` with an approval id, and the agent retry with a single-use, expiring token. It left three things open:

- **How the approval is opened.** `docs/data-model.md` has the Authorizer ask the registry binary, which is two steps that can half-fail. AURO-18's decision 8 left that gap to the approvals tickets.
- **How an agent gets its token.** No channel exists to send it, and TM-RG-11 is open.
- **How Copilot Studio retries.** It can't send `x-auro-approval-token` at all, and Demo 1's pending beat runs through it.

AURO-28's plan has the detail.

## Decision

- **The Authorizer opens the approval and its pool in the pending decision's transaction.** `internal/approvals` holds the code, and `auro_authorizer` gains `INSERT` on `approvals.approval` and `approvals.approver`, and nothing more. Deciding, expiring, issuing the token and notifying stay in the registry binary.
- **The pool is the `@approvers` group's active people when the approval opens, less the actor and the person acted for.** With nobody left, the gate answers `unavailable`.
- **Approving issues one token row, valid for 15 minutes.** Its hash is of the approval id's canonical text, because that's what a retry presents.
- **A retry names its approval in `x-auro-approval-token`.** The Authorizer allows it once, only for the actor, person, action and resource the approval was opened for, while its token is live.
- **A retry with no header uses an approval only when exactly one fits.** That means exactly one approved approval, with a live token, for the same actor, person, action and resource. Two or more leave the call pending.
- **An approval covers who, what action and what resource, never the arguments.** Where a way in can see them, it records a keyed fingerprint of the arguments in `findings` on the pending call and on its retry, so evidence shows whether they matched. Enforcing a match comes later. Neither the fingerprint nor the arguments are ever shown on a card.
- **The registry, not the Authorizer, starts the follow-up work.** Expiry and notifications aren't jobs saved in the approval's transaction, because the Authorizer writes that transaction and has no grant on `jobs`. A notifier in the registry, on one replica at a time, finds new approvals by polling and works from `approvals.notification`. When `internal/jobs` exists, the notifier queues a job for each approval it finds, keyed by the approval id, and the rows stay the record of what was sent.
- **A channel's answer records the channel's own references to it, not a hash of its claims.** For Teams, these are the invoke activity's id and its conversation's id, beside the verb and the approver the bot verified.

This amends:
- **ADR-024,** which had the agent present a secret token, and had approvals opened inside the registry binary.
- **ADR-025,** which recorded a hash of the claims.
- **ADR-027,** which saved approval notifications and expiry as jobs in the approval's transaction.
- **`docs/data-model.md`:** its approvals section, its "Who writes what" table, and its note that expiry runs as a job.

## Rationale

- **One transaction.** An approval and its pending row commit together or not at all, so no approver ever sees an approval with no decision behind it. It also needs no new call or credential between the two binaries while TM-AZ-1 is open.
- **The approval id, not a secret.** No channel can carry a secret to an agent, and Copilot Studio couldn't present one. The id identifies the approval, and the binding to the signed-in actor and the request is what protects it.
- **One match or none.** A retry with no header must not use the wrong approval, so ambiguity stays pending rather than guessing.
- **Not the arguments, for now.** Copilot Studio rebuilds a tool call's arguments on each retry, so an exact match would put an approved call back to pending. Recording the fingerprint keeps the evidence honest until enforcing it is safe.
- **15 minutes.** Long enough for a person to ask the agent again, and short enough to limit what an approval can be used for.
- **References, not a hash.** Nothing keeps the claims a hash would be computed from, so nobody could ever recompute it. The channel's references point back into its own records.

## Consequences

- An approved retry may carry different arguments from the call that was approved. Someone who can drive the agent as a person, or content that steers it, can use that once, within 15 minutes. Thahsan accepted this for Demo 1 on 14 Nov.
- No way in records the fingerprint yet, so for Demo 1 evidence can't show whether an approved retry's arguments matched. AURO-149 adds it on the MCP route after the demo, and AURO-130 then enforces a match.
- Leaving out the person acted for means nobody can approve their own request, even inside the group (TM-RG-9).
- The actor's owner isn't left out, so an agent's owner can approve its writes. In Demo 1, Jordan owns the Applicant helper and is the only Finance lead, so leaving him out would empty the pool. Leaving the owner out whenever someone else remains is later work.
- Whether Microsoft's own audit can resolve an invoke activity's id is unchecked.
- A retry with no header stays pending while two approved, unused approvals fit it, until one of their tokens expires.
- TM-RG-11 closes: there's no secret to leak. TM-RG-4 rests on the binding check, which AURO-30 builds.
- A later change can issue a secret instead, and only what's hashed changes.

## Alternatives Considered

- **A registry API the Authorizer calls to open an approval:** rejected for the half-failure and the new credential.
- **A secret token sent to the agent:** rejected until a channel exists, such as MCP elicitation.
- **Binding the arguments now:** rejected for Demo 1, for the retry reason above.
- **A retry with no header using the oldest match:** rejected, because it can tie a write to the wrong approval.
