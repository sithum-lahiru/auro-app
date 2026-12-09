package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
	"github.com/Type-B-Digital/auro/internal/policycases"
	"github.com/Type-B-Digital/auro/internal/registry"
	"github.com/Type-B-Digital/auro/packs"
)

func testPolicyCommand(getenv func(string) string, code *int) *cobra.Command {
	var cases string
	cmd := &cobra.Command{
		Use:   "test-policy [dir]",
		Short: "Answer a policy repo's cases with the Authorizer's evaluator",
		Long: `Answer every case in a client policy repo's case file with the Authorizer's
evaluator, against the principals, groups and resources of the registry at
DATABASE_URL, and the repo's rules with Auro's defaults built in.

Exit 0 when every case passes and every rule is matched by some case, 1 when a
case fails, a rule is matched by no case, or the repo or ruleset is refused,
and 2 on a usage, file, configuration or database error.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			*code = testPolicy(cmd.Context(), dir, cases, getenv("DATABASE_URL"), cmd.OutOrStdout(), cmd.ErrOrStderr())
			return nil
		},
	}
	cmd.Flags().StringVar(&cases, "cases", "", "the case file, a PolicyCaseFile (default <dir>/cases.yaml)")
	return cmd
}

// testPolicy is `auro test-policy` (AURO-44, ADR-026, ADR-029). It reads the
// case file and the repo, builds the ruleset as the Authorizer would hold it
// after applying the repo to the registry at databaseURL, and answers every
// case. It writes nothing to the database. It returns the exit code.
func testPolicy(ctx context.Context, dir, casesPath, databaseURL string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = fmt.Fprintln(stderr, "auro test-policy:", err)
		return code
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fail(2, fmt.Errorf("%s isn't a folder", dir))
	}
	if casesPath == "" {
		casesPath = filepath.Join(dir, "cases.yaml")
	}
	b, err := readCaseFile(casesPath)
	if err != nil {
		return fail(2, err)
	}
	cases, err := policycases.Cases(b)
	if err != nil {
		return fail(2, fmt.Errorf("%s: %w", casesPath, err))
	}

	// Every error from Load is a refusal that names its file.
	r, warnings, err := repo.Load(packs.Repo, os.DirFS(dir))
	if err != nil {
		return fail(1, err)
	}
	if databaseURL == "" {
		return fail(2, errors.New("DATABASE_URL is not set"))
	}
	s, err := buildWith(ctx, databaseURL, r)
	switch {
	case errors.Is(err, policy.ErrRefused):
		return fail(1, err)
	case err != nil:
		return fail(2, err)
	}
	for _, w := range append(warnings, s.Warnings()...) {
		_, _ = fmt.Fprintln(stderr, "auro test-policy: warning:", w)
	}
	return answer(stdout, s, cases, r.RuleRows())
}

// buildWith reads the registry's entities in one REPEATABLE READ, read-only
// transaction, puts r's policies, rules and scopes in place of the registry's,
// and builds them (design.md, decision 3).
func buildWith(ctx context.Context, databaseURL string, r repo.Repo) (*policy.Snapshot, error) {
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, errDatabaseURL
	}
	// A connect error says why, naming the host and login, never the password.
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin the entities' transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // it only read
	src, err := registry.Entities(ctx, tx)
	if err != nil {
		return nil, err
	}
	src.Policies, src.Rules, src.Scopes = r.PolicyRows(), r.RuleRows(), r.ScopeRows()
	return policy.Build(src)
}

// answer evaluates each case, prints a line for it, and then a line for each
// rule that no answer matched. A case marked known_failure passes while its
// answer still differs, and fails once it doesn't, so the mark is removed. It
// returns 0 when every case passes and every rule is matched, and 1 otherwise.
func answer(w io.Writer, s *policy.Snapshot, cases []policycases.Case, rules []policy.RuleRow) int {
	matched := map[string]bool{}
	failed, known := 0, 0
	for _, c := range cases {
		d := s.Evaluate(c.Call)
		for _, m := range d.Matched {
			matched[m.Rule] = true
		}
		diffs := policycases.Check(c, d)
		switch {
		case c.KnownFailure == "" && len(diffs) == 0:
			_, _ = fmt.Fprintf(w, "ok    %s\n", c.Name)
		case c.KnownFailure == "":
			failed++
			_, _ = fmt.Fprintf(w, "FAIL  %s\n", c.Name)
		case len(diffs) > 0:
			known++
			_, _ = fmt.Fprintf(w, "known %s\n      a known failure: %s\n", c.Name, c.KnownFailure)
		default:
			failed++
			_, _ = fmt.Fprintf(w, "FAIL  %s\n      marked known_failure (%s), but now passes: remove the mark\n", c.Name, c.KnownFailure)
		}
		for _, diff := range diffs {
			_, _ = fmt.Fprintf(w, "      %s\n", diff)
		}
	}

	none := unmatched(rules, matched)
	for _, key := range none {
		_, _ = fmt.Fprintf(w, "FAIL  rule %s is matched by no case\n", key)
	}
	_, _ = fmt.Fprintf(w, "%d cases: %d failed, %d known failures. %d rules matched by no case.\n",
		len(cases), failed, known, len(none))
	if failed > 0 || len(none) > 0 {
		return 1
	}
	return 0
}

// unmatched is the keys of rules that matched doesn't hold, each once and
// sorted. A rule two policies share has a row for each (ADR-029, AURO-74).
func unmatched(rules []policy.RuleRow, matched map[string]bool) []string {
	var keys []string
	for _, r := range rules {
		if !matched[r.Key] {
			keys = append(keys, r.Key)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

// readCaseFile reads at most one byte past policycases.MaxSize, so Cases still
// refuses a file over the limit, and a large one is never read whole.
func readCaseFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, policycases.MaxSize+1))
}
