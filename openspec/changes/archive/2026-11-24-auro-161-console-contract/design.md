# Design: AURO-161 the console API contract

## Context

The console reads the API through an Orval client generated from `api/openapi/openapi.yaml`, with MSW mocks beside it (`console/orval.config.ts`). So once a contract is on `develop`, a screen can be built against the mocks before any handler exists. AURO-64 and AURO-28 both landed a contract this way, with stubs in `internal/api/unbuilt.go` answering 503 until their handlers merged. AURO-64's stubs answered over HTTP, because it came before the role table. AURO-28 also gave its operations closed entries in that table, so a request gets 403 before it reaches a stub. This plan does what AURO-28 did.

The data behind the new operations already exists, and none of it changes here:

- `registry.policy` (key, name, origin, version, base version, maps to, status, last apply), `registry.policy_rule` (position) and `registry.rule` (key, action, effect, the Cedar source in `condition`, the `@rule` sentence in `description`).
- `registry.apply` (repo, ref, commit, when it finished).
- `decisions.decision` (kind, result, `routed_to_id`, `supersedes_id`), `approvals.approval` (status) and `registry.principal` (type, status).

The Northwind seed has three active policies: `privacy-act-starter`, `approved-models` and `northwind-access`.

## Interfaces

All of it is in `api/typespec/console.tsp`. `main.tsp` already imports that file, so it doesn't change.

```diff
 /** evidence.pack.status */
 enum EvidencePackStatus { queued, generating, ready, failed }

+/** registry.policy.origin: Auro's library, or the client's own. Not an object_source. */
+enum PolicyOrigin { auro_default, custom }
+
+/** registry.policy.status. not_applied is an Auro default the client hasn't adopted. */
+enum PolicyStatus { active, not_applied, retired }
+
 /** A principal as the console names it. displayName is absent for an observed principal with no name. */
 model PrincipalRef {
```

```diff
 @route("approvals")
 @tag("Approvals")
 interface Approvals {
-  /** Newest first, by requestedAt then id. */
+  /**
+   * Newest first, by requestedAt then id. One status, or several through
+   * statuses: the Decided tab sends every status but pending, and All sends all
+   * five. With neither, pending. status and statuses together are refused with
+   * 400 invalid-request.
+   */
   @get list(
     ...PageParams,
-    @query status?: ApprovalStatus = ApprovalStatus.pending,
+    @query status?: ApprovalStatus,
+    @query(#{ explode: true }) statuses?: ApprovalStatus[],
   ): ApprovalSummaryPage | ProblemResponse;
```

Added at the end of the file:

```tsp
/** The apply that last wrote a row: which commit of which policy repository, and when (registry.apply). */
model ApplyRef {
  id: uuid;

  /** The policy repository, as config names it, such as northwind/policy. */
  repo?: string;

  /** What the apply asked for: a branch, tag or commit. */
  ref?: string;

  /** The commit applied, as lower-case hex. */
  commitSha: string;

  /** Absent while the apply runs. */
  finishedAt?: utcDateTime;
}

/** One policy, as a list shows it (registry.policy). */
model PolicySummary {
  id: uuid;
  key: string;
  name?: string;
  origin: PolicyOrigin;

  /** The number in the policy's YAML, shown as a label. */
  version?: string;

  /** The Auro library version a copy came from. Absent for a policy the client wrote. */
  baseVersion?: string;

  /** The regulations the policy maps to, such as Privacy Act. Empty when it names none. */
  mapsTo: string[];

  status: PolicyStatus;

  /** How many rules the policy holds. */
  ruleCount: int32;

  /** Absent when no apply has written the policy. */
  lastApply?: ApplyRef;
}

model PolicySummaryPage is Page<PolicySummary>;

/** One rule, as a policy holds it (registry.rule, through registry.policy_rule). */
model PolicyRule {
  id: uuid;
  key: string;

  /** Its place in the policy's file, from 1. Absent when the apply recorded none, as registry.policy_rule.position allows. */
  position?: int32;

  /** The rule's plain sentence, its `@rule` annotation, which reasons and evidence use. */
  description?: string;

  effect?: Effect;
  action?: Action;

  /** The rule's Cedar source, annotations included (ADR-031). */
  cedar?: string;

  /** How many active policies hold this rule, this one included when it's active. */
  activePolicyCount: int32;
}

model PolicyDetail {
  ...PolicySummary;

  /** In the policy's order: by position, then key, with a rule that has no position last. */
  rules: PolicyRule[];
}

/**
 * Decision counts over a range. Each counts the latest row of each correction
 * chain, as the decision list does, so a superseded observation isn't counted.
 */
model DecisionCounts {
  /** Every row, decisions and observations. */
  all: int32;

  /** Decisions whose result is deny. */
  blocked: int32;

  /** Decisions whose routedTo is set: a route rule sent the call to another resource. */
  rerouted: int32;

  /** Observations whose result is deny. */
  flagged: int32;

  /** Decisions whose result is pending: sent for approval. */
  pending: int32;
}

/**
 * Active principals, by type. Observed ones count. Auro's own principals don't:
 * the connect and teams-bot apps the registry makes for itself.
 */
model AiInUse {
  apps: int32;
  agents: int32;
  vendorAgents: int32;
}

/** Policies and their rules, as of now. */
model PolicyCounts {
  activeAuroDefault: int32;
  activeCustom: int32;

  /** Auro defaults the client hasn't adopted. */
  notApplied: int32;

  /** Distinct rules held by at least one active policy. */
  rulesInUse: int32;

  /** Distinct rules held by two or more active policies. */
  rulesShared: int32;
}

/** The Overview's numbers. The decision counts cover the request's [from, to), or its defaults. The rest are as of now. */
model Summary {
  decisions: DecisionCounts;

  /** Approvals pending now, whatever the range. */
  approvalsWaiting: int32;

  aiInUse: AiInUse;
  policies: PolicyCounts;
}

/** What this deployment calls itself. Set per deployment. */
model Deployment {
  /** The client organisation's display name, such as Northwind Housing Agency. Absent when the deployment sets none. */
  organisationName?: string;
}

@route("policies")
@tag("Policies")
interface Policies {
  /** Ordered by key. Every status, unless status names some. */
  @get list(
    ...PageParams,
    @query(#{ explode: true }) status?: PolicyStatus[],
  ): PolicySummaryPage | ProblemResponse;

  /** 404 not-found when no policy has the key, whatever its status. */
  @get @route("{key}") get(@path @maxLength(128) key: string): PolicyDetail | ProblemResponse;
}

/**
 * Counts for the Overview and the Policies screen. to defaults to now, and from
 * to 24 hours before to. A from that isn't before to, or a range longer than 31
 * days, is refused with 400 invalid-request.
 */
@route("summary")
@get
op getSummary(@query from?: utcDateTime, @query to?: utcDateTime): Summary | ProblemResponse;

/** The deployment's display values, for anyone with a role. */
@route("deployment")
@get
op getDeployment(): Deployment | ProblemResponse;
```

The strict server's new methods are `PoliciesList`, `PoliciesGet`, `GetSummary` and `GetDeployment`. On 24 Nov these blocks compiled in a scratch copy with `tsp` 1.18, and `oapi-codegen` gave those four names. `@query(#{ explode: true })` writes no `explode` key, because exploded is OpenAPI's default for a query, so the spec checks for no `explode: false`. A field with a doc comment of its own, such as `lastApply`, comes out as `allOf` around the `$ref`, so the spec accepts either form, as `isUUID` in `contract_test.go` does.

### `internal/api`, until AURO-162

- **`unbuilt.go`** holds the four methods. Each answers 503 `unavailable`, titled "This part of Auro isn't built yet.", as AURO-64's did.
- **`roles.go`** gets four closed entries: `roles: []generated.Role{}`, empty and not nil, with the title "No role may use this part of Auro yet." An empty slice is one kind of entry, so `TestEveryOperationHasARole` passes, and it allows nobody. A nil `roles` would be zero kinds and fail that test.
- **`approvals.go`**: `ApprovalsList` answers 503 `unavailable` when `req.Params.Statuses` isn't nil, before it reads anything. Without that, the inbox would ignore `statuses` and return pending approvals on the Decided tab.

## Decisions

### 1. The shape is locked here, and the behaviour in AURO-162

Thahsan's choice on 24 Nov. This change's locked tests read the committed contract, plus the two refusals that stay true after AURO-162: no session gets 401, and an approver gets 403 on the policies and the summary. What each operation answers is written in the doc comments above, which are the contract the console builds to. AURO-162's plan turns them into its own `console-api` delta and tests. That delta carries:

- the policy list's order, its `status` filter, and the 404
- every count's meaning, as the doc comments define it
- the summary's defaults and its 400s
- AI in use leaving out Auro's own `connect` and `teams-bot` apps. They're `seeded`, like Northwind's agents, so the source column can't tell them apart. Keep the keys beside where the registry makes them (`internal/registry/queries.sql:65,75`), so a principal Auro adds later is left out too (Thahsan, 24 Nov, #409's question)
- `statuses`, the 400 when it comes with `status`, and pending when neither is sent
- the roles it opens: `admin` and `auditor` for the policies and the summary, and `anySession` for the deployment
- the organisation name's environment value and its compose lines
- removing `unbuilt.go`, and this delta's three "before AURO-162 merges" scenarios. "Statuses before AURO-162", "closed until served" and "unbuilt handlers" go as REMOVED scenarios. The "until AURO-162" sentences in "The approvals list takes several statuses" and "The new operations need a session and a role" go as MODIFIED requirements

The alternative, the behaviour in this spec, gives locked tests that can't pass until AURO-162 lands. They'd sit red on `develop` or be held back, and this change couldn't close on Wed.

### 2. `statuses` beside `status`

Thahsan's choice on 24 Nov. `v1` only grows, so `status` can't become a list. `statuses` is a second filter on the same field. ADR-030 says one parameter per field, so ADR-033 records this as the rule for when `v1` already has a singular filter. The alternative, `view=waiting|decided|all`, is simpler for the console but names the UI's tabs in the contract.

`status` loses its contract default, `= ApprovalStatus.pending`. `validate` writes every missing parameter's default into the query before the handler runs (`internal/api/validate.go:35-36`). With the default kept, a request that sends only `statuses` would reach the handler with `status=pending` as well. The handler couldn't tell that from a client that sent both, so the 400 would refuse every Decided and All request (#409's review, B1).

What a caller sees doesn't change. `ApprovalsList` already falls back to pending when `Status` is nil (`internal/api/approvals.go:31-34`), and the doc comment says so. No locked suite reads the default, and the console doesn't send it. ADR-033 makes this the rule: a singular filter that sits beside a plural one carries no default in the contract.

### 3. Policy counts in the summary, and a summary that needs no range

Thahsan's choice on 24 Nov, beyond the ticket's list. The Policies screen's tiles need rules in use and rules shared, which the list can't give without fetching every policy's detail. With `from` and `to` optional, the Policies screen calls `GET /summary` with neither.

ADR-030 says a screen that needs a count needs a new decision, and `/me` is its one singleton. ADR-033 is that decision, for this one operation and for `/deployment`. The ticket says "total", but `contract_test.go` refuses a property named `total`, so `DecisionCounts` calls it `all`. Don't rename it.

`Summary` doesn't echo the range back. ADR-030 names a time field `…At`, and `from` and `to` are the convention for query parameters only. The console knows the range it sent, and the Policies screen sends none (#409's review, S3).

The 31-day cap is set now because `v1` only grows: refusing a long range later would break a caller that sends one. It bounds the count on the partitioned decision table. Overview needs one day, and yesterday's for the change.

### 4. The organisation name in its own operation

`Me` is the signed-in person, and the organisation's name is the same for everyone, so it gets `GET /deployment`. AURO-164's display names would join `Deployment` as optional fields, without a new operation. Anyone with a role reads it, because the sidebar shows it on every screen. Its entry is `anySession`, but the mux's `requireAnyRole` already refuses a session with no role on every route except `/me`, which is fine, since such a person sees no console. It's optional, so a deployment that sets none still works, and the console leaves the line out.

If AURO-164 is green-lit by Wed morning, its fields go in by plan amendment before group 1 is built. After that, AURO-164 adds them under its own T2 plan. Either way, it changes the spec's "deployment operation" scenario, which says `Deployment`'s properties are exactly `organisationName`. After this change archives, that means a MODIFIED requirement in AURO-164's delta.

### 5. A policy by key

`registry.policy.key` is unique, a decision's `PolicyRef` already carries it, and the console's URLs read as `/policies/privacy-act-starter`. 128 characters bounds the path value. Resource keys stop at 128 in `internal/policy/validate.go`, and no policy key comes near that.

### 6. The policy list's `status` is a list from the start

It's a new operation, so the convention applies as written: a filter that takes several values uses `explode`. The Policies screen sends `active` and `not_applied`, and Overview's card sends `active`.

### 7. The Cedar source goes in the API

`registry.rule.condition` is policy, not decision content. ADR-022 covers the decision log, and a rule names groups, resources and actions, which are metadata. Only `admin` and `auditor` can read it.

### 8. Direct commits, no sub PRs

About 300 changed lines, not counting generated files: the TypeSpec, `unbuilt.go`, four role entries, the `statuses` guard and their unit tests. That's one group, committed on the feature branch, then the final PR.

## Data changes

None. No migration and no seed change.

## Test strategy

**Locked** (Thahsan, through `/tests-from-plan`, in `tests/acceptance/auro-161-console-contract/`):

- The shape scenarios read the committed `api/openapi/openapi.yaml` and list `api/jsonschema/`, as AURO-64's `metadata_test.go` does. Wherever the spec says a field "is" a named schema, the test accepts a direct `$ref` or an `allOf` holding only that `$ref`. Adding a doc comment to a field mustn't break a locked test.
- "No session" and "an approver" go over HTTP through `api.NewHandler` on the `authtest` fakes, as AURO-64's `roles_test.go` does. Both stay true after AURO-162.

**Unit** (in `internal/api`):

- the closed entries refuse every role with 403 `no-role`
- each stub answers 503 `unavailable`
- `statuses` answers 503
- `TestEveryOperationHasARole` and `contract_test.go`'s conventions still pass

**`make check`** also typechecks the console against the regenerated Orval client, and builds `auro_models`.

**No walkthrough.** Nothing a person can see changes.

## Non-functional requirements

- **Performance:** N/A here. The 31-day cap bounds AURO-162's count query.
- **Security:** no new way in. The four operations are closed until AURO-162, which opens only the roles above. `GET /deployment` gives a signed-in person nothing they can't see in the console.
- **Accessibility:** N/A, with no UI.
- **Privacy:** every new shape is metadata (ADR-022), and the spec checks that none of them has a content column's name. The organisation's name isn't personal information. Northwind's rules name agents and groups, never a person. A client's rule could name a person's principal key, but `admin` and `auditor` already see people in the decision log.

## Rollout and rollback

It merges to `develop` and deploys nowhere by itself. The new operations answer 403 until AURO-162, and `statuses` answers 503, so a console built against them shows its error state, not wrong data.

To roll back, revert the squash commit. There's no data to undo, but AURO-162 and the screens that import the new client break.

## Observability

Nothing new. The new paths log `api.request` lines like every other operation. The 503s answer before any query.

## Risks

- **[AURO-162 slips past Thu 26 Nov]** → Overview, Policies and the tabs show their error states in the demo. Mitigation: from Wed the screens build against the MSW mocks this change generates. AURO-162 is read-only SQL on existing tables, and Thahsan takes heavy pieces if it's tight.
- **[The meaning drifts between this contract and AURO-162]** → its behaviour has T1 Go tests, not locked ones. Mitigation: decision 1's list, posted on AURO-162 (tasks.md, 0.3), and AURO-162 goes to T2 if its reviewer wants locked tests.
- **[The seed's policies have no `last_apply_id`]** → `lastApply` is absent for all three Northwind policies, and the detail panel can't show the commit. Mitigation: AURO-162 points the seed's three policies at the seeded apply. That's a seed edit, not a migration, but AURO-158 (Kishon) is rewriting `seed.sql` and AURO-123 makes any edit to it stop-and-amend. UAT shows the fix only after a reset (tasks.md, 0.3).
- **[A client sends `status=pending` with `statuses`]** → 400 on the Decided tab. The contract no longer gives `status` a default, so neither `validate` nor a generated client adds one. Orval wouldn't send it anyway. AURO-162 tests that `statuses` alone works.
- **[AURO-163 regenerates at the same time]** → conflicts in generated files. Whoever lands second reruns `make generate`. Never merge generated files by hand.
- **[AURO-164 is green-lit late on Wed]** → no time to amend before midday. Then AURO-164 stays T2 with its own contract change.

## Stop and amend, specific to this plan

- Any change to a shape in Interfaces once the plan merges. The console tickets build against the mocks from then on.
- AURO-164's fields, if they come.

## I'm not sure about

Thahsan chose these on 24 Nov, from the risks Claude raised while drafting.

- **The summary's defaults.** Is 24 hours before `to` the right default for `from`, and is 31 days the right cap? Overview needs one day, and the Policies screen sends no range. An auditor's month view or a quarterly report may want longer. Raising the cap later is allowed, but changing the default once clients rely on it isn't.
- **What `rerouted` counts.** The doc comment counts any decision whose `routedTo` is set. Should it count only allowed decisions? Can a routed call also be denied or pending?
- **Observed principals in AI in use.** `AiInUse` counts every active app, agent and vendor agent, observed ones included. An agent the Authorizer met once stays active, so the tile may grow with noise. Should it count only declared ones, or ones seen recently?
- **The deployment before sign-in.** `GET /deployment` needs a session. Should the sign-in page show the organisation's name, so it's readable without one?
- **AURO-162's tier.** The counts' meaning is decided here but tested by AURO-162's T1 Go tests, not locked ones. Should AURO-162 go to T2, so its reviewer locks them?
