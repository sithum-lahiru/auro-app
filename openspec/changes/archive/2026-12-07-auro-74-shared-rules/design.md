# Design: AURO-74 Policies as sets of shared rules

## The policy repo

A policy repo has two folders. Auro's defaults are one repo at `packs/`. The demo client's is `demo/northwind/policy/`, standing in for `northwind/policy`.

```
packs/
  auro.cedarschema
  rules/
    vendor-agents-act-for-a-person.cedar      # exactly one Cedar policy, @id = file name
    pii-to-approved-model.cedar
    ...
  policies/
    privacy-act-starter.yaml
    approved-models.yaml
demo/northwind/policy/
  rules/
    case-files-stay-in-the-agency.cedar
    ...
  policies/
    northwind-access.yaml
  defaults.yaml                               # which Auro defaults it applies, at which version
```

A rule file keeps comment lines above its annotations, such as the rationale today's pack files carry; they aren't part of the rule's `Source` or hash. `repo.Load` reads only `rules/*.cedar`, `policies/*.yaml` and, in a client repo, `defaults.yaml`. It ignores every other file and folder, so `test-policy` (L-001) can add `cases.yaml` and resources beside them later. `packs/packs.go` embeds `rules/` and `policies/` beside `auro.cedarschema`, so the CLI and the Authorizer carry Auro's defaults without a checkout.

A client's `defaults.yaml` pins each Auro default it applies, per policy, not per rule, such as `defaults: {privacy-act-starter: 0.1.0, approved-models: 0.1.0}` beside `schema_version: 1`. A pinned default is `active` and every other default is `not_applied`, the statuses `registry.policy` already has. A pin naming no Auro default, or a version other than the one `packs/` ships, refuses the set: Auro ships one version of each default for now, so a pin can only confirm it. A client repo with no `defaults.yaml` applies none, with a warning. Loading `packs/` alone, as the packs' own tests and a diff of `packs/**` do, treats every default as active. Northwind's file pins both defaults, so the seed's statuses don't change.

A policy file:

```yaml
# packs/policies/privacy-act-starter.yaml
key: privacy-act-starter          # = file name
name: Privacy Act starter
version: 0.1.0
maps_to: [Privacy Act]
scope:                            # optional; none means every request
  principal_type: [agent, vendor_agent]
rules:                            # in order; registry.policy_rule.position
  - vendor-agents-act-for-a-person
  - no-pii-export-by-vendor-agents
  - ...
```

A client's copy of an Auro default adds `base_version: 0.1.0` and keeps the default's `key` with a client prefix, such as `northwind-privacy-act`. Origin comes from the repo: everything under `packs/` is `auro_default`, everything in a client repo is `custom`. A client policy may reference an Auro rule by key, which is how a rule is shared across repos.

Scope keys are `registry.policy_scope.target_kind`: `principal_type`, `principal`, `group`, `resource` and `data_class`, each a list of keys. Values within a key are OR'd, keys are AND'd. So `{principal_type: [agent], data_class: [pii]}` means an agent's request that carries `pii`.

### The policy file contract

`policies/<key>.yaml` is a file clients write, so it's a contract, beside `PolicyCaseFile` in `AuroFiles`. It lands on `develop` first under its own ticket (task 0.4), and `repo.Load` checks every policy file against the generated `api/jsonschema/PolicyFile.json` before its own checks.

```diff
+// api/typespec/policy-files.tsp
+import "@typespec/json-schema";
+import "./vocab.tsp";
+
+using JsonSchema;
+using Auro;
+
+namespace AuroFiles;
+
+/** policies/<key>.yaml in a policy repo: one policy, as rule references, a scope and a version. */
+model PolicyFile {
+  /** The file format. Only 1 exists. */
+  schema_version: 1;
+
+  /** The file's name without .yaml, and registry.policy.key. */
+  key: Key;
+  @minLength(1) name: string;
+
+  @pattern("^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$") version: string;
+
+  /** The Auro default's version this copies. Only on a client's copy of one. */
+  @pattern("^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$") base_version?: string;
+
+  /** The laws or frameworks it maps to, such as "Privacy Act". */
+  @uniqueItems maps_to?: string[];
+
+  /** None means every request. */
+  scope?: PolicyScope;
+
+  /** Rule keys, in order: registry.policy_rule.position. */
+  @minItems(1) @uniqueItems rules: Key[];
+
+  ...Record<never>;
+}
+
+/** Values within a kind are OR'd; kinds are AND'd. The five kinds are registry.policy_scope.target_kind. */
+model PolicyScope {
+  @minItems(1) @uniqueItems principal_type?: PrincipalType[];
+  @minItems(1) @uniqueItems principal?: PrincipalName[];
+  @minItems(1) @uniqueItems group?: Key[];
+  @minItems(1) @uniqueItems resource?: ResourceName[];
+  @minItems(1) @uniqueItems data_class?: DataClass[];
+  ...Record<never>;
+}
+
+@pattern("^[a-z0-9][a-z0-9._-]{0,127}$") scalar Key extends string;
+@pattern("^(person|app|agent|vendor_agent):[a-z0-9][a-z0-9._-]*$") scalar PrincipalName extends string;
+@pattern("^(model|data_source|tool|system):[a-z0-9][a-z0-9._-]*$") scalar ResourceName extends string;
```

`...Record<never>` is `additionalProperties: false`, so an unknown field, an unknown scope kind, a bad `principal_type` or `data_class`, a rule named twice, and a version that isn't semver all fail the schema. `repo.Load` checks only what a schema can't: the file name equals `key`, a referenced rule exists, a key is in one repo, and each rule file is one Cedar policy whose `@id` is its name. The YAML above gains `schema_version: 1`. The check uses `santhosh-tekuri/jsonschema/v6`, already a direct dependency, the way `internal/policycases` checks a case file.

`defaults.yaml` is the second file contract, in the same TypeSpec file and the same PR:

```diff
+model DefaultsFile {
+  schema_version: 1;
+  /** Policy key to the version applied. */
+  defaults: Record<SemVer>;
+  ...Record<never>;
+}
+
+@pattern("^(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$")
+scalar SemVer extends string;
```

`PolicyFile.version` and `base_version` use `SemVer` too. The schema can't check the map's keys, so `repo.Load` checks each is an Auro default's key.

### `internal/policy/repo`

```go
package repo

// Rule is one rules/<key>.cedar file, with the registry.rule fields apply
// writes. Fields reads them from the Cedar the way Build does.
type Rule struct {
	Key         string // the file name, which must equal its @id
	Origin      string // auro_default or custom, from the repo it's in
	Source      string // from its first annotation to the end, less comment lines, as packRules reads it
	Action      string // from `action == Action::"x"`; "" for any other action scope
	Effect      string // permit is allow; forbid is deny, or require_approval or route by @outcome
	Description string // its @rule
	Hash        string // Hash(Source)
}

// Hash is registry.rule.content_hash: the hex sha256 of Source, as seed.sql
// computes it from the condition. A comment-only edit changes no hash. Apply
// and the CI diff (task 0.7) both compare it.
func Hash(source string) string

// Policy is one policies/<key>.yaml file.
type Policy struct {
	Key         string
	Name        string
	Origin      string
	Version     string
	BaseVersion string // "" unless a copy of an Auro default
	MapsTo      []string
	Scope       policy.Scope
	Rules       []string // rule keys, in order
	Status      string   // active or not_applied, from the client repos' defaults.yaml
}

// Repo is Auro's defaults and any client repos, read together.
type Repo struct {
	Rules    map[string]Rule
	Policies map[string]Policy
}

// Load reads Auro's root (packs.Repo, or a checkout's packs/) and then each
// client root: rules/*.cedar, policies/*.yaml and a client's defaults.yaml,
// ignoring every other file. It refuses the whole set, wrapping
// policy.ErrRefused and naming the file, on: a policy file that fails
// PolicyFile.json or a defaults.yaml that fails DefaultsFile.json; a file
// name that isn't its key; a rule file that isn't exactly one policy or whose
// @id isn't its name; a key in two roots; a policy that names a rule no root
// holds; a pin naming no Auro default, or a version packs/ doesn't ship.
// A rule no policy holds, and a client root with no defaults.yaml, are warnings.
func Load(auro fs.FS, clients ...fs.FS) (Repo, []string, error)

// Source is the repo as Build reads it, active policies only, with no registry
// rows besides rules and scopes. Tests use it.
func (r Repo) Rules() []policy.RuleRow
func (r Repo) Scopes() []policy.ScopeRow

```

Only Go's `go.yaml.in/yaml/v3`, already a direct dependency, is used. No new dependency.

## The snapshot

```go
// source.go
type Source struct {
	...
	Rules  []RuleRow  // active rules in active policies: one row per (rule, policy)
	Scopes []ScopeRow // the active policies' scopes
}

type RuleRow struct {
	Key     string
	Policy  string // registry.policy.key
	Version string // registry.policy.version, kept for the decision-log ticket (task 0.1)
	Source  string
}

type ScopeRow struct {
	Policy string
	Kind   string // principal_type, principal, group, resource, data_class
	Value  string // a key; for principal and resource, "<type>:<key>"
}

type Scope map[string][]string // kind -> values
```

`Build` changes:

- Rows with the same `Key` are one rule held by several policies. registry.rule.key is unique, so their `Source` is the same text; if it differs (only possible outside the registry, such as a hand-built Source) the ruleset is refused, naming the rule. The rule is parsed and checked once.
- The "repeats @id" refusal stays for two different keys whose text carries the same `@id`, which the locked AURO-19 scenario "a refused ruleset" spells out. `Build`'s own "@id isn't its key" check ([build.go:318](../../../internal/policy/build.go#L318)) already refuses it before the repeat check, so behaviour is unchanged.
- Each rule keeps the sorted list of policies holding it. Each policy keeps its version and scope.
- A scope row of an unknown kind, with no key, with a key the snapshot doesn't hold, or with the wrong column filled refuses the ruleset, naming the policy. A row never drops out on the way, because a policy that loses a scope row is in scope for everyone.

`RulesetRules` keeps returning one row per (rule, policy) and adds `p.version`; its comment loses "Build refuses the repeated @id". New `RulesetScopes` reads `registry.policy_scope` for active policies: `target_value` for `principal_type` and `data_class`, and for `group`, `principal` and `resource` the key of the row `target_id` names, by LEFT JOIN whatever that row's state, as `RulesetResources` keeps a system's key "so Build can refuse". A `target_id` that names nothing, or a retired row, comes back with no key or a key the snapshot doesn't hold, and `Build` refuses it. The Authorizer's role already has SELECT on every `registry` table and `policy_scope` has no row-level security.

## Scope on the request path

Each side of a request (the actor, and the person it acts for) is evaluated as today, with one difference: only rules held by at least one **in-scope** policy take part. A policy is in scope for a side when every kind in its scope matches:

| Kind | Matches when |
|---|---|
| `principal_type` | the side's principal has that type |
| `principal` | the side's principal is that one |
| `group` | the side's principal is in that group, as `entityGetter` resolves it (claims replace registry groups) |
| `resource` | the request's resource is that one, or that system holds it. A route rule sees the requested model; every other rule sees the model after the route |
| `data_class` | the call's `data_classes` holds it |

A policy with no scope is always in scope.

Cedar evaluates a `PolicySet`, so the snapshot keeps one set per distinct combination of in-scope policies, built lazily and cached in the snapshot (a `sync.Map` keyed by the sorted policy keys). With three policies there are at most eight sets, and in practice two. A rebuild throws the cache away with the snapshot. Routes, forbids, gates and permits each split the same way. Routes are chosen against the requested resource, then scope is worked out again on the target, so a policy scoped to `model-y` can hold a forbid that runs after a route to it but never a route away from `model-x`.

Stricter wins is unchanged: Cedar's forbid beats permit inside a side, `pending` sits between, and the stricter side wins across the two (ADR-029, ADR-031). A rule two in-scope policies hold still decides once.

### Matches

A `Match` gains no field. A matched rule held by two in-scope policies appears as two Matches, one per policy: custom policies before Auro defaults, then by policy key, so a client's own policy is the one a compliance officer reads in the reason. `Winning` is the first, and the reason names it: "Blocked by case-files-stay-in-the-agency in northwind-access: …". The proto's `RuleMatch {rule, policy}` already carries this, so the wire contract doesn't change; the decision log's `matched` holds one entry per pair.

Nothing counts `matched` entries as rules today (checked 2 Dec): `decisionlog` writes each pair as it comes ([writer.go:122](../../../internal/decisionlog/writer.go#L122)), `authorizerrpc` and `authorizerclient` copy it, and no console query or evidence reader selects it. AURO-165 must count distinct rules if it reads `matched` (task 4.3).

### The cache

No cap. The cache holds one entry per combination of in-scope policies a request has met, so it's bounded by what the registry's scopes allow, not by traffic: three policies give at most eight, about 1.4 KB each by the 2 Dec measurement. Many `principal`-scoped policies could reach hundreds, so the snapshot log reports the cache's size on each rebuild, and a cap is a later ticket if it grows.

### The starter's scope

The seed scopes `privacy-act-starter` to `agent` and `vendor_agent`, and every one of its rules already says the same: the two gates included, with `when { principal is agent || principal is vendor_agent }` ([privacy-act-starter.cedar:44](../../../packs/privacy-act-starter/privacy-act-starter.cedar#L44), `:56`). So enforcing the starter's scope changes no decision and no `matched` entry. Every case in `cases.yaml` decides as before.

## Data changes

None. No migration, no seed row changes. Rollback is a revert.

## Test strategy

Locked tests (Thahsan, `/tests-from-plan`), from `specs/`:

- `cedar-evaluator`: a shared rule decides once and names both policies, a custom one before an Auro default; a scope row that resolves to nothing refuses; an out-of-scope policy's forbid doesn't decide; a group scope with claims; scope after a route; the cached sets give the same answer as a fresh build.
- `policy-repo`: each refusal; the pins; the rule fields; ignored files.
- `cases.yaml` through `authorizer -cases` passes unchanged against the new layout.

The group-scope scenario needs a token's claims, which `PolicyCase` can't carry, so it's an `Evaluate`-level Go test with `HasActorGroups` and `ActorGroups`, not a case file. The `rulesShared` count is a `console-api` unit test (task 2.3), not a `cedar-evaluator` scenario.

Unit tests: `repo.Load` round-trips today's three packs to exactly the rows `packRules` reads now; `seed.sql` equals the repo (the existing copy test, moved); each `Rule`'s `Action`, `Effect`, `Description` and `Hash` equal `seed.sql`'s columns for all 19 rules (checked by hand on 2 Dec: every one derives from its Cedar); `packs.Repo` loads the same as `packs/` on disk; `RulesetScopes` against Postgres; `Build`'s dedupe and the text-differs refusal.

Benchmark: `BenchmarkEvaluate` on the seed before and after, warm, and cold (a new snapshot per iteration, so the first request in each combination pays the set build). Measured on 2 Dec (Ryzen 7 7445HS, cedar-go as pinned): adding the seed's 19 parsed rules to a new `PolicySet` takes about 1.2 µs, and a combination needs up to four sets (routes, forbids, gates, permits), so about 5 µs. The limits: warm p95 rises by less than 1 ms, and a cold first request's set builds take under 50 µs, ten times the estimate and a thousandth of ADR-029's 50 ms budget for decision and redaction.

## Non-functional requirements

- **Performance**: ADR-029's 50 ms p95 for decision and redaction. Scope checks are map lookups per policy; sets are cached. Benchmark above.
- **Security**: scope only narrows which rules run, but a wrong scope lets a forbid miss. A scope naming an unknown key refuses the ruleset rather than matching nothing. Errors still deny.
- **Privacy**: no request values in any refusal.
- **Accessibility**: N/A.

## Rollout and rollback

The `PolicyFile` contract lands on `develop` first (task 0.4). The rest lands as one feature branch. The seed's rows are unchanged, so DAE and UAT need no re-seed; the Authorizer reads the scopes it already holds on its next build.

After the first deploy to DAE, then UAT, whoever deploys checks the Authorizer's snapshot log within the hour (task 4.2): each of the three policies is listed with its rule count (6, 2 and 11) and scope (the starter's two `principal_type` values, none for the others), and the cache size is logged. A policy with no rules, or a missing scope, means a rollback. Rollback is reverting the final PR.

## Observability

Build's warnings gain "rule X is in no policy" from the repo loader. The Authorizer's existing snapshot log gains, per policy, its key, version, rule count and scope, plus the count of shared rules and the cache's size on each rebuild. That's what the post-deploy check reads. Nothing per request.

## Risks

- **Scope makes a rule stop matching.** A policy scoped too narrowly silently drops a forbid. Mitigated by refusing unknown scope values and by `cases.yaml`, which must pass unchanged.
- **Per-side scope with delegation.** Scope is checked against each side's own principal, so a policy scoped to agents never runs against the person an agent acts for. That's intended (the starter's gates are about agents), but a client might expect a person-scoped policy to apply to an agent acting for that person. It does: the person's side is evaluated with the person as principal.
- **L-001 builds on the loader.** If Kasun needs a different shape, the loader's API moves after review. Task 0.3 asks first.
- **Size.** The contract PR (#515) and four stacked sub PRs in about seven working days to Fri 11 Dec, with T2 review and locked tests before code. The CI diff is its own ticket (task 0.7).

## Stop and amend, specific to this plan

- A cold first request over 50 µs of set builds. Building the sets up front in `Build` instead of lazily is a design change, and comes back to review.
- Any change to `seed.sql`'s rows, or to a case in `cases.yaml`.
- Any change to the proto or the decision log (that's task 0.1's ticket).
- A benchmark p95 rise of 1 ms or more.

## I'm not sure about

Settled in review (Thahsan, 2 Dec):

- **A client policy shares an Auro rule by key, with no pin on the rule.** `defaults.yaml` pins defaults per policy (Kasun, task 0.3), but a client policy that names an Auro rule takes any change to its text, and a `packs/**` PR can't list a client's policies. Accepted for the MVP, with Auro's rule changes in release notes. A pin can only confirm the shipped version; holding several is L-001's.
- **Scope per side under delegation.** Agreed: each side's rules apply to its own principal, so an agent acting for a person never gets more than either has. A policy scoped to `finance-leads` doesn't cover an agent acting for a finance lead; the person's side does. The new ADR records it with that example (task 4.1).
- **The date.** By Fri 11 Dec: the contract, `-Loader`, `-Move`, `-Snapshot` and `-Scope`, and AURO-74's final PR. The CI diff is split out (task 0.7), so L-001 starts from `develop` without waiting for it.
