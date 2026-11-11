Tier: T2

# AURO-73: approved-model list

Plane: AURO-73, "MA-001 · Approved-model list and gateway check (demo)".

## Problem

A client has to be able to say which models may receive which data, and Auro has to refuse a request that breaks that, with a reason an auditor can read. ADR-020 allows only two models to receive personal information: `gpt-4.1-mini` 2025-04-14 and `gpt-4o` 2024-11-20, as Standard deployments in Canada East. Today the repo has no shape for that list and nothing reads it.

The refusal itself is a rule, and ADR-029 puts rules in Cedar. So this change gives the list its shape and its loader, and the Approved models pack in D-002 judges requests against it (AURO-89, #101).

Who has it: the Northwind demo on 1 December, where the intake assistant pointed at an unlisted model must be blocked with a plain reason (scene 3, `docs/data-model.md`). Why now: it's urgent for the demo milestone, and the pack, the entity mapping and apply all need the file first. The shape and loader don't depend on the Authorizer, the engine or apply, so they can be built and tested before those land.

Tier T2: `resources/models.yaml` is a new contract that clients write.

## What this change owns

The tickets it depends on haven't started. This change builds only what belongs to MA-001, as a domain package with no transport, and leaves the wiring to those tickets:

| Piece | Here | Wired by |
|---|---|---|
| `models.yaml` shape, as TypeSpec and generated JSON Schema | Yes | |
| Loading and validating the file into plain Go values | Yes | R-003 (AURO-17) loads it at apply |
| Conditions, checked once at load against the entry's own deployment | Yes | |
| The check: model and data classes on each request | No | D-002's Approved models pack, as Cedar forbids over `model` entities that R-003 builds at apply (AURO-89) |
| The reason and code on a deny | No | AURO-89's contract: `forbidden` with the rule that matched, or `unknown_resource` for an unlisted model. There's no version-mismatch cause, because a key names one pinned deployment |
| The list version on a decision | No | The row's `apply_id`, because the file is in the policy repo at the apply's commit once R-003 loads it |
| The ext_authz server that asks the Authorizer | No | D-001 (AURO-18) |

## Non-goals

- The ext_authz server, the gateway route or the hook. Those belong to D-001, B-001 and HK-001.
- Writing decision rows, or a migration. The decision row's `reason`, `reason_code` and `apply_id` already exist (AURO-67).
- Loading the list into `registry.model` and `registry.model_approval`. That's R-003 and L-001.
- Judging requests, in Go or in Cedar. The Approved models pack is D-002's, and the Cedar entity mapping is AURO-89's.
- Route rules, where personal information is sent to a model approved for it. That's D-004.
- Approval history, owners, review dates and evidence. That's MA-002 (AURO-75).
- A console page, a test harness or a deployment gate, as the ticket says.
- Fixing the seed's Model Y, which doesn't match ADR-020. That's DM-002 (AURO-63).

## Blast radius

| Kind | Touched |
|---|---|
| Contracts | New `api/typespec/models.tsp`, imported from `main.tsp`, in its own `@jsonSchema` namespace `AuroFiles`, using `DataClass` from `vocab.tsp` on `develop`, and the generated `api/jsonschema/ModelList.json` and friends. `openapi.yaml` and the generated Go, console and Python API types are unchanged, because the OpenAPI emitter only writes the `Auro` namespace |
| Modules | New Go area `internal/models` |
| Dependencies | `github.com/santhosh-tekuri/jsonschema/v6` goes from indirect to direct in `go.mod`. It's already in the module graph. `go.yaml.in/yaml/v3` is already direct, from AURO-71 |
| Demo | New `demo/northwind/resources/models.yaml` |
| Tables, endpoints, jobs, flags | None |

Clashes with active plans:

- **AURO-85** (API conventions) is on `develop` and merged into the feature branch. It added `vocab.tsp` with `DataClass`, which this change imports. ADR-030 doesn't judge `models.tsp`, because it's a file contract.
- **AURO-64** (`DemoConsole`, plan open) also imports `vocab.tsp`, and adds `console.tsp`. Both changes add an import to `main.tsp` and regenerate `api/jsonschema/`, and generated files are regenerated, never merged by hand.
- **AURO-89** (Authorizer decision contract, plan PR #101 open). Settled on #101: the model rule lives only in the Approved models pack, with no Go check in the meantime. This change keeps the file, its TypeSpec, `Parse` and the Northwind file, and the models become Cedar `model` entities at apply. If D-002 slips, scene 3's model rule waits for it, and that risk is #101's. Both changes put file contracts in `AuroFiles`, add an import to `main.tsp` and regenerate `api/jsonschema/`.
- **AURO-71** (`ConsoleLogin`) is on `develop`. It promoted `go.yaml.in/yaml/v3`, the same YAML library this change uses.
- **AURO-5** and **AURO-67**: no overlap.
- **MA-002** (AURO-75, not planned yet) will extend `models.yaml`, so its plan should build on this shape.
