# Packs

Policy packs are Cedar (ADR-029). This folder holds the kernel's schema, [auro.cedarschema](auro.cedarschema), which every pack is checked against at apply and in CI, `packs.go`, which embeds it in every binary that loads packs, and Auro's default packs, one folder each.

| Pack | Origin | Where | Rules |
|---|---|---|---|
| `privacy-act-starter` | `auro_default` | [privacy-act-starter/](privacy-act-starter/privacy-act-starter.cedar) | `vendor-agents-act-for-a-person`, `no-pii-export-by-vendor-agents`, `no-pii-reads-by-vendor-agents`, `reads-only-for-a-held-purpose` and the gates `case-writes-need-approval` and `case-updates-need-approval`. Each rule names agents or vendor agents itself, as the policy's scope does |
| `approved-models` | `auro_default` | [approved-models/](approved-models/approved-models.cedar) | The route `pii-to-approved-model` and `model-approval`, AURO-73's status rule, for every principal |
| `northwind-access` | `custom` | [demo/northwind/northwind-access.cedar](../demo/northwind/northwind-access.cedar) | The demo client's grants, `pii-stays-in-canada` and `case-files-stay-in-the-agency` |

A pack's key is its folder's name, or a client pack's file name. Each policy in a file is one `registry.rule`: its text, from its first annotation to the next policy, is the rule's `condition`. A comment between two policies stays in the file. `demo/northwind/seed.sql` holds a copy of every policy, and a unit test fails if a copy differs from its file.

The schema is ADR-009's closed vocabulary, value for value with `vocab.*`. A new type, action or data class is a migration first, then a line in the schema. An entity's id is its registry key, so a rule reads `resource == model::"model-y"`, and a data class is written `data_class::"pii"`, never as a string.

## Conventions

| Annotation | On | Means | `registry.rule` |
|---|---|---|---|
| `@id("<key>")` | Every policy | The rule's key, unique across every loaded pack | `key` |
| `@rule("<sentence>")` | Every policy | The plain-language line used in reasons and evidence | `description` |
| None | A `permit` | Allows, when no forbid matches | `effect = allow` |
| None | A `forbid` | Denies | `effect = deny` |
| `@outcome("pending")` | A `forbid` | Asks for approval instead of denying | `effect = require_approval` |
| `@approvers("<group key>")` and `@expires("<duration>")` | A `forbid` marked `@outcome("pending")`, which needs both | Who may decide, that group's members when the approval opens, and how long it waits, such as `"4h"` | In `condition` only |
| `@outcome("route")` and `@route_to("<model key>")` | A `forbid` scoped to `action == Action::"invoke"` and `resource is model` | Sends the request to that model | `effect = route` |

A pack is one `registry.policy`, and apply stores each policy's whole Cedar source in `registry.rule.condition`.

A rule that errors while it's evaluated, such as one reading an attribute an entity doesn't have, never counts as not matching. The whole request is denied with `evaluation_error`, so a broken forbid can't let a permit through.

## What the loader refuses

The loader refuses a whole ruleset, never a part, when a policy:

- has no `@id` or no `@rule`, or repeats an `@id`
- has an `@outcome` other than `pending` or `route`, or puts one on a permit
- has `@route_to` without `@outcome("route")`, or the reverse; routes outside an invoke-on-model scope; or routes to anything but a registered active model
- is a pending forbid without both `@approvers` and `@expires`, or carries either on anything else; names in `@approvers` anything but a registered active group; or has an `@expires` that isn't a positive duration
- names a `data_class` the schema's enum doesn't hold, which cedar-go v1.9.0 doesn't check itself
- fails the schema

It refuses too when an entity fails the schema, or when a registered data source belongs to no system. Each refusal names the policy's `@id` or the registry row. Apply runs the same loader before it commits.

## Routes run first

Scene 3 sends personal information meant for Model X to Model Y:

```cedar
@id("pii-to-approved-model")
@rule("Personal information goes to a model approved for it.")
@outcome("route")
@route_to("model-y")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  !resource.allowed_data_classes.contains(data_class::"pii")
};
```

The Authorizer applies route rules before every other rule. Here the request moves to `model-y`, and then every rule, `model-approval` included, runs against `model-y`. So a route rule is never checked against the original model's forbids, only the target's, and a routed request is denied whenever the rules deny it on the target model. A route is never followed twice, so a route that matches the target too doesn't move the request again. Two routes to different models deny with `route_conflict`. On the hook and Connect, which can't send a call elsewhere, a matching route denies as `forbidden`, naming the route rule.
