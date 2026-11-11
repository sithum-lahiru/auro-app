# Design: AURO-73 approved-model list

## Interfaces

### The file: `resources/models.yaml`

The shape is TypeSpec, as ADR-014 says for policy YAML. One new file, `models.tsp`, is imported from `main.tsp`, and `make generate` emits `api/jsonschema/ModelList.json`, `ApprovedModel.json` and `ModelConditions.json`. The models sit in their own namespace, `AuroFiles`, marked `@jsonSchema`. The OpenAPI emitter writes every model in the `Auro` service namespace, used or not, so a model there would reach `openapi.yaml` and the three generated clients. Outside it, `openapi.yaml` doesn't change. It's the same trick `http.tsp` uses with `AuroHttp`, the other way round. A `using` only reaches its own file, so `models.tsp` has its own `using JsonSchema;` for `@uniqueItems`.

`DataClass` comes from `api/typespec/vocab.tsp`, which AURO-85 put on `develop` with all nine `vocab.*` enums (ADR-030). Its values are `phi`, `pii`, `pci`, `internal` and `public`, and `api/jsonschema/DataClass.json` is already generated. `main.tsp` already imports `vocab.tsp`, so `models.tsp` uses `DataClass` without declaring it.

```diff
 // api/typespec/main.tsp
 import "./vocab.tsp";
 import "./common.tsp";
 import "./http.tsp";
+import "./models.tsp";
```

`models.tsp` is a file contract for policy YAML, so it keeps snake_case. ADR-030's rules cover the API, and its conventions check in `make check` walks from the API's paths, so it never visits these models.

The file's models are sealed with `...Record<never>`, which TypeSpec 1.17 emits as `"unevaluatedProperties": {"not": {}}`. That makes the schema reject an unknown field, as `Parse` does. API models stay open, so the emitter's global `seal-object-schemas` option isn't used.

```tsp
// api/typespec/models.tsp
import "@typespec/json-schema";
import "./vocab.tsp";

using JsonSchema;
using Auro;

/** Shapes clients write as files. Not part of the Auro API. */
@jsonSchema
namespace AuroFiles;

/** resources/models.yaml: the models a client approves, and for which data. */
model ModelList {
  /** The file format. Only 1 exists. */
  schema_version: 1;
  models: ApprovedModel[];
  ...Record<never>;
}

/** One pinned deployment. A different version is a different model. */
model ApprovedModel {
  /** The stable key a route names, such as gpt-4.1-mini-canada-east. */
  @pattern("^[a-z0-9][a-z0-9.-]*$") key: string;
  display_name: string;
  /** The name people recognise, such as gpt-4.1-mini. */
  family: string;
  /** Adapter key, such as azure-openai. */
  provider: string;
  /** The pinned version date or tag. Never latest. */
  @minLength(1) version: string;
  /** The provider's deployment type, which on Azure decides where a prompt is processed (ADR-020). */
  deployment_kind: string;
  region: string;
  /** Where prompts are processed, as an ISO 3166-1 alpha-2 code. */
  @pattern("^[A-Z]{2}$") residency: string;
  /** Only approved passes. deprecated stops traffic now, the same as retired; MA-002 may soften it once there are review dates. */
  status: "approved" | "deprecated" | "retired";
  @minItems(1) @uniqueItems allowed_data_classes: DataClass[];
  conditions?: ModelConditions;
  ...Record<never>;
}

/** What the deployment itself must meet for the approval to stand. */
model ModelConditions {
  @pattern("^[A-Z]{2}$") residency?: string;
  @minItems(1) deployment_kinds?: string[];
  ...Record<never>;
}
```

The Northwind file, `demo/northwind/resources/models.yaml`, lists the two ADR-020 models for personal information and one model for non-personal data only:

```yaml
schema_version: 1
models:
  - key: gpt-4.1-mini-canada-east
    display_name: GPT-4.1 mini (Canada East)
    family: gpt-4.1-mini
    provider: azure-openai
    version: "2025-04-14"
    deployment_kind: standard
    region: canadaeast
    residency: CA
    status: approved
    allowed_data_classes: [public, internal, pii]
    conditions: { residency: CA, deployment_kinds: [standard] }
  - key: gpt-4o-canada-east
    # same shape, version "2024-11-20"
  - key: claude-sonnet-us
    # provider anthropic, residency US, allowed_data_classes [public, internal]
```

### The Go area: `internal/models`

This is a domain package (ADR-028), so it has no transport, no SQL and no logging. R-003 calls `Parse` at apply, and the models become Cedar `model` entities there (AURO-89). Nothing on the request path calls this package.

```go
package models

type DataClass string // "phi", "pii", "pci", "internal", "public"

type List struct {
	Models []Model
}

type Model struct {
	Key, DisplayName, Family, Provider, Version string
	DeploymentKind, Region, Residency, Status  string
	AllowedDataClasses []DataClass
	Conditions         Conditions
}

type Conditions struct {
	Residency       string
	DeploymentKinds []string
}

// Parse reads one models.yaml. Any problem fails the whole file.
func Parse(b []byte) (List, error)
```

**Parse** refuses a file that:

- is over 1 MiB, or has an unknown field
- has any `schema_version` other than 1
- repeats a `key`, or repeats a deployment (`provider`, `family`, `version`, `region` and `deployment_kind` together)
- has an empty `version`, or a floating one: `latest`, `*`, or anything ending in `-latest`
- has a data class that isn't in the enum, or repeats one
- has an `approved` model whose own `residency` or `deployment_kind` breaks its `conditions`. The approval would be a lie, so the file fails to load.

`conditions` are checked at load, against the entry's own `residency` and `deployment_kind`. Nothing here sees a request, so a deployment whose real SKU changes isn't caught here. That guard is Azure Policy and the SKU the registry records (ADR-020).

**The request check isn't here.** The Approved models pack judges each request, as forbids over the `model` entities R-003 builds from this list (AURO-89). A deny is `forbidden`, naming the rule, or `unknown_resource` for an unlisted model. A key names one pinned deployment, and the gateway routes to a `registry.model` row, never a bare name (`docs/data-model.md`), so there's no version to compare on each request.

## Data changes

None. No migration, no backfill. `registry.model` and `registry.model_approval` already hold every field in the file, and R-003 decides how it fills them.

## Test strategy

**Locked tests** (`/tests-from-plan`), in Go under `tests/acceptance/auro-73-approved-models/`, call only `Parse` against the Northwind file and against fixtures written by the test author. They cover every scenario in `specs/model-approval/spec.md` but one. The two schema scenarios validate with `santhosh-tekuri/jsonschema/v6`, which `tests/acceptance`, in the root module, can use once it's direct. "The generated schema is current" is covered by CI's `check-generated` job, not a locked test.

**Unit tests** in `internal/models` cover each Parse refusal. They also validate the Northwind file and the bad fixtures against the generated `ModelList.json` using `santhosh-tekuri/jsonschema`, so the schema and the Go loader can't drift apart. The agreement test covers only the refusals the schema can express: shape, types, patterns, the enum, unknown fields and `schema_version`. Uniqueness across entries, floating versions and conditions are checked only in Go.

**Human walkthrough:** none yet. The ticket's end-to-end criterion, where the intake assistant is blocked in the demo, can only be walked once D-001, D-002 and R-003 land. Their plans name that walkthrough.

## Non-functional requirements

- **Performance.** Not on the request path. `Parse` runs once per apply on a file capped at 1 MiB.
- **Security.** Fail closed: a bad file is an error, never a partial list, and an unknown field, floating version or class fails the file. yaml.v3's alias limits plus the 1 MiB cap stop expansion bombs.
- **Privacy.** The file holds model metadata only, no content or personal information (ADR-022). `Parse` errors name keys and fields, never values from a request.
- **Accessibility.** N/A, because there's no UI.

## Rollout and rollback

Nothing calls the package until R-003 does, so merging changes no behaviour. To roll back, revert the final PR.

## Observability

The package doesn't log. `Parse` returns an error naming the key and field, and R-003 reports it when an apply is refused.

## Risks

- **Low.** R-003 or AURO-89's entity mapping may need a field the file doesn't have. Adding one is a plan PR, and `schema_version` stays 1 while fields only grow.
- **Medium.** MA-002 will extend `models.yaml` with owners, review dates and evidence. `schema_version` is there so a later shape can be told apart.
- **Low.** `deployment_kind` and `region` are free text, so `Standard` and `standard` are different values. The Northwind file uses lower case. An enum waits until a second provider exists, because rules never name a vendor (ADR-009).

**If this is wrong, and how we would know.** Nothing calls the package until R-003 wires it in, and it never sits on the request path, so a mistake can't reach a request. A wrong refusal shows up as a failing locked test on this change's final PR, or in R-003's own tests when it starts calling `Parse`. A wrong shape shows up when `make generate` or the agreement test fails in CI. Each of those is a red build within minutes, not an incident, and a revert is one commit.

## Stop and amend

- MA-002's plan changes the `models.yaml` shape before this change merges.
- R-003 or AURO-89 needs a field or a refusal the file doesn't have.
- Anything asks this package to judge a request again.

## Alternatives considered

- **Wait for D-001, D-002 and R-003, and plan the whole path at once.** Rejected. The pack, the entity mapping and apply all need the file's shape first.
- **Keep `Check` as a Go check before Cedar for the demo.** Chosen in the first plan review, and replaced on #101. ADR-029 has every decision name the rule that made it, and a Go check before Cedar would be a second place a rule lives. The unknown-name check is the one exception, and it checks registration, not data.

## I'm not sure about

From Kishon, 4 November 2026, with the tech lead's answers from the plan reviews on 5 and 6 November:

- **When the ticket closes.** When this change merges. The end-to-end walkthrough, where the intake assistant is blocked in the demo, belongs to the plans that wire the pack and apply.
- **Where the check lives.** In the Approved models pack, in Cedar, with no Go check in the meantime (#101). If D-002 slips past the demo, scene 3's model rule waits for it, and that risk is #101's.
