//go:build acceptance

// Package store holds the locked acceptance tests of AURO-336's table and its read,
// on Postgres from migrations (design.md, "Test strategy"). They reach the change
// through plain SQL on dbtest databases, as AURO-67's locked tests do, and through
// decisionlog.NewReader's LatestResolved, the read design.md's "The Go surface"
// fixes for AURO-332. They're a package of their own because LatestResolved doesn't
// exist until group 1, and the rest of the change's tests mustn't wait on it.
//
// Each Test is one requirement of specs/resolved-models/spec.md, and each subtest
// one of its scenarios, by name.
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
)

// seedIssuer is the fictional issuer the seed puts its people under.
const seedIssuer = "https://id.northwind.test/realms/auro"

const (
	codeInsufficientPrivilege = "42501"
	codeRestrictViolation     = "23001"
)

// Requirement: The rows can't be rewritten.
func TestTheRowsCantBeRewritten(t *testing.T) {
	d := seeded(t)

	t.Run("a rewrite", func(t *testing.T) {
		id := newUUID()
		mustExec(t, d, `
			INSERT INTO decisions.model_response (decision_id, decision_at, model_id, requested_model, resolved_model)
			VALUES ($1::uuid, now(), $2::uuid, 'gpt-4o-2024-11-20', 'stub-model-a')`,
			id, resourceID(t, d, "model-x"))
		before := rowJSON(t, d, id)
		owner := queryString(t, d, `
			SELECT tableowner::text FROM pg_catalog.pg_tables
			WHERE schemaname = 'decisions' AND tablename = 'model_response'`)

		statements := []struct{ what, sql string }{
			{"an update", `UPDATE decisions.model_response SET resolved_model = 'stub-model-b' WHERE decision_id = $1::uuid`},
			{"a delete", `DELETE FROM decisions.model_response WHERE decision_id = $1::uuid`},
			{"a truncate", `TRUNCATE decisions.model_response`},
		}
		for _, s := range statements {
			var args []any
			if strings.Contains(s.sql, "$1") {
				args = append(args, id)
			}
			err := statement(t, d, owner, s.sql, args...)
			wantCode(t, s.what+" as "+owner+", the table's owner", err, codeRestrictViolation)
			if got := rowJSON(t, d, id); got != before {
				t.Errorf("after %s the row changed:\nbefore %s\n after %s", s.what, before, got)
			}
		}
	})

	t.Run("the registry's role", func(t *testing.T) {
		pool := newPool(t, login(t, d, "auro_registry"))
		_, err := pool.Exec(t.Context(), `
			INSERT INTO decisions.model_response (decision_id, decision_at, model_id, requested_model, resolved_model)
			VALUES ($1::uuid, now(), $2::uuid, 'gpt-4o-2024-11-20', 'stub-model-a')`,
			newUUID(), resourceID(t, d, "model-x"))
		wantCode(t, "an insert as a login holding auro_registry", err, codeInsufficientPrivilege)
	})
}

// Requirement: The newest resolved model per model key can be read.
func TestTheNewestResolvedModelPerModelKeyCanBeRead(t *testing.T) {
	t.Run("the newest per key", func(t *testing.T) {
		d := seeded(t)
		modelX, modelY := resourceID(t, d, "model-x"), resourceID(t, d, "model-y")

		// Three decisions a minute apart, in microseconds, as Postgres keeps them.
		first := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
		second := first.Add(time.Minute)
		third := second.Add(time.Minute)
		firstID, secondID, thirdID, yID := newUUID(), newUUID(), newUUID(), newUUID()

		// The second's report arrived before the first's.
		insert := func(id string, decidedAt time.Time, model string, resolved *string, arrived time.Time) {
			mustExec(t, d, `
				INSERT INTO decisions.model_response (decision_id, decision_at, model_id, requested_model, resolved_model, "at")
				VALUES ($1::uuid, $2::timestamptz, $3::uuid, 'gpt-4o-2024-11-20', $4::text, $5::timestamptz)`,
				id, decidedAt, model, resolved, arrived)
		}
		a, b := "stub-model-a", "stub-model-b"
		insert(firstID, first, modelX, &a, third.Add(2*time.Minute))
		insert(secondID, second, modelX, &b, third.Add(time.Minute))
		insert(thirdID, third, modelX, nil, third.Add(3*time.Minute))
		insert(yID, second, modelY, nil, third.Add(time.Minute))

		pool := newPool(t, login(t, d, "auro_registry"))
		reader := decisionlog.NewReader(pool)
		got, err := reader.LatestResolved(t.Context())
		if err != nil {
			t.Fatalf("LatestResolved as a login holding auro_registry: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("LatestResolved gave %d entries, want exactly one, model-x's: %+v", len(got), got)
		}
		e := got[0]
		if e.ModelKey != "model-x" {
			t.Errorf("the entry's ModelKey is %q, want model-x", e.ModelKey)
		}
		if e.Resolved != b {
			t.Errorf("the entry's Resolved is %q, want %s, the second decision's", e.Resolved, b)
		}
		if want := uuid.MustParse(secondID); e.DecisionID != want {
			t.Errorf("the entry's DecisionID is %s, want %s, the second decision's", e.DecisionID, want)
		}
		if !e.DecidedAt.Equal(second) {
			t.Errorf("the entry's DecidedAt is %s, want %s, the second decision's time", e.DecidedAt, second)
		}
	})
}

// seeded is a migrated dbtest database with the Northwind seed.
func seeded(t *testing.T) *dbtest.DB {
	t.Helper()
	d := dbtest.New(t)
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = '`+seedIssuer+`'`)
	d.Seed(t)
	return d
}

// login creates a login in role and returns its DATABASE_URL. The name is its own,
// so it can't meet another database's login on the same server.
func login(t *testing.T, d *dbtest.DB, role string) string {
	t.Helper()
	name := role + "_login_" + randomHex(6)
	password := randomHex(16)
	mustExec(t, d, "CREATE ROLE "+name+" LOGIN PASSWORD '"+password+"' IN ROLE "+role)
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(name, password)
	return u.String()
}

// newPool is a pool of its own on loginURL.
func newPool(t *testing.T, loginURL string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(loginURL)
	if err != nil {
		t.Fatalf("parse the login's URL: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("connect as the login: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// statement runs one statement as role, through dbtest's AsRole, which rolls back,
// and returns its error.
func statement(t *testing.T, d *dbtest.DB, role, sql string, args ...any) error {
	t.Helper()
	ctx := t.Context()
	return d.AsRole(t, role, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

func wantCode(t *testing.T, what string, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Errorf("%s: want SQLSTATE %s, got %v", what, code, err)
		return
	}
	if pgErr.Code != code {
		t.Errorf("%s: want SQLSTATE %s, got %s: %s", what, code, pgErr.Code, pgErr.Message)
	}
}

// rowJSON is the row for decisionID as text, for "the row is unchanged".
func rowJSON(t *testing.T, d *dbtest.DB, decisionID string) string {
	t.Helper()
	return queryString(t, d, `
		SELECT to_jsonb(r)::text FROM decisions.model_response r WHERE r.decision_id = $1::uuid`, decisionID)
}

func resourceID(t *testing.T, d *dbtest.DB, key string) string {
	t.Helper()
	return queryString(t, d, `SELECT id::text FROM registry.resource WHERE key = $1::text`, key)
}

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

func queryString(t *testing.T, d *dbtest.DB, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("query failed: %v\n%s %v", err, sql, args)
	}
	return s
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}

// newUUID is a random version 4 UUID.
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand never returns an error
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
