# Design: AURO-106 `delegated` in the request context

## Interfaces

```diff
 // What the Authorizer knows about the request. Every field is always sent,
 // empty when unset, so a rule never errors on a missing one.
+// delegated is true when the request acts for a person (on_behalf_of is set).
+// The Authorizer sets it; a caller never sends it.
 type request_context = {
   identification: String,
   purpose: String,
   data_classes: Set<data_class>,
-  approved: Bool
+  approved: Bool,
+  delegated: Bool
 };
```

Required, not `delegated?: Bool`, as the comment above it says: every field is always sent, so a rule never needs `context has delegated`.

Nothing validates the request context at runtime: cedar-go checks policies against the schema at load, not each request. So "required" holds because AURO-19's `Evaluate` always sets it, and this change's unit test checks the schema refuses a context without it.

## Test strategy

Unit tests in `make check`: `packs/packs_test.go`'s request context validates with `delegated` false, and fails without it, and `vendor-agents-act-for-a-person` joins the demo's rules that validate. No locked tests (T1).

## Rollout and rollback

Nothing on `develop` builds a Cedar request, so merging changes no running behaviour. AURO-19 merges `develop` and sets it. Rollback is one revert, before AURO-19's final PR.

## If this is wrong

If `delegated` ever goes missing from a request's context, cedar-go doesn't deny on its own. `context.delegated` errors, cedar-go skips `vendor-agents-act-for-a-person`, and `Authorize` returns whatever permit matches, so with `vendor-agents-read-for-a-person` loaded a vendor agent acting for no one is allowed, with one error in the diagnostics. This change's unit test wouldn't notice, because it checks the schema, not `Evaluate`.

What keeps it closed is AURO-19's "Errors deny", locked as "a rule that errors" (`TestErrorsDeny`): `Evaluate` turns any Cedar error into a deny with `evaluation_error`, as `packs/README.md` says too. Whoever changes how `Evaluate` builds the context leans on that guard.

How we'd know: AURO-19's locked "with and without a person" fails in CI first. In a running stack, every vendor-agent request denies with `evaluation_error`.

## Non-functional requirements

Performance, security, privacy and accessibility: N/A. One boolean in the schema, derived from what the Authorizer already authenticated (AURO-89 decision 7).

## I'm not sure about

- **What `delegated` means.** Today it's exactly "`on_behalf_of` is set". If the agent identity ADR (D-003) defines a delegation that doesn't name a person, what `delegated` means is revisited there.
