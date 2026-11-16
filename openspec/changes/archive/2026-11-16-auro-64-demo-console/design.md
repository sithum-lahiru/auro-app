# Design: AURO-64 the demo console

The console reads three things through the Auro API: the decision log, the approvals inbox, and evidence packs. Every operation is a read, and the console makes no write. Amended on 16 November: T-004's approve and deny are called from a follow-up ticket, not this change (AURO-28, design decision 7). The tables and their meaning come from AURO-67's `contract.sql` and [docs/data-model.md](../../../docs/data-model.md). This change adds no table and no column.

Every operation follows ADR-030, and builds on what AURO-85 put on `develop`: `common.tsp`, `http.tsp` and `vocab.tsp` in the contract, and in Go the one strict `Server` inside `api.NewHandler`, `validate`, `writeProblem` and `internal/page`.

## Interfaces

### The contract

A new file, `api/typespec/console.tsp`, imported from `main.tsp`. It declares only what is this change's own. `uuid`, `Problem` and `Page<T>` come from `common.tsp`, `ProblemResponse` and `PageParams` from `http.tsp`, and `EntryPoint`, `Result`, `Identification`, `Action`, `PrincipalType`, `ResourceType` and `DataClass` from `vocab.tsp`. The three enums below aren't `vocab.*`: they mirror text columns with a check (`docs/data-model.md`), so they live here.

Routes are relative, because the `Auro` namespace carries `@route("/api/v1")`.

```diff
 // api/typespec/main.tsp
 import "./vocab.tsp";
 import "./common.tsp";
 import "./http.tsp";
+import "./console.tsp";
```

```tsp
// api/typespec/console.tsp
import "@typespec/http";
import "./common.tsp";
import "./http.tsp";
import "./vocab.tsp";

using Http;
using AuroHttp;

namespace Auro;

/** decisions.decision.kind */
enum DecisionKind { decision, observation }

/** approvals.approval.status */
enum ApprovalStatus { pending, approved, denied, expired, cancelled }

/** evidence.pack.status */
enum EvidencePackStatus { queued, generating, ready, failed }

/** A principal as the console names it. displayName is absent for an observed principal with no name. */
model PrincipalRef {
  id: uuid;
  type: PrincipalType;
  displayName?: string;
}

model ResourceRef {
  id: uuid;
  type: ResourceType;
  displayName?: string;
}

/** The winning rule. description is the plain-language line from the policy repo. */
model RuleRef {
  id: uuid;
  key: string;
  description?: string;
}

model PolicyRef {
  id: uuid;
  key: string;
  name?: string;
  version?: string;
}

/** One row of the decision log, as a list shows it. Metadata only (ADR-022). */
model DecisionSummary {
  id: uuid;
  at: utcDateTime;
  entryPoint: EntryPoint;
  kind: DecisionKind;
  actor: PrincipalRef;
  onBehalfOf?: PrincipalRef;
  action: Action;
  resource?: ResourceRef;
  dataClasses: DataClass[];
  result: Result;
  reason: string;
  rule?: RuleRef;
  policy?: PolicyRef;
  approvalId?: uuid;
}

model DecisionDetail {
  ...DecisionSummary;
  identification: Identification;
  routedTo?: ResourceRef;
  applyId?: uuid;
  latencyMs?: int32;
  failure: boolean;

  /** Lower-case hex. Absent until V-001 fills the chain. */
  hash?: string;

  prevHash?: string;
  approval?: ApprovalSummary;

  /** Earlier rows of the same chain, oldest first: a superseded observation, or the pending row an approval closed. */
  history: DecisionSummary[];
}

model DecisionSummaryPage is Page<DecisionSummary>;

model ApprovalSummary {
  id: uuid;
  status: ApprovalStatus;
  requestedAt: utcDateTime;
  expiresAt: utcDateTime;
  decidedAt?: utcDateTime;
  decidedBy?: PrincipalRef;
  actor: PrincipalRef;
  onBehalfOf?: PrincipalRef;
  action: Action;
  resource?: ResourceRef;
  rule?: RuleRef;
  policy?: PolicyRef;
  pendingDecisionId?: uuid;
}

model ApprovalSummaryPage is Page<ApprovalSummary>;

model EvidencePack {
  id: uuid;
  packKey: string;
  periodStart: plainDate;
  periodEnd: plainDate;
  status: EvidencePackStatus;
  createdAt: utcDateTime;
  finishedAt?: utcDateTime;

  /** Lower-case hex, present when status is ready. */
  sha256?: string;
}

model EvidencePackPage is Page<EvidencePack>;

@route("decisions")
@tag("Decisions")
interface Decisions {
  /**
   * Newest first, by at then id. Only the latest row of each correction chain.
   * from defaults to 30 days before now, and to to now.
   */
  @get list(
    ...PageParams,
    @query entryPoint?: EntryPoint,
    @query result?: Result,
    @query kind?: DecisionKind,
    @query from?: utcDateTime,
    @query to?: utcDateTime,
  ): DecisionSummaryPage | ProblemResponse;

  @get @route("{id}") get(@path id: uuid): DecisionDetail | ProblemResponse;
}

@route("approvals")
@tag("Approvals")
interface Approvals {
  /** Newest first, by requestedAt then id. Approve and deny belong to T-004. */
  @get list(
    ...PageParams,
    @query status?: ApprovalStatus = ApprovalStatus.pending,
  ): ApprovalSummaryPage | ProblemResponse;
}

@route("evidence-packs")
@tag("Evidence")
interface EvidencePacks {
  /** Newest first, by createdAt then id. */
  @get list(...PageParams): EvidencePackPage | ProblemResponse;

  /** A ready pack as an attachment, after checking its SHA-256. A pack that isn't ready answers 409 not-ready. */
  @get @route("{id}/file") download(@path id: uuid): {
    @header contentType: "application/pdf";
    @header contentDisposition: string;
    @body file: bytes;
  } | ProblemResponse;
}
```

`validate` checks every request against the contract before a handler runs, so a `limit` outside 1 to 200, an unknown enum value or a malformed `id` is a 400 `invalid-request`, never clamped. The operation IDs are `Decisions_list`, `Decisions_get`, `Approvals_list`, `EvidencePacks_list` and `EvidencePacks_download`.

The cursor is `page.Cursor` from `internal/page`, the last item's `(at, id)` on the list's main time. A `cursor` that `page.Parse` didn't write answers 400 `invalid-request`.

The Problem types this change uses: `invalid-request`, `no-session`, `no-role`, `not-found`, `internal` and `unavailable` from the shared writers, and its own `not-ready` for a download of a pack that isn't ready (409).

### Go

```go
package decisionlog // internal/decisionlog, reads only; D-001 adds the writer

type ListFilter struct {
	EntryPoint *string
	Result     *string
	Kind       *string
	From, To   time.Time    // zero From is now minus 30 days, zero To is now
	After      *page.Cursor // keyset: (at, id) strictly older
	Limit      int          // 1..200, already checked by validate
}

func NewReader(pool *pgxpool.Pool) *Reader
func (r *Reader) List(ctx context.Context, f ListFilter) ([]Summary, *page.Cursor, error)
func (r *Reader) Get(ctx context.Context, id uuid.UUID) (Detail, error) // ErrNotFound

package approvals // internal/approvals, shared with T-004
func NewReader(pool *pgxpool.Pool) *Reader
func (r *Reader) List(ctx context.Context, status string, after *page.Cursor, limit int) ([]Summary, *page.Cursor, error)
func (r *Reader) Get(ctx context.Context, id uuid.UUID) (Summary, error) // ErrNotFound

package evidence // internal/evidence

// New reads pack rows from pool and pack files from dir, through os.Root, so no
// storage key can reach outside it. dir "" opens no root, and File answers
// ErrMissing for every ready pack.
func New(pool *pgxpool.Pool, dir string) (*Packs, error)
func (p *Packs) List(ctx context.Context, after *page.Cursor, limit int) ([]Pack, *page.Cursor, error)

// File is a ready pack's bytes, after checking them against the row's sha256.
// ErrNotFound, ErrNotReady, ErrMissing when the row is ready but no file is
// there or New got no dir, ErrMismatch, or an error for a key os.Root refused.
func (p *Packs) File(ctx context.Context, id uuid.UUID) (Pack, []byte, error)

package api // internal/api

// Server gains one field per area. Zero fields are fine for routes that don't
// use them, so &api.Server{} still builds the AURO-85 handler.
type Server struct {
	Decisions *decisionlog.Reader
	Approvals *approvals.Reader
	Evidence  *evidence.Packs
}

```

The operations are methods on the one `Server`, one file per area: `decisions.go`, `approvals.go` and `evidence.go`. They map plain values to generated types and errors to Problems, and hold no rule. They sit behind what `NewHandler` already does: the request log, the cross-origin check, the session, `requireAnyRole` and `validate`. `api.request` is the one log line per request, and every response already carries `Cache-Control: no-store`.

**The detail.** `DecisionsGet` calls `decisionlog.Reader.Get`, and when the decision has an `approvalId`, `approvals.Reader.Get` for its `approval`. The handler composes the two, so neither area reads the other's tables.

**The role table.** `roles.go` is a strict middleware. The generated strict handler passes each middleware the operation's Go method name, not its OpenAPI operation ID, so the table is keyed by `GetMe`, `DecisionsList`, `DecisionsGet`, `ApprovalsList`, `EvidencePacksList` and `EvidencePacksDownload`. `apiHandler` in `server.go` passes it to `generated.NewStrictHandlerWithOptions` in place of today's `nil`. That is the only change to `server.go`, and the mux and its middleware order in `NewHandler` stay as they are. Decisions and evidence packs are for `admin` and `auditor`, approvals for `admin`, `approver` and `auditor`. Auditors read approvals because `status=approved` is an audit view, and they already see each approval through decision detail; only approve and deny, T-004's, need `admin` or `approver`. `GetMe` lets any session through, because `/api/v1/me` skips `requireAnyRole` on purpose (`server.go`). An operation with no entry is refused with `no-role`, so a new operation, such as T-004's approve, can't go out open by mistake. A session without one of the roles gets `writeProblem(w, 403, typeNoRole, title)`, and the middleware returns no response, so the strict handler writes nothing more. The title names the roles, such as "The decision list needs the admin or auditor role." A unit test fails if an operation in the contract has no entry. The table runs after `validate`, so a session with the wrong role that also sends a bad parameter gets the 400 first. It can't map the contract this way, because it already holds a role.

**Connect's token in the role table (amended 10 November 2026, and on 16 November).** Amended on 16 November: AURO-64 reaches `develop` first, so this change doesn't build it. AURO-76 amends its own plan to add it, and this paragraph stays as the design handed to it. AURO-76 adds five operations that only Connect's service token may call: `ConnectRunsCreate`, `ConnectRunsPutLabels`, `ConnectRunsPutInteractions`, `ConnectRunsSucceed` and `ConnectRunsFail`. Its `requireConnect` sends a request with Connect's token to the same `api` handler, so the request reaches this table. The table has no entry for those operations, so it would refuse every Connect call with 403 `no-role`. A role can't fix that, because `allows` reads roles from the session and a token request has none. `anySession` checks nothing, so only the mux's routing would keep sessions out. `access` therefore gains a third kind, `connectToken bool`, beside `roles` and `anySession`. `allows` passes a `connectToken` entry only when the context carries Connect's marker, and never on a session. `requireConnect` sets the marker in its `default:` branch, after the token matches, through `withConnect(ctx)`, under its own unexported context key. It isn't `requestInfo.principalID`, because a session sets that too. The five operations go in the table as `connectToken` entries, each with the title "Only Auro Connect can use this operation.", as `connectOnly` has, so a session the table refuses gets a Problem with a title. `TestEveryOperationHasARole` accepts the kind, and fails an entry that sets more than one kind. Whichever of AURO-64 and AURO-76 reaches `develop` second makes this change, and that is AURO-76.

**The download.** `evidence.go` calls `Packs.File`. `ErrNotFound` is 404 `not-found`, `ErrNotReady` is 409 `not-ready`, and `ErrMissing`, `ErrMismatch` or a refused key is 500 `internal`, logged as `evidence.file_failed` with the request ID and pack ID. Packs are a few MB, so the file is read whole before the hash check and nothing is sent until it passes. The success carries `Content-Disposition: attachment; filename="<packKey>.pdf"`.

`cmd/registry/config.go` builds the three readers on the registry's pool and passes them in `&api.Server{...}`. It reads `AURO_EVIDENCE_DIR`, and refuses to start if it is set but missing.

### Queries

Each area's SQL is its `queries.sql`, and `make generate` turns it into `internal/<area>/internal/queries` (ADR-028). This change adds three entries to `sqlc.yaml`: `decisionlog`, `approvals` and `evidence`.

The decision list is one query. It selects `decisions.decision` joined to `registry.principal` (twice), `resource`, `rule` and `policy`. Its `WHERE` clause holds `at >= $from AND at < $to`, so Postgres prunes partitions, plus the optional filters and the keyset `(at, id) < ($after_at, $after_id)`. It also has `NOT EXISTS (SELECT 1 FROM decisions.decision s WHERE s.supersedes_id = d.id)`, which hides superseded rows. It sorts by `at DESC, id DESC` and fetches `limit + 1` rows to know whether there's a next page. The approval list is the same shape on `requested_at`.

**A join across areas.** The two list queries, and `approvals.Reader.Get`, read `registry` tables from `decisionlog` and `approvals`. This is the only read across areas: neither of `decisionlog` and `approvals` reads the other's tables. ADR-028 says a read that truly needs a join across areas is raised in review, and this is one: a page needs names for four kinds of reference, and going through `internal/registry` would take four more queries per page and new exported functions. `auro_registry` already has `SELECT` on both schemas. The tech lead accepted it on this plan PR, on the condition that the queries select only the `registry` columns the refs need: ids, types, display names, keys, descriptions and versions.

`history` comes from a recursive walk of `supersedes_id`, plus earlier rows with the same `approval_id`. The pending row that opened an approval and the row its retry consumed both carry it (`docs/data-model.md`), so `decisionlog` never reads `approvals.approval` for it.

### Console

Folders follow ADR-017:

```
console/src/
  routes/
    index.tsx            redirect to /approvals for an approver-only session, else /decisions
    decisions.tsx        search params: entryPoint, result, decision
    approvals.tsx        search params: status
    evidence.tsx
  features/
    session/     SessionFrame gains links to the three screens
    decisions/   containers/ sections/ views/ services/ hooks/ utils/
    approvals/   containers/ sections/ views/ services/ hooks/
    evidence/    containers/ sections/ views/ services/ hooks/
```

- **Lists.** Each list uses its generated infinite hook, such as `useDecisionsListInfinite`, with `nextCursor` as the next page and a "Load more" action. The cursor stays out of the URL, so a reload starts at the first page (ADR-030). Filters and the selected decision stay in it.
- **Sections.** Decisions has `DecisionListSection` and `DecisionDetailSection`, approvals has `ApprovalInboxSection`, and evidence has `EvidencePackListSection`. Each has its loading, empty, error and denied branches. Denied and error show `problemOf(error)?.title`, from `shared/services/api-error.ts`.
- **Labels.** Result labels come from `features/decisions/utils/result-label.ts`. A decision reads Allowed, Blocked or Sent for approval. The pending row is never superseded, because the retry's allow row links to it by `approval_id`, so the label stays true after the approval is decided or expires. An observation reads No issue or Flagged.
- **Source names.** Entry points are named in `constants/` by what they are, not by vendor: `gateway` is "Auro gateway", `hook` is "Live hook", and `connect` is "Activity check". The values are vendor-neutral, and later hooks from other platforms share them, so the console never names a vendor here (ADR-009). Naming the vendor per row, from the data, is U-004's to decide.
- **Approve and Deny.** Amended on 16 November: not in this change. The inbox is read-only, and every role that can read it sees the same list. The follow-up T1 ticket adds the buttons: they call T-004's generated mutation hook, are shown to `approver` and `admin` from `use-me-query`, and on success invalidate the approvals and decisions queries (AURO-28, design decision 7).
- **Download.** A plain link to `/api/v1/evidence-packs/{id}/file`, so the browser handles the attachment and the session cookie.

## Data changes

No migration. AURO-67 owns every table.

The seed gains one `evidence.pack` row: `pack_key` `privacy-act-starter`, period the current month, `status` `ready`, `storage_key` `northwind/privacy-act-starter-sample.pdf`, and the file's `sha256`. The file lives at `demo/northwind/evidence/northwind/privacy-act-starter-sample.pdf`. It's a hand-made sample, a few pages of fictional Northwind data marked "Sample, not generated".

**Where the registry finds it.**
- **On a laptop,** the registry runs through `make run-registry`, and `scripts/run-registry.sh` passes on only the names it lists. `AURO_EVIDENCE_DIR` joins that list, and `deploy/.env.example` sets it to `demo/northwind/evidence`. The script runs from the repo root, so the relative path resolves.
- **On DAE and UAT,** `deploy/compose/coolify.yaml` gives `registry` a named volume, `evidence-packs`, mounted read-only at `/var/lib/auro/evidence`, and sets `AURO_EVIDENCE_DIR` to that path in the file itself, so it isn't a Coolify value. The image has no shell, and the registry mounts the volume read-only, so a step in `docs/DEPLOYMENT.md` copies the sample in once, through a throwaway container, from the same host shell step 3 uses for `docker login`. The repo isn't on the host, so the file goes over by `scp` first. Coolify prefixes a Compose volume's name with the resource's UUID, so the step looks the name up rather than assuming it:

  ```sh
  # On a laptop, from the repo root
  scp demo/northwind/evidence/northwind/privacy-act-starter-sample.pdf <coolify-host>:/tmp/

  # On the Coolify host
  VOL=$(docker volume ls -q --filter name=evidence-packs)   # such as <resource-uuid>_evidence-packs; exactly one
  docker run --rm -v "$VOL":/evidence -v /tmp/privacy-act-starter-sample.pdf:/in.pdf:ro alpine:3.20 \
    sh -c 'mkdir -p /evidence/northwind && cp /in.pdf /evidence/northwind/ && sha256sum /evidence/northwind/*.pdf'
  rm /tmp/privacy-act-starter-sample.pdf
  ```

  The printed SHA-256 matches the seed row's. The copy is mode 644, so the registry's `nonroot` user can read it. V-003's `evidence` service will mount the same volume read-write when it starts writing packs.
- **The row on an already-seeded database.** `docs/DEPLOYMENT.md` loads the seed once, and a second run fails on its fixed ids, so DAE never gets the new row from `seed.sql`. The same `DEPLOYMENT.md` step inserts that one row in the Postgres terminal, with the seed's fixed id and `ON CONFLICT (id) DO NOTHING`, so running it twice changes nothing. A fresh database gets the row from the seed as usual. The seed itself is otherwise unchanged.

Rollback: delete the seed row and the file. Nothing else depends on them.

## Test strategy

**Locked tests (T2).** The reviewer runs `/tests-from-plan` from the `console-api` spec. They are Go tests in `tests/acceptance/auro-64-demo-console/`, built as AURO-85's are: `api.NewHandler` with `auth.New` on the `authtest` fakes for sessions, and a logger writing to a buffer. The difference is the `Server`: its fields are the three readers on `dbtest.New(t)`, seeded with `Seed(t)`, through `PoolAs(t, "auro_registry")`, with a temporary evidence directory. Sessions with the roles a scenario needs come from signing in on the fake issuer. Requests go through `httptest`, and the tests assert only on status, headers, body and log lines. Rows a scenario needs beyond the seed, such as an approved approval or 120 decisions for paging, are inserted with `AsRole` as the database owner. They cover every `console-api` scenario: roles, all three entry points, superseded rows hidden, filters, paging, the limit and cursor refusals, detail and history, the metadata-only shape (read from `api/openapi/openapi.yaml`), the approval list, the evidence list, download, not-ready, missing file, hash mismatch and path escape.

The names they use that aren't on `develop` yet are the ones in the Go block above: the `api.Server` fields, `decisionlog.NewReader`, `approvals.NewReader` and `evidence.New`. The tests can't compile until group 3.

Amended on 16 November: there are no tests here for Connect's token. Group 3a and its requirement are removed, AURO-76's plan takes them, and `tests.lock` keeps its ten lines.

**Unit tests** run in `make check` on every PR:
- Go: the role table covers every operation, and `evidence.Packs` refuses an escaping key, a missing file and a mismatched hash.
- Vitest on Views: result labels, Who with "for", and the empty, error and denied branches.
- Vitest on Sections, with Orval's MSW handlers, including "Load more".
- Plain Vitest for the search-param validation.

**Playwright**, run locally with `make e2e`:
- Direct loads of `/decisions?entryPoint=hook&result=deny&decision=<id>`, `/approvals` and `/evidence`, checking that the same view appears.
- The bad-value fallback.

**Human walkthrough**, on a laptop after `make up`, `make db-reset` and `make run-registry`, signed in through Keycloak as the seeded admin, approver and auditor:
1. Scene 5's list shows all three sources.
2. Selecting a pending decision shows the approval.
3. `/approvals` lists the seeded pending approval, with no Approve or Deny buttons for any role. Amended on 16 November: approving from the console, and its UAT step with a fresh Scene 4 approval, move to the Approve and Deny follow-up.
4. An approver opening `/` lands on `/approvals`, and sees denied on `/decisions`. An auditor sees `/approvals` too.
5. The sample pack downloads.

The walkthrough is noted on the final PR, and repeated on UAT with Entra before the 26 November freeze. Amended on 16 November: the UAT repeat moves to a follow-up ticket, so the final PR doesn't wait on it.

## Non-functional requirements

- **Performance.** A page of 50 decisions in under 300 ms at p95 with 100,000 rows in the 30-day window. This is checked once with `EXPLAIN ANALYZE` on a laptop, after a script inserts synthetic Northwind rows. The script isn't committed. The query uses `decision_at` and prunes to one or two partitions. The `NOT EXISTS` uses `decision_supersedes`. The demo has hundreds of rows, not thousands, so this is headroom, not a demo risk. Not on the request path: these reads never touch the Authorizer or the hook.
- **Security.** Every operation needs a session, and Go checks the role (ADR-017). The console only hides buttons. Downloads open `storage_key` through `os.Root` on `AURO_EVIDENCE_DIR`, so nothing outside it can be read, and check the SHA-256 before sending. The service role `auro_registry` already has only `SELECT` on `decisions`, so the database refuses a write even if the code tried one.
- **Accessibility.** Primitives come from React Aria, through AURO-86. Results are text, not colour alone, because `Chip` always carries a label. The table and detail panel are keyboard reachable, and AURO-86's `DetailPanel` moves focus to its heading when a row is opened. Checked in the walkthrough with the keyboard only.
- **Privacy.** The API returns metadata only. No `refs`, `findings`, `usage`, `matched`, `context` or `note`, and a locked test reads the OpenAPI document to prove it. `reason` and `rule.description` come from the policy repo, not from a prompt. URLs carry only ids and fixed values (ADR-017). `api.request` logs the path without the query string. The seed and the sample pack are fictional Northwind data.

## Rollout and rollback

The change ships with the registry image (ADR-015). On DAE, the deploy that carries the change creates the `evidence-packs` volume, and the `docs/DEPLOYMENT.md` step copies the sample into it and inserts its `evidence.pack` row. Until the row is in, `/evidence` is empty. Until the file is in, a download answers 500 `internal` with a plain title, and logs `evidence.file_failed` with the pack ID. The rest of the console still works. If `AURO_EVIDENCE_DIR` isn't set at all, as on a laptop with an old `.env`, the same holds.

Rollback is pinning the previous `IMAGE_TAG`. Nothing is migrated, so nothing has to be reversed. If the console fails during the demo, the cut order's fallback is the Langfuse trace view plus approvals in Teams.

## Observability

- **Per request:** `api.request`, from AURO-85, with the request ID, path, status, duration and principal ID.
- **Download failures:** a missing file, a hash mismatch or a refused key logs `evidence.file_failed` at error, with the request ID and pack ID.
- **Within an hour of a fault:** a broken list shows as the console's error state, plus `api.request` lines with status 500 on `/api/v1/decisions` and an `api.failed` line in the registry log on DAE.

## Risks

- **T-004's approve operation is late or differently shaped.** Amended on 16 November: no longer this change's risk, because the buttons are a follow-up ticket. Without them, Scene 4 still approves in Teams (ADR-024 makes the console the fallback, not the primary).
- **AURO-86 isn't on `develop` when group 4 starts.** Medium, for the demo date. Groups 1 to 3 don't need it, so they go ahead in parallel. If group 4 needs a prop AURO-86 lacks, it goes into AURO-86's `deviations.md` while that change is open, or into a small follow-up T1 change after it merges.
- **Two owners in `internal/approvals`.** T-004 may already have a list query. Low; this change uses theirs if so, logged as a deviation.
- **The sample pack is mistaken for a real one.** Low. Its pages and its `pack_key` say sample, and V-003 replaces it.
- **The role table refuses Connect's runs.** High if missed, because every Connect call would get 403 once AURO-64 and AURO-76 are both on `develop`. `TestEveryOperationHasARole` fails on whichever lands second, so it can't slip through, and the `connectToken` kind in Go fixes it. Amended on 16 November: AURO-76 lands second, so the test fails on its branch until it adds the kind.
- **`history` gets too deep.** Low. Correction chains are one or two rows deep, and the recursive walk caps at 20.

**If this is wrong, and how we would know.** Before merge, a wrong shape, role or filter fails a locked test in CI, and a convention break fails `internal/api/contract_test.go`. After merge to DAE, a broken list shows as the error state, with 500 lines in the registry log. The reads touch no request path, so a fault can't block a model call or the hook.

## Stop and amend, specific to this plan

- Any operation that writes.
- Any response field that carries `refs`, `findings`, `usage`, `matched`, `context` or `note`, or any prompt or payload text.
- Any new dependency, including a UI library.
- Any change to a table, grant or migration.
- Any change to `common.tsp`, `http.tsp`, `vocab.tsp` or the middleware order in `NewHandler`. Those are AURO-85's, and land on `develop` under their own ticket. Passing the role table to the strict handler in `apiHandler` is planned, and isn't one of these.
- Filtering by principal or rule, or the full chain view. These are U-004.

## I'm not sure about

These are Kishon's open questions, raised for the reviewer on 3 November 2026 and revised on 5 November after AURO-85 and on 6 November after the review.

- **The join across areas.** Accepted on the plan PR, kept to the `registry` columns the refs need. See Queries.
- **How a pack file is served in the demo.** Object storage isn't set up. This plan uses a read-only volume on the VM, which the tech lead accepted until object storage exists. Azure Blob would replace it inside `internal/evidence`. It's not yet decided who makes the sample pack file: a hand-made PDF, or one exported from the real template once V-003 exists.
- **Which of AURO-64 and AURO-76 reaches `develop` first.** Raised on 11 November 2026. It decides whether group 3a stays in this change or AURO-76 amends its own plan. The working assumption is that AURO-76 lands first, because groups 4 to 6 and the UAT walkthrough are still ahead of AURO-64, which keeps group 3a. To confirm with Piyal this week, not at the final PR. Answered on 16 November: AURO-64 lands first. AURO-76 is still a draft (#286), and AURO-28 needs this change on `develop` by Tue 17 Nov. So group 3a is removed, and AURO-76 amends its own plan.
