# Tasks: AURO-64 the demo console

Foundations first: contract, then Go reads, then the API, then the screens. Each group stays under 600 changed lines, excluding generated files, so it can be one sub PR into `AURO-64/kishon/DemoConsole`. The gate before group 1 is the reviewer's locked tests from `specs/console-api`, written with `/tests-from-plan`. The implementer never edits them.

AURO-67, AURO-71 and AURO-85 are on `develop` and merged into the feature branch. Amended on 16 November: group 3a and the Approve and Deny buttons are out of this change (design.md). Groups 4 and 5 need AURO-86's primitives on `develop` and merged into the feature branch.

## 1. The contract

- [x] `api/typespec/console.tsp` exactly as `design.md` writes it, imported from `main.tsp`; it declares no `Problem`, `uuid`, page model, `cursor`, `limit` or `vocab.*` enum of its own
- [x] `make generate`; commit the regenerated OpenAPI, JSON Schema, Go, console and Python output
- [x] `make check` passes, including `check-generated` and `internal/api/contract_test.go`

## 2. Go reads

- [x] `sqlc.yaml`: entries for `internal/decisionlog`, `internal/approvals` and `internal/evidence`
- [x] `internal/decisionlog`: `queries.sql` with the list query (latest row of each chain, filters, keyset on `page.Cursor`, `limit + 1`, and only the `registry` columns the refs need) and the detail query with the capped `history` walk over `supersedes_id` and earlier rows with the same `approval_id`; `NewReader`, `Reader`, `ListFilter`, `ErrNotFound`; zero `From` and `To` default to 30 days ago and now
- [x] `internal/approvals`: the list query by status, keyset on `requested_at`, and `Get` by id, unless T-004 already provides them
- [x] `internal/evidence`: `New` opening `AURO_EVIDENCE_DIR` with `os.Root`; `List`, keyset on `created_at`; `File` with the SHA-256 check; `ErrNotFound`, `ErrNotReady`, `ErrMissing`, `ErrMismatch`
- [x] Unit tests: `Packs` refuses an escaping key, a missing file and a mismatched hash; reader tests on `dbtest` with the seed, through `PoolAs(t, "auro_registry")`

## 3. The API

- [x] `internal/api`: the `Decisions`, `Approvals` and `Evidence` fields on `Server`; `decisions.go`, `approvals.go` and `evidence.go` as methods on it; `DecisionsGet` composes the decision with `approvals.Reader.Get`; a bad cursor is 400 `invalid-request`
- [x] `roles.go`: the strict middleware keyed by Go method name, such as `DecisionsList` (decisions and evidence for `admin` and `auditor`, approvals for `admin`, `approver` and `auditor`, `GetMe` for any session), answering `writeProblem` with `no-role`, and refusing an operation with no entry; passed to the strict handler in `server.go`'s `apiHandler`; a unit test that every operation has an entry
- [x] Download: 409 `not-ready`, 404 `not-found`, 500 `internal` on a missing file, a mismatch or a refused key with an `evidence.file_failed` line, `Content-Disposition: attachment`
- [x] `cmd/registry/config.go`: build the three readers on the pool and pass them in `&api.Server{...}`; read `AURO_EVIDENCE_DIR`, refusing to start if it is set but missing
- [x] `deploy/.env.example`: `AURO_EVIDENCE_DIR=demo/northwind/evidence`; `scripts/run-registry.sh` passes it on
- [x] `deploy/compose/coolify.yaml`: the `evidence-packs` volume, mounted read-only on `registry` at `/var/lib/auro/evidence`, with `AURO_EVIDENCE_DIR` set to it; `docs/DEPLOYMENT.md`: the step that copies the sample into the volume with the commands in `design.md`, looking up Coolify's prefixed volume name, and inserts its `evidence.pack` row on an already-seeded database, with `ON CONFLICT (id) DO NOTHING`
- [x] Seed: one `ready` `evidence.pack` row; `demo/northwind/evidence/northwind/privacy-act-starter-sample.pdf`, marked as a sample
- [x] The locked tests pass locally with `-tags acceptance`

## 3a. Connect's token in the role table

Removed on 16 November. AURO-64 reaches `develop` first, because AURO-76 is still a draft (#286) and AURO-28 needs this change there by Tue 17 Nov. AURO-76 adds the `connectToken` kind in its own plan, and the requirement "Connect's token through the role table" is removed from `specs/console-api`.

## 4. Decisions screen

- [x] Links to the three screens in `SessionFrame`; `/` redirects to `/approvals` for an approver-only session, and to `/decisions` otherwise
- [x] `features/decisions`: services over `useDecisionsListInfinite` and `useDecisionsGet`; `DecisionListSection` with Load more, `DecisionDetailSection`; Views for the table, Who with "for", result labels, source names, and the detail panel with approval and history; denied and error show `problemOf(error)?.title`
- [x] `routes/decisions.tsx`: validated search params `entryPoint`, `result`, `decision`, and no cursor; a filter change replaces history, opening a decision adds to it
- [x] Vitest on Views and Sections with Orval's MSW handlers; plain Vitest on `result-label` and search-param validation

## 5. Approvals and evidence screens

- [x] `features/approvals`: `useApprovalsListInfinite`, `ApprovalInboxSection`, Views, read-only (#242). Amended on 16 November: Approve and Deny move to a follow-up T1 ticket (AURO-28, design decision 7)
- [x] `routes/approvals.tsx` with a validated `status` param
- [x] `features/evidence`: `useEvidencePacksListInfinite`, `EvidencePackListSection`, Views; Download is a plain link to `/api/v1/evidence-packs/{id}/file`
- [x] `routes/evidence.tsx`
- [x] Vitest on Views and Sections (#242, #281)

## 6. Close

- [x] Playwright: direct loads of `/decisions?entryPoint=hook&result=deny&decision=<id>`, `/approvals`, `/evidence`; the bad-value fallback
- [x] `EXPLAIN ANALYZE` of the list query with 100,000 synthetic rows; the result noted on the final PR. Run on 16 November: p95 12.6 ms at most, against 300 ms
- [x] The walkthrough in `design.md` on a laptop, keyboard only for one pass, noted on the final PR. Passed on 16 November as admin, approver and auditor
- [x] On Plane: a follow-up ticket for the walkthrough repeated on UAT with Entra before Thu 26 November. Amended on 16 November: it moves out so the final PR can reach `develop` by Tue 17 Nov, as AURO-76's walkthrough moved to AURO-124. AURO-123, which runs AURO-62's walkthrough with AURO-64's three checks added (#255), if Thahsan agrees
- [x] On Plane: the follow-up T1 ticket for Approve and Deny, with AURO-64's criterion "approve from console works" moved to it: AURO-125
- [x] `/self-review`
- [x] Final PR into `develop` archives this change
