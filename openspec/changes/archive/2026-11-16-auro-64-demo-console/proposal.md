Tier: T2

# AURO-64: the demo console

Plane: AURO-64, "DM-003 · Demo console: decision list and evidence pack". Author: Kishon (`kishon`).

## Problem

Scene 5 of the 1 December demo, "Prove", shows every decision Auro made or observed, from all three entry points, in one list with its rule and reason. It shows the approvals inbox, and it lets someone download a privacy evidence pack. The ticket's acceptance criteria are "Shows the demo's decisions live; approve from console works". Amended on 16 November: "approve from console works" moves with the Approve and Deny buttons to their own follow-up ticket (Non-goals).

Today the console has sign-in and a session frame, from AURO-71, and the API has one operation, `GET /api/v1/me`, with the conventions AURO-85 set (ADR-030). There is no read API for decisions, approvals or evidence packs, so nothing the Authorizer, the hook or Connect writes can be seen anywhere but in Postgres or Langfuse.

Who has it: the demo audience, and the person running Scene 5. Later, admins and auditors in U-003 and U-004, which build on this. Why now: code freeze for the demo is Thu 26 November. The plan needs approving this week so the build fits Sprint 1 (9 to 27 November).

Tier T2, because it adds operations and models to the Auro API contract (ADR-007). The shared pieces it builds on, `Problem`, `Page<T>`, `PageParams` and the vocabulary, landed on `develop` first with AURO-85.

The ticket is 3 points, and this plan is larger. It covers the read API as well as the screens, because no other ticket owns that API. The tech lead should re-estimate it.

## Non-goals

- **Approving or denying.** T-004 (Approvals service) owns that operation in the contract and its handler. This change doesn't define it. Amended on 16 November: it doesn't call it either. T-004's operation reaches `develop` only after this change, so the console's Approve and Deny buttons are a follow-up T1 ticket (AURO-28, design decision 7), and the inbox here is read-only.
- **Sign-in, sessions, `/api/v1/me` and roles.** AURO-71 owns these. This change uses its session check and its roles.
- **The API conventions.** AURO-85 owns `common.tsp`, `http.tsp`, `vocab.tsp`, `validate`, the Problem writers and `internal/page`. This change uses them and changes none of them.
- **The UI primitives.** The eight primitives the demo needs (ADR-016) come from AURO-86, which has its own plan.
- **The console shell.** The sidebar, header and role-based layout belong to U-001. This change adds only links to its three screens in AURO-71's `SessionFrame`.
- **Generating an evidence pack.** V-003 owns the generator, in Sprint 3. The console lists packs and downloads a ready one. There's no Generate button.
- **Searching by principal or rule, and the full decision chain view.** These are U-004. The demo list filters by entry point and result only.
- **Hash-chain verification and the tamper check.** These are V-001. The detail view shows `hash` and `prev_hash` as stored.
- **SIEM export.** V-005.
- **Writing to any table.** Every operation here is a read.

## Blast radius

| Kind | Touched |
|---|---|
| Contract | New `api/typespec/console.tsp`, imported from `main.tsp`: models for decisions, approvals and evidence packs, three page models from `Page<T>`, three enums that aren't `vocab.*`, and five read operations under `/api/v1`. It reuses `common.tsp`, `http.tsp` and `vocab.tsp` from AURO-85. Regenerates `api/openapi/`, `api/jsonschema/`, `internal/api/generated/`, `console/src/shared/api/` and the Python models |
| Modules (Go) | New: `internal/decisionlog` (read queries only; the writer arrives with D-001), `internal/evidence` (pack reads and files). Approval reads go in `internal/approvals`, shared with T-004. Changed: `internal/api` gains three fields on `Server`, `decisions.go`, `approvals.go`, `evidence.go` and `roles.go`, and `server.go`'s `apiHandler` passes the role table to the strict handler; `cmd/registry/config.go` builds the readers; `sqlc.yaml` gains three entries. |
| Modules (console) | New: `src/features/decisions`, `src/features/approvals`, `src/features/evidence`, and the routes `/decisions`, `/approvals`, `/evidence`. Changed: `features/session/containers/SessionFrame.tsx` gets the links, and `src/routes/index.tsx` redirects to `/approvals` for a session whose only role is `approver`, and to `/decisions` otherwise |
| Dependencies | None |
| Tables | Read only: `decisions.decision`, `approvals.approval`, `evidence.pack`, and `registry.principal`, `resource`, `rule`, `policy` for names, joined across areas (see `design.md`). No migrations |
| Seed | `demo/northwind/seed.sql` gains one `ready` row in `evidence.pack`. A fictional sample pack file is added under `demo/northwind/evidence/` |
| Endpoints | `GET /api/v1/decisions`, `GET /api/v1/decisions/{id}`, `GET /api/v1/approvals`, `GET /api/v1/evidence-packs`, `GET /api/v1/evidence-packs/{id}/file` |
| Config | `AURO_EVIDENCE_DIR`: the directory the registry binary reads pack files from. Set in `deploy/.env.example` for laptops and passed on by `scripts/run-registry.sh`. Set in `deploy/compose/coolify.yaml` for DAE, so it isn't a Coolify value |
| Deploy | `deploy/compose/coolify.yaml`: a named volume, `evidence-packs`, mounted read-only on `registry`. `docs/DEPLOYMENT.md`: a step that copies the sample pack into it, and inserts its row on a database seeded before this change |
| Logs | `evidence.file_failed` on a missing file, a hash mismatch or a refused key. Every request is already logged by `api.request` |
| Jobs, flags | None |

## Other plans

- **AURO-67, AURO-71 and AURO-85** are on `develop` and merged into the feature branch. Every table and the Northwind seed are AURO-67's. Sessions, roles and `SessionFrame` are AURO-71's. The contract's shared pieces, the handler chain, `validate` and `internal/page` are AURO-85's. If any of them changes, this plan follows by `-Plan` PR.
- **T-004 / AURO-28** (Approvals service). It owns approve and deny, and the `internal/approvals` package. This change adds only a read query to that package. T-004 plans against this change's `Approvals` interface and `ApprovalSummary`, and approve answers with `ApprovalSummary` (ADR-030), instead of defining its own. If T-004's plan already lists approvals, this change uses its operation and drops its own `GET /api/v1/approvals`, logged as a deviation. Amended on 16 November: T-004's group 1 waits for this change on `develop`, so the Approve and Deny buttons can't wait here for T-004's operation. They are a follow-up T1 ticket for Kishon, starting when T-004's final PR merges and landing by Wed 25 Nov (AURO-28, design decision 7). Both add files to `internal/api`, one per area, and a field to `Server`.
- **AURO-5** (`LocalStack`, implementing). It also adds lines to `deploy/.env.example`, as this change does for `AURO_EVIDENCE_DIR`. Both only add lines, and whichever merges later resolves the conflict.
- **AURO-73** (approved-model list, plan PR open). It imports `vocab.tsp` from `develop`. Both changes add an import to `main.tsp` and regenerate `api/jsonschema/`, and generated files are regenerated, never merged by hand.
- **CN-001 / AURO-76 and D-001.** They use the same `vocab.tsp` enums. D-001 adds the writer to `internal/decisionlog` beside this change's reader.
- **AURO-76** (Connect's runs, implementing) also clashes in `internal/api`, in a way Git won't show. Its five `ConnectRuns` operations, which only Connect's service token may call, reach the same `api` handler as this change's role table. The table has no entry for them, so once both are on `develop`, every Connect call gets 403 `no-role`. `TestEveryOperationHasARole` fails on whichever lands second, so the clash can't merge unnoticed. Whichever lands second adds the `connectToken` kind (`design.md`). Amended on 16 November: AURO-64 lands first, because AURO-76 is still a draft (#286) and T-004 needs this change on `develop`. So AURO-76 adds the kind in its own plan, and group 3a and its requirement are removed from this change.
- **AURO-86** (console UI primitives). Its plan merged in #96, and its code is in review in #99 and #103. Groups 4 and 5 build on its `Table`, `Chip`, `Select`, `Card`, `DetailPanel`, `Link`, `Spinner` and `DescriptionList`, which join `Button` and `EmptyState` from `develop`. AURO-86 touches only `shared/components/ui/`, `tokens.css` and `routes/__root.tsx`, and this change touches none of them. AURO-86 merges into `develop` first, and reaches this feature branch through the daily merge of `develop`.
- **AURO-89** (Authorizer decision contract, plan PR #101 open). It writes `decisions.decision`, and this change only reads it. Both add an import to `main.tsp` and regenerate `api/` and the generated models, which are regenerated, never merged by hand.
- **AURO-25** (MCP routes, plan PR #92 open). No overlap: it touches `proto/`, `internal/toolaccess` and `internal/extmcp`, and none of this change's files.
- **U-001, U-003 and U-004** build on this change in Sprint 3. They replace the links in `SessionFrame` with the full shell, and extend the decisions and approvals features.
