// Package dbtest gives a test its own Postgres 16 in a container, bootstrapped and
// migrated, and removed when the test ends (ADR-004).
package dbtest

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Type-B-Digital/auro/internal/db"
)

// image is the Postgres that contract.sql was proven on. Keep it the same as the
// local stack's in deploy/compose/compose.yaml.
const image = "docker.io/library/postgres:16.15-bookworm@sha256:e8a07d2c7579b038938cdba6c539e580e5001caf9ea203d397b5cc83e76bd938"

// DB is one test's database.
type DB struct {
	URL  string        // the container's superuser
	Pool *pgxpool.Pool // the same login, so it bypasses row-level security
}

// New starts a Postgres 16 container, runs Bootstrap and Migrate, and removes the
// container when the test ends.
func New(t testing.TB) *DB {
	t.Helper()
	ctx := t.Context()

	password := rand.Text()
	ctr, err := testcontainers.Run(ctx, image,
		testcontainers.WithEnv(map[string]string{"POSTGRES_PASSWORD": password, "POSTGRES_DB": "auro"}),
		testcontainers.WithExposedPorts("5432/tcp"),
		// The image restarts Postgres once after initdb, so the second line is the
		// server that stays up.
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
			wait.ForListeningPort("5432/tcp"),
		),
	)
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	endpoint, err := ctr.PortEndpoint(ctx, "5432/tcp", "")
	if err != nil {
		t.Fatalf("postgres endpoint: %v", err)
	}
	// rand.Text is base32, so the password needs no escaping in a URL.
	dsn := fmt.Sprintf("postgres://postgres:%s@%s/auro?sslmode=disable", password, endpoint)

	if err := db.Bootstrap(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return &DB{URL: dsn, Pool: pool}
}

// AsRole runs fn in a transaction after SET LOCAL ROLE, then rolls back. It returns
// fn's error, so a test can assert the Postgres error code. A statement that fails
// aborts the transaction, so each refused statement gets its own AsRole.
func (d *DB) AsRole(t testing.TB, role string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	ctx := t.Context()

	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatalf("set role %s: %v", role, err)
	}
	return fn(tx)
}

// PoolAs opens a pool whose every connection runs SET ROLE role first, so its
// grants and row-level security apply, as they do to that service's login. It
// closes when the test ends.
func (d *DB) PoolAs(t testing.TB, role string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(d.URL)
	if err != nil {
		t.Fatalf("parse the pool config: %v", err)
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET ROLE "+pgx.Identifier{role}.Sanitize())
		return err
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("open a pool as %s: %v", role, err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Seed loads demo/northwind/seed.sql on a new connection as auro_migrate, and fails
// the test on any error. The new connection picks up settings made on the
// database since the pool opened, such as auro.seed_issuer.
func (d *DB) Seed(t testing.TB) {
	t.Helper()
	ctx := t.Context()

	seed, err := os.ReadFile(filepath.Join(repoRoot(t), "demo", "northwind", "seed.sql"))
	if err != nil {
		t.Fatalf("read the seed: %v", err)
	}
	conn, err := pgx.Connect(ctx, d.URL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	if _, err := conn.Exec(ctx, "SET ROLE auro_migrate"); err != nil {
		t.Fatalf("set role auro_migrate: %v", err)
	}
	// The simple protocol, because the seed holds more than one statement.
	if _, err := conn.PgConn().Exec(ctx, string(seed)).ReadAll(); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

// repoRoot walks up from the test's working directory, which Go sets to the
// package's folder, to the folder holding go.mod.
func repoRoot(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test's working directory")
		}
		dir = parent
	}
}
