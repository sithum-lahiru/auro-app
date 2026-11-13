package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policycases"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// runCases is `authorizer -cases <path>` (D-002): it loads the latest applied
// ruleset once, answers each case in the file with Evaluate, and prints one
// DecideResponse per line on stdout. It returns the exit code: 0 when every
// case was answered, 1 when the ruleset was refused, with nothing on stdout,
// and 2 on a usage, configuration, database or file error.
func runCases(ctx context.Context, path string, args []string, databaseURL string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = fmt.Fprintln(stderr, "authorizer:", err)
		return code
	}
	if path == "" || len(args) > 0 {
		return fail(2, errors.New("usage: authorizer -cases <path to a PolicyCaseFile>"))
	}
	b, err := readCaseFile(path)
	if err != nil {
		return fail(2, err)
	}
	calls, err := policycases.Parse(b)
	if err != nil {
		return fail(2, fmt.Errorf("%s: %w", path, err))
	}
	if databaseURL == "" {
		return fail(2, errors.New("DATABASE_URL is not set"))
	}
	s, err := casesSnapshot(ctx, databaseURL)
	switch {
	case errors.Is(err, policy.ErrRefused):
		return fail(1, err)
	case err != nil:
		return fail(2, err)
	}
	for _, w := range s.Warnings() {
		_, _ = fmt.Fprintln(stderr, "authorizer: warning:", w)
	}
	if err := policycases.Write(stdout, s, calls); err != nil {
		return fail(2, err)
	}
	return 0
}

// casesSnapshot reads the latest applied ruleset in one REPEATABLE READ,
// read-only transaction, as registry.Ruleset requires, and builds it.
func casesSnapshot(ctx context.Context, databaseURL string) (*policy.Snapshot, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin the ruleset's transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // it only read
	src, err := registry.Ruleset(ctx, tx)
	if err != nil {
		return nil, err
	}
	return policy.Build(src)
}

// flagSet reports whether the command line named the flag, even with an empty
// value.
func flagSet(name string) bool {
	set := false
	flag.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

// readCaseFile reads at most one byte past policycases.MaxSize, so Parse still
// refuses a file over the limit, and a large one is never read whole.
func readCaseFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, policycases.MaxSize+1))
}
