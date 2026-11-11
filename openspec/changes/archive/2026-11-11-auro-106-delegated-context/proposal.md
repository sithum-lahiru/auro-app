Tier: T1

# AURO-106: `delegated` in the Cedar schema's request context

Plane: AURO-106. Author: Sabesan (`sabesan`). Reviewer: Thahsan.

## Problem

AURO-19's starter pack forbids a vendor agent acting for no one, `forbid (principal is vendor_agent, action, resource) unless { context.delegated };` (#141, S2). `request_context` in `packs/auro.cedarschema` has no `delegated`, so that rule fails validation. AURO-19's plan puts shared schema on `develop` first, under its own ticket. Its final PR needs this, and its group 3 starts around 16 Nov without the fallback only if this is there.

Who has it: AURO-19 (Sabesan), whose final PR can't merge without it, and whose group 3 needs the fallback without it. AURO-107 (Sabesan) uses it too, if D-003 puts a person on the gateway token.

Tier T1, by exception (Thahsan, #141): one additive field, which only AURO-19's `Evaluate` sets, and AURO-19's locked "with and without a person" scenario pins what it drives.

## Non-goals

- Setting it. AURO-19's `Evaluate` sets it to `OnBehalfOf != nil`.
- The rule that reads it. That's AURO-19's `vendor-agents-act-for-a-person`.
- The `.proto` or `PolicyCase`. A caller never sends it: it follows from `on_behalf_of`.

## Blast radius

| Kind | Touched |
|---|---|
| Contracts | `packs/auro.cedarschema`'s `request_context` gains `delegated: Bool`. Nothing builds a Cedar request on `develop` yet |
| Specs | `decision-contract`'s "The Cedar schema guards every pack": the requirement's sentence, "the demo's rules validate" and "a request's context" (unit tests) |
| Tests | `packs/packs_test.go`'s demo rules, which gain `vendor-agents-act-for-a-person`, and its request context. AURO-89's locked vocabulary test reads only entity and action names, so it still passes |

About 20 changed lines, committed on this feature branch, with the final PR into `develop` as the one code review.

## Clashes with active plans

- **AURO-19** (Sabesan). It sets `delegated` in `Evaluate` and adds `vendor-agents-act-for-a-person`, after merging `develop`. Its locked "with and without a person" and "two forbids, no person and personal information" pass only once this is on `develop`.
- **AURO-107** (Sabesan, plan not up yet). Its D-003 risk adds a person's `call` grant `when { context.delegated }`.
- **AURO-89** (Thahsan, on `develop`). It wrote `request_context`. Its locked vocabulary test reads only entity and action names, so it still passes.
- No other active plan touches `packs/auro.cedarschema`.
