# Packs

Rules are Cedar (ADR-029). This folder holds the kernel's schema, [auro.cedarschema](auro.cedarschema), which every rule is checked against at apply and in CI, and Auro's defaults as a policy repo. `packs.go` embeds the schema, and `rules/` and `policies/` as `packs.Repo`, in every binary that loads them.

A policy repo has two folders, and `internal/policy/repo` reads both:

- `rules/<key>.cedar` is one Cedar policy, one `registry.rule`. Its `@id` is its file name. Its `condition` is its text from its first annotation to the end, less whole-line comments, so a comment above the annotations explains the rule without changing its hash.
- `policies/<key>.yaml` is one `registry.policy`, in the shape of `api/jsonschema/PolicyFile.json`: a name, a version, an optional scope, and its rule keys in order. A policy may name a rule from Auro's repo, so two policies can share one rule.

A client repo adds `defaults.yaml`, pinning the Auro defaults it applies. Northwind's is [demo/northwind/policy/](../demo/northwind/policy/).

| Policy | Origin | Rules |
|---|---|---|
| [`privacy-act-starter`](policies/privacy-act-starter.yaml) | `auro_default` | `vendor-agents-act-for-a-person`, `no-pii-export-by-vendor-agents`, `no-pii-reads-by-vendor-agents` and `reads-only-for-a-held-purpose`, scoped to agents and vendor agents. Each rule names them itself too |
| [`approved-models`](policies/approved-models.yaml) | `auro_default` | `model-approval`, AURO-73's status rule, and `pii-stays-in-canada`, which keeps personal information on models whose residency is `CA`, for every principal |
| [`northwind-access`](../demo/northwind/policy/policies/northwind-access.yaml) | `custom` | The demo client's grants, `case-files-stay-in-the-agency`, the gates `case-writes-need-approval` and `case-updates-need-approval`, and the route `pii-to-approved-model` |

## What a default may name

A default is pinned by every client, so its rules name no client's system, tool, group or model: no `system::`, `tool::` or `model::` entity, no `@approvers` and no `@route_to`. They speak in principal types, data classes and attributes, such as a model's `residency`. A unit test in `internal/policy/packs_test.go` holds every rule in `rules/` to this.

So a default can never hold a gate. ADR-031 gives every pending rule a group of approvers, and a group is the client's. Gates and routes live in the client's own repo.

`demo/northwind/seed.sql` holds a copy of every rule and policy, and a unit test fails if a copy differs from its file.

The schema is ADR-009's closed vocabulary, value for value with `vocab.*`. A new type, action or data class is a migration first, then a line in the schema. An entity's id is its registry key, so a rule reads `resource == model::"model-y"`, and a data class is written `data_class::"pii"`, never as a string.

## Conventions

| Annotation | On | Means | `registry.rule` |
|---|---|---|---|
| `@id("<key>")` | Every rule | The rule's key, its file name, unique across every loaded repo | `key` |
| `@rule("<sentence>")` | Every rule | The plain-language line used in reasons and evidence | `description` |
| None | A `permit` | Allows, when no forbid matches | `effect = allow` |
| None | A `forbid` | Denies | `effect = deny` |
| `@outcome("pending")` | A `forbid` | Asks for approval instead of denying | `effect = require_approval` |
| `@approvers("<group key>")` and `@expires("<duration>")` | A `forbid` marked `@outcome("pending")`, which needs both | Who may decide, that group's members when the approval opens, and how long it waits, such as `"4h"` | In `condition` only |
| `@outcome("route")` and `@route_to("<model key>")` | A `forbid` scoped to `action == Action::"invoke"` and `resource is model` | Sends the request to that model | `effect = route` |

A rule that errors while it's evaluated, such as one reading an attribute an entity doesn't have, never counts as not matching. The whole request is denied with `evaluation_error`, so a broken forbid can't let a permit through.

## What the loaders refuse

`repo.Load` (`internal/policy/repo`) reads a repo first, and refuses the whole set on a bad file, such as one that fails its schema, a name that isn't its key, or a rule no repo holds. Its doc comment lists every case.

Then `policy.Build` refuses a whole ruleset, never a part, when a rule:

- has no `@id` or no `@rule`, or repeats another rule's `@id`
- is held by two policies with different text. A rule held by several policies with the same text is one rule
- has an `@outcome` other than `pending` or `route`, or puts one on a permit
- has `@route_to` without `@outcome("route")`, or the reverse; routes outside an invoke-on-model scope; or routes to anything but a registered active model
- is a pending forbid without both `@approvers` and `@expires`, or carries either on anything else; names in `@approvers` anything but a registered active group; or has an `@expires` that isn't a positive duration
- names a `data_class` the schema's enum doesn't hold, which cedar-go v1.9.0 doesn't check itself
- fails the schema

It refuses too when an entity fails the schema, when a registered data source belongs to no system, or when a policy's scope names a principal type, data class, group, principal or resource the ruleset doesn't hold, retired ones included. Each refusal names the rule's `@id` or the registry row. Apply runs both before it commits.

## Routes run first

In Northwind's repo, scene 3 sends personal information meant for Model X to Model Y:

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

## Scope

A policy's `scope` says which requests its rules take part in. Each side of a request, the actor and the person it acts for, is checked on its own: a policy is in scope for that side when every kind in its scope has a matching value, and a policy with no scope always is. `principal_type`, `principal` and `group` match the side's principal, with a signed token's group claims in place of its registry groups. `resource` matches the resource or the system holding it: a route sees the requested model, and every other rule sees the model after the route. `data_class` matches a class the call carries.

`privacy-act-starter` is scoped to agents and vendor agents, as each of its rules already says, so the scope changes none of its decisions. A rule two in-scope policies hold decides once and is matched once per policy, a client's own policy first, and the reason names that one.
