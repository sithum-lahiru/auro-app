//go:build acceptance

package democonsole

// The tests read the seed and arrange the rows a scenario needs beyond it with
// plain SQL through dbtest's Pool, the container's superuser. Rows are committed
// as auro_migrate, the owner of every table, because the readers see them
// through other connections and AsRole always rolls back. Every name is
// qualified, every id is read as text, and every value is fictional Northwind
// data. The columns are AURO-67's contract.sql.

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

const (
	roleMigrate  = "auro_migrate"
	roleRegistry = "auro_registry"
)

// asOwner runs fn as auro_migrate and commits it.
func asOwner(t *testing.T, d *dbtest.DB, fn func(ctx context.Context, tx pgx.Tx) error) {
	t.Helper()
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+roleMigrate); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
	if err != nil {
		t.Fatalf("as %s, committed: %v", roleMigrate, err)
	}
}

// ownerExec runs one statement as auro_migrate and commits it.
func ownerExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	asOwner(t, d, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			return fmt.Errorf("%w\n%s", err, sql)
		}
		return nil
	})
}

func allStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	return collect(t, d, pgx.RowTo[string], sql, args...)
}

// collect runs a query on the pool and scans each row with scan.
func collect[T any](t *testing.T, d *dbtest.DB, scan func(row pgx.CollectableRow) (T, error), sql string, args ...any) []T {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	out, err := pgx.CollectRows[T](rows, scan)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return out
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// nullable is s, or NULL when s is empty.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// monthStart is the first instant, in UTC, of the month n months from now.
func monthStart(n int) time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
}

// newPrincipal commits a declared principal of type typ with a display name.
func newPrincipal(t *testing.T, d *dbtest.DB, typ, name string) string {
	t.Helper()
	id := newID()
	ownerExec(t, d, `
		INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
		VALUES ($1, $2::text::vocab.principal_type, $3, $4, 'declared', 'active', now(), now())`,
		id, typ, typ+":northwind-"+id, name)
	return id
}

// newResource commits a declared model resource with a display name.
func newResource(t *testing.T, d *dbtest.DB, name string) string {
	t.Helper()
	id := newID()
	ownerExec(t, d, `
		INSERT INTO registry.resource (id, type, key, display_name, source, status, created_at, updated_at)
		VALUES ($1, 'model', $2, $3, 'declared', 'active', now(), now())`,
		id, "model:northwind-"+id, name)
	return id
}

// newApply commits a finished apply.
func newApply(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	id := newID()
	ownerExec(t, d, `
		INSERT INTO registry.apply (id, commit_sha, started_at, finished_at, status)
		VALUES ($1, 'northwind-acceptance', now(), now(), 'applied')`, id)
	return id
}

// decisionRow is one row of decisions.decision. An empty field takes the
// column's default or NULL, and the zero row is a gateway decision that allowed
// a signed invoke a minute ago.
type decisionRow struct {
	id             string
	at             time.Time
	entryPoint     string
	kind           string
	actorID        string
	onBehalfOfID   string
	identification string
	resourceID     string
	routedToID     string
	dataClasses    []string
	result         string
	reason         string
	ruleID         string
	policyID       string
	applyID        string
	approvalID     string
	supersedesID   string
	latencyMs      *int32
	failure        bool
	hash, prevHash []byte

	// jsonb text for the content columns the API must never return.
	refs, findings, matched, usage string
}

func insertDecision(t *testing.T, d *dbtest.DB, row decisionRow) string {
	t.Helper()
	if row.id == "" {
		row.id = newID()
	}
	if row.at.IsZero() {
		row.at = time.Now().UTC().Add(-time.Minute)
	}
	if row.entryPoint == "" {
		row.entryPoint = "gateway"
	}
	if row.kind == "" {
		row.kind = "decision"
	}
	if row.identification == "" {
		row.identification = "signed"
	}
	if row.result == "" {
		row.result = "allow"
	}
	if row.reason == "" {
		row.reason = "Northwind acceptance decision."
	}
	if row.dataClasses == nil {
		row.dataClasses = []string{}
	}
	var latency any
	if row.latencyMs != nil {
		latency = *row.latencyMs
	}
	ownerExec(t, d, `
		INSERT INTO decisions.decision
		  (id, seq, "at", entry_point, kind, actor_id, on_behalf_of_id, identification, action,
		   resource_id, routed_to_id, data_classes, result, reason, winning_rule_id, winning_policy_id,
		   matched, apply_id, failure, approval_id, supersedes_id, refs, findings, usage, latency_ms,
		   prev_hash, hash)
		VALUES
		  ($1, nextval('decisions.decision_seq'), $2, $3::text::vocab.entry_point, $4, $5, $6,
		   $7::text::vocab.identification, 'invoke', $8, $9, $10::text[]::vocab.data_class[],
		   $11::text::vocab.result, $12, $13, $14, COALESCE($15::text::jsonb, '[]'), $16, $17, $18, $19,
		   COALESCE($20::text::jsonb, '{}'), COALESCE($21::text::jsonb, '{}'), $22::text::jsonb, $23,
		   $24, $25)`,
		row.id, row.at, row.entryPoint, row.kind, row.actorID, nullable(row.onBehalfOfID),
		row.identification, nullable(row.resourceID), nullable(row.routedToID), row.dataClasses,
		row.result, row.reason, nullable(row.ruleID), nullable(row.policyID),
		nullable(row.matched), nullable(row.applyID), row.failure, nullable(row.approvalID), nullable(row.supersedesID),
		nullable(row.refs), nullable(row.findings), nullable(row.usage), latency,
		row.prevHash, row.hash)
	return row.id
}

// insertDecisions commits n gateway decisions from start, three to each minute, so
// that rows share an instant and only the id orders them. It returns their ids.
func insertDecisions(t *testing.T, d *dbtest.DB, start time.Time, n int, actorID string) []string {
	t.Helper()
	var ids []string
	asOwner(t, d, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			INSERT INTO decisions.decision
			  (id, seq, "at", entry_point, kind, actor_id, identification, action, result, reason)
			SELECT gen_random_uuid(), nextval('decisions.decision_seq'),
			       $1::timestamptz + (g / 3) * interval '1 minute',
			       'gateway'::vocab.entry_point, 'decision', $2::uuid, 'signed'::vocab.identification,
			       'invoke'::vocab.action, 'allow'::vocab.result, 'Northwind paging decision.'
			FROM generate_series(0, $3::int - 1) AS g
			RETURNING id::text`, start, actorID, n)
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if len(ids) != n {
		t.Fatalf("inserted %d decisions, want %d", len(ids), n)
	}
	return ids
}

// approvalRow is one row of approvals.approval. The zero row is a pending invoke
// requested a minute ago that expires an hour after it was requested.
type approvalRow struct {
	status            string
	requestedAt       time.Time
	expiresAt         time.Time
	decidedAt         *time.Time
	decidedByID       string
	actorID           string
	onBehalfOfID      string
	resourceID        string
	ruleID            string
	policyID          string
	pendingDecisionID string

	// The content columns the API must never return: jsonb text, and plain text.
	context, note string
}

func insertApproval(t *testing.T, d *dbtest.DB, row approvalRow) string {
	t.Helper()
	id := newID()
	if row.status == "" {
		row.status = "pending"
	}
	if row.requestedAt.IsZero() {
		row.requestedAt = time.Now().UTC().Add(-time.Minute)
	}
	if row.expiresAt.IsZero() {
		row.expiresAt = row.requestedAt.Add(time.Hour)
	}
	var decidedAt any
	if row.decidedAt != nil {
		decidedAt = *row.decidedAt
	}
	ownerExec(t, d, `
		INSERT INTO approvals.approval
		  (id, status, requested_at, expires_at, decided_at, decided_by_id, note, actor_id, on_behalf_of_id,
		   action, resource_id, rule_id, policy_id, context, pending_decision_id, created_at, updated_at)
		VALUES
		  ($1, $2, $3, $4, $5, $6, $7, $8, $9,
		   'invoke', $10, $11, $12, COALESCE($13::text::jsonb, '{}'), $14, now(), now())`,
		id, row.status, row.requestedAt, row.expiresAt, decidedAt, nullable(row.decidedByID), nullable(row.note),
		row.actorID, nullable(row.onBehalfOfID), nullable(row.resourceID), nullable(row.ruleID), nullable(row.policyID),
		nullable(row.context), nullable(row.pendingDecisionID))
	return id
}

// packRow is one row of evidence.pack for the current month. A ready pack is
// finished when it was created.
type packRow struct {
	id         string
	key        string
	status     string
	storageKey string
	sha256     []byte
	createdAt  time.Time
}

func insertPack(t *testing.T, d *dbtest.DB, row packRow) string {
	t.Helper()
	if row.id == "" {
		row.id = newID()
	}
	if row.key == "" {
		row.key = "privacy-act-northwind-acceptance"
	}
	if row.createdAt.IsZero() {
		row.createdAt = time.Now().UTC()
	}
	var finished any
	if row.status == "ready" {
		finished = row.createdAt
	}
	ownerExec(t, d, `
		INSERT INTO evidence.pack
		  (id, pack_key, period_start, period_end, status, storage_key, sha256, created_at, finished_at)
		VALUES
		  ($1, $2, date_trunc('month', now())::date,
		   (date_trunc('month', now()) + interval '1 month' - interval '1 day')::date,
		   $3, $4, $5, $6, $7)`,
		row.id, row.key, row.status, nullable(row.storageKey), row.sha256, row.createdAt, finished)
	return row.id
}

// seededPack is the one ready evidence.pack row the seed gains in this change.
type seededPack struct {
	id, key, storageKey    string
	periodStart, periodEnd string // as Postgres writes a date: YYYY-MM-DD
	sha256                 []byte
}

// placeSeededPack reads the seeded pack's row and copies the sample file
// design.md commits, demo/northwind/evidence/<storage_key>, to the same key
// under the evidence directory, as the laptop's AURO_EVIDENCE_DIR would hold it.
func (e *env) placeSeededPack(t *testing.T) seededPack {
	t.Helper()
	packs := collect(t, e.db, func(row pgx.CollectableRow) (seededPack, error) {
		var p seededPack
		err := row.Scan(&p.id, &p.key, &p.storageKey, &p.sha256, &p.periodStart, &p.periodEnd)
		return p, err
	}, `
		SELECT id::text, pack_key, coalesce(storage_key, ''), sha256, period_start::text, period_end::text
		FROM evidence.pack WHERE status = 'ready'`)
	if len(packs) != 1 {
		t.Fatalf("the seed holds %d ready evidence packs, want the one design.md adds", len(packs))
	}
	p := packs[0]
	if p.storageKey == "" || len(p.sha256) == 0 {
		t.Fatalf("the seeded pack has storage_key %q and a %d-byte sha256, want both", p.storageKey, len(p.sha256))
	}
	if !filepath.IsLocal(filepath.FromSlash(p.storageKey)) {
		t.Fatalf("the seeded pack's storage_key %q isn't a path inside a directory", p.storageKey)
	}
	src := filepath.Join(root(t), "demo", "northwind", "evidence", filepath.FromSlash(p.storageKey))
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read the sample pack design.md commits: %v", err)
	}
	e.writeEvidence(t, p.storageKey, data)
	return p
}

// writeEvidence writes body at key under the evidence directory.
func (e *env) writeEvidence(t *testing.T, key string, body []byte) {
	t.Helper()
	path := filepath.Join(e.evidenceDir, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("make the directory for %s: %v", key, err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("write %s: %v", key, err)
	}
}

// newestSeededDecision is the id of the seed's newest decision.
func (e *env) newestSeededDecision(t *testing.T) string {
	t.Helper()
	ids := allStrings(t, e.db, `
		SELECT id::text FROM decisions.decision
		WHERE id::text = ANY($1) ORDER BY "at" DESC, id DESC LIMIT 1`, e.seededDecisions)
	if len(ids) == 0 {
		t.Fatal("the seed wrote no decisions")
	}
	return ids[0]
}
