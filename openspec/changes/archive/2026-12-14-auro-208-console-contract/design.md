# Design: AURO-208 the console API contract for Rules, and Agents and MCP servers

## Context

The console reads the API through an Orval client generated from `api/openapi/openapi.yaml`, with MSW mocks beside it (`console/orval.config.ts`). So once a contract is on `develop`, a screen can be built against the mocks before any handler exists. AURO-161 landed the Policies and summary contract this way, with stubs in `internal/api/unbuilt.go` answering 503 until AURO-162 served them. AURO-162 removed that file. This plan brings it back for four operations.

The data behind the new operations already exists, and none of it changes here.

**Rules:** `registry.rule` has:
- `key`, unique, and shared across policies (ADR-037)
- `description`, the `@rule` sentence
- `origin`, `auro_default` or `custom`
- `action`, `effect`, `condition` (the Cedar source), `status` (`active` or `retired`) and `last_apply_id`

`registry.policy_rule` says which policies hold each rule.

**Agents:** `registry.principal` rows of type `agent` or `vendor_agent`, with:
- `key`, which is null for an observed principal with none
- `display_name`, `owner_id` and `first_seen_at`
- `source`: `declared`, `observed` or `seeded`

The Authorizer writes an observed row for an agent it meets that nobody declared.

**MCP servers:** a `registry.resource` of type `system` with at least one active `tool` resource that has a `registry.tool` row. A `tool` resource can exist without that row, and it's the row, the gateway route's target, that makes it MCP. Each tool's `connector` is the gateway route's target name, as with the seeded case system and its three tools (AURO-114, AURO-117). There's no MCP server type of its own.

The mock-up's columns that have no data behind them are listed in proposal.md's Non-goals.

## Interfaces

All of it goes in `api/typespec/console.tsp`. `main.tsp` already imports that file, so it doesn't change.

```diff
 /** registry.policy.status. not_applied is an Auro default the client hasn't adopted. */
 enum PolicyStatus { active, not_applied, retired }

+/** registry.rule.status. */
+enum RuleStatus { active, retired }
+
-/** registry.policy.origin: Auro's library, or the client's own. Not an object_source. */
+/** registry.policy.origin and registry.rule.origin: Auro's library, or the client's own. Not an object_source. */
 enum PolicyOrigin { auro_default, custom }
```

```diff
 op getDeployment(): Deployment | ProblemResponse;
+
+/** A policy that holds a rule, with the policy's own origin and status. */
+model RulePolicy {
+  ...PolicyRef;
+  origin: PolicyOrigin;
+  status: PolicyStatus;
+}
+
+/** One rule, as a list shows it (registry.rule). */
+model RuleSummary {
+  id: uuid;
+  key: string;
+
+  /** The rule's plain sentence, its `@rule` annotation, which reasons and evidence use. */
+  description?: string;
+
+  origin: PolicyOrigin;
+  effect?: Effect;
+  action?: Action;
+  status: RuleStatus;
+
+  /** Every policy that holds the rule, whatever the policy's status, ordered by key. Empty when none does. */
+  policies: RulePolicy[];
+}
+
+model RuleSummaryPage is Page<RuleSummary>;
+
+model RuleDetail {
+  ...RuleSummary;
+
+  /** The rule's Cedar source, annotations included (ADR-031). */
+  cedar?: string;
+
+  /** Absent when no apply has written the rule. */
+  lastApply?: ApplyRef;
+}
+
+/** An agent or vendor agent in the registry (registry.principal). */
+model AgentSummary {
+  id: uuid;
+
+  /** agent or vendor_agent. */
+  type: PrincipalType;
+
+  /** Absent for an observed agent with none. */
+  key?: string;
+
+  displayName?: string;
+
+  /**
+   * The subject of its earliest identity (registry.principal_identity), the client
+   * id a way in names it by. Absent for one with no identity. It names an observed
+   * agent, which has no key or name.
+   */
+  externalId?: string;
+
+  /** Absent when the registry names no owner. */
+  owner?: PrincipalRef;
+
+  /** observed is an agent Auro has seen that nobody declared. */
+  source: ObjectSource;
+
+  /** When Auro first saw it. Absent for one it has never seen. */
+  firstSeenAt?: utcDateTime;
+}
+
+model AgentSummaryPage is Page<AgentSummary>;
+
+/** A system a gateway route exposes as MCP tools (registry.resource of type system, with registry.tool rows). */
+model McpServerSummary {
+  id: uuid;
+  key?: string;
+  displayName?: string;
+  owner?: PrincipalRef;
+  source: ObjectSource;
+
+  /** How many of its active tools have a gateway route (a registry.tool row). */
+  toolCount: int32;
+}
+
+model McpServerSummaryPage is Page<McpServerSummary>;
+
+@route("rules")
+@tag("Rules")
+interface Rules {
+  /**
+   * Ordered by key. Every origin and status, unless origin or status names some.
+   * policy keeps the rules that at least one of the named policies holds.
+   */
+  @get list(
+    ...PageParams,
+    @query(#{ explode: true }) origin?: PolicyOrigin[],
+    @query(#{ explode: true }) status?: RuleStatus[],
+    @query(#{ explode: true }) @maxItems(50) policy?: string[],
+  ): RuleSummaryPage | ProblemResponse;
+
+  /** 404 not-found when no rule has the key, whatever its status. */
+  @get @route("{key}") get(@path @maxLength(128) key: string): RuleDetail | ProblemResponse;
+}
+
+@route("agents")
+@tag("Agents")
+interface Agents {
+  /**
+   * Active agents and vendor agents, ordered by key, then id, with an agent that
+   * has no key last. Every source, unless source names some.
+   */
+  @get list(
+    ...PageParams,
+    @query(#{ explode: true }) source?: ObjectSource[],
+  ): AgentSummaryPage | ProblemResponse;
+}
+
+@route("mcp-servers")
+@tag("McpServers")
+interface McpServers {
+  /**
+   * Active systems with at least one active tool that has a gateway route (a
+   * registry.tool row), ordered by key, then id, with one that has no key last.
+   */
+  @get list(...PageParams): McpServerSummaryPage | ProblemResponse;
+}
```

The strict server gains `RulesList`, `RulesGet`, `AgentsList` and `McpServersList`.

### `internal/api`, until they're served

- **`roles.go`:** four entries open to `readers`, admin and auditor, from the start. AURO-161 closed its entries with an empty `roles` slice, but the `console-api` spec now forbids that: "the role table has no leftovers" says no entry names an empty `roles` slice. So an approver gets 403 `no-role` now and after the operations are served, and admin and auditor reach the stub.
- **`unbuilt.go`:** the four methods answer 503 `unavailable`, before any query.
- **The ticket that serves an operation** replaces its stub with the handler. Its role entry doesn't change.

## Decisions

### 1. The shape is locked here, and the behaviour where it's served

The locked tests check the committed contract and access: 401 with no session, and 403 for a role that can't read. What the operations answer is left to the tickets that serve them, which write their own spec delta and tests from the doc comments above. Those comments cover:
- ordering, including where keyless rows go
- the filters, and what an empty filter means
- that `policies` lists every holder whatever its status
- that agents and MCP servers are active rows only
- what `toolCount` counts
- which identity `externalId` names, and when it's absent

This is AURO-161's decision 1. AURO-16 serves agents and MCP servers. AURO-165 serves the rules, beside AURO-162's `PoliciesGet`, which already reads `registry.rule` through `policy_rule`. If that takes AURO-165's plan over the cap, the rules get a ticket of their own.

### 2. Rules are their own collection, by key

A rule is shared by key across policies (ADR-037), so `/rules/{key}` is the natural address, as `/policies/{key}` is for a policy. The list carries each rule's policies, so the screen's "Used in" needs no second call. That's a bounded relation on one item, so it's an ordinary field, not a count ADR-033 forbids. `PolicyRule.activePolicyCount` stays as it is.

### 3. Agents and MCP servers are two collections

They come from different tables:
- agents are principals
- MCP servers are systems with tools

One list would need a type the vocabulary doesn't have, and a cursor across two tables. The screen reads both and shows them in one table with a Type column, as the mock-up does. A registry holds few of each, so two small reads are cheap.

### 4. "Found, not registered" is a filter, not an operation

An agent Auro has seen that nobody declared is already a principal with `source = observed`. So `GET /agents?source=observed` is that section, and `source=declared&source=seeded` is the registry table. It's a separate requirement in the spec, because it depends on Nabeel's or Thahsan's decision 3 in the sprint plan. If the answer is no, an amendment takes out that requirement and the `source` parameter, and Thahsan retires the "source filter" test file with its line in `tests.lock`. `v1` only grows, so it can be added back later.

An observed agent has no key and no name: `registry.ObservePrincipal` inserts it with neither, and only a person's sign-in names an observed principal later. So `AgentSummary` carries `externalId`, the subject of its earliest identity, the client id the gateway names it by. That's an app's id, not personal information, and it's what the screen's Name column shows for a nameless row.

The mock-up's "Where found" and "Seen" columns aren't in it. Where Auro found an agent is its `principal_identity` issuer, which is vendor detail. Seen is a count. Both wait for the Sprint 3 import and real-stats work. The mock-up tags the whole section 2027, which decision 3 may weigh.

### 5. No Microsoft inventory fields yet

AURO-295's docs pass found that Microsoft's inventory gives each agent:
- a status: draft, published or quarantined
- channels
- generative or classic orchestration
- connectors

None has a registry column or vocabulary value, and ADR-009 keeps vendor detail out of core tables. The Sprint 3 ticket that imports the tenant's agents designs neutral columns for them, once Piyal's tenant checks report. That ticket then adds fields to `AgentSummary`.

### 6. AURO-207 doesn't ride along

AURO-207 adds a system to `ResourceRef`, and fills it in the approvals handlers and the approval panel. That's handler and console work, beyond a read-only contract, and these screens don't need it. Both change `console.tsp`, so whoever lands second reruns `make generate`.

### 7. One sub PR, not direct commits

The code is one group of about 250 changed lines, not counting generated files. A final PR with no sub PRs also counts:
- the plan's own files, about 520 lines
- the archive's copy of the delta into `openspec/specs/`, about 100
- the locked tests

That's well over 600. So group 1 goes in one sub PR, `AURO-208/kishon/ConsoleContract-Api`, into the feature branch. A final PR that follows sub PRs has no cap.

## Data changes

None. No migration, seed edit or backfill.

## Test strategy

**Locked** (by the plan's reviewer, through `/tests-from-plan`, in `tests/acceptance/auro-208-console-contract/`):
- **Shape scenarios** read the committed `api/openapi/openapi.yaml` and list `api/jsonschema/`, using AURO-161's helpers. A field that "is" a named schema may be a direct `$ref` or an `allOf` holding only that `$ref`.
- **"No session" and "a role that can't read"** go over HTTP through `api.NewHandler` on the `authtest` fakes. Both stay true once the operations are served.

**Unit** (in `internal/api`):
- admin and auditor reach each stub, which answers 503 `unavailable`
- `TestEveryOperationHasARole` and `contract_test.go`'s conventions still pass

**`make check`** also typechecks the console against the regenerated Orval client, and builds `auro_models`.

**No walkthrough.** Nothing a person can see changes.

## Non-functional requirements

- **Performance:** N/A here. Every list pages, with at most 200 items a page.
- **Security:** no new way in. The four operations are open only to admin and auditor, who already see these rules in a policy's detail and these principals in the decision log. Until served, they answer 503 before any query.
- **Accessibility:** N/A, with no UI.
- **Privacy:** every new shape is metadata (ADR-022). The spec extends the Metadata-only check to them. An agent's owner is a person's principal reference, which admin and auditor already see on decisions.

## Rollout and rollback

It merges to `develop` and deploys nowhere by itself. The new operations answer 503 until served, so a screen built against them shows its error state, not wrong data.

To roll back, revert the squash commit. There's no data to undo, but the screens that import the new client break.

## Observability

Nothing new. The new paths log `api.request` lines like every other operation, and the 503s answer before any query.

## Risks

- **[Nabeel's or Thahsan's decision 3 says no]** → "Found, not registered" isn't wanted for the MVP. Mitigation: it's one requirement, one parameter and one locked test file, removed by amendment (decision 4).
- **[The Sprint 3 import needs a different agent shape]** → fields are added to `AgentSummary`. That's additive, so nothing already built breaks.
- **[AURO-165 goes over the cap with the rules handlers]** → the Rules screen stays on mocks longer. Mitigation: the rules get a ticket of their own (decision 1).
- **[AURO-146 changes the seeded rules]** → only the serving ticket's counts depend on it. This plan's scenarios name no seeded rule.
- **[AURO-207 regenerates at the same time]** → conflicts in generated files. Whoever lands second reruns `make generate`. Never merge generated files by hand.

## Stop and amend, specific to this plan

- Any change to a shape in Interfaces once the plan merges. AURO-165 and AURO-209 build against the mocks from then on.
- Nabeel's or Thahsan's decision 3, if it says no (decision 4).

## I'm not sure about

Thahsan answered these on 11 Dec, on #593.

- **Who serves the rules.** AURO-165, the Rules screen, beside `PoliciesGet` (decision 1).
- **Two lists, not one.** Two (decision 3).
- **What counts as an MCP server.** A system with an active tool that has a `registry.tool` row (Context).
- **Policies on every rule row.** On the list. A rule sits in a handful of policies, and the page cap bounds the response (decision 2).
- **`policy` by key.** Keys. Rules and policies are both addressed by key, and a key is an identifier, not a name, so it's within the console's URL rule.
- **When to lock the tests.** Right after the plan merges, with the "source filter" scenario in a file of its own. If decision 3 says no, the amendment removes the requirement, and Thahsan retires that file and its line in `tests.lock`.
