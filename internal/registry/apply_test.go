package registry_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
	"github.com/Type-B-Digital/auro/internal/registry"
	"github.com/Type-B-Digital/auro/packs"
)

// jordan is the seed's Jordan Blake, a registered person.
var jordan = uuid.NullUUID{UUID: uuid.MustParse("5eed0100-0000-4000-8000-000000000002"), Valid: true}

// northwind loads Auro's defaults with a copy of demo/northwind/policy, which
// edit may change first.
func northwind(t *testing.T, edit func(fstest.MapFS)) repo.Repo {
	t.Helper()
	src, files := os.DirFS("../../demo/northwind/policy"), fstest.MapFS{}
	err := fs.WalkDir(src, ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := fs.ReadFile(src, name)
		files[name] = &fstest.MapFile{Data: bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))}
		return err
	})
	if err != nil {
		t.Fatalf("copy Northwind's repo: %v", err)
	}
	if edit != nil {
		edit(files)
	}
	r, _, err := repo.Load(packs.Repo, files)
	if err != nil {
		t.Fatalf("load Northwind's repo: %v", err)
	}
	return r
}

func replace(t *testing.T, files fstest.MapFS, name, old, new string) {
	t.Helper()
	s := string(files[name].Data)
	if !strings.Contains(s, old) {
		t.Fatalf("setup: %s holds no %q", name, old)
	}
	files[name] = &fstest.MapFile{Data: []byte(strings.Replace(s, old, new, 1))}
}

func applyInput(r repo.Repo) registry.ApplyInput {
	return registry.ApplyInput{Repo: r, Ref: "refs/heads/main", CommitSHA: "c0ffee", RepoName: "northwind/policy",
		AppliedBy: jordan, Version: "test"}
}

func mustApply(t *testing.T, pool *pgxpool.Pool, in registry.ApplyInput) registry.ApplySummary {
	t.Helper()
	sum, err := registry.Apply(t.Context(), pool, in)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	return sum
}

func scalar[T any](t *testing.T, d *dbtest.DB, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return v
}

func latestApply(t *testing.T, d *dbtest.DB) uuid.UUID {
	t.Helper()
	return scalar[uuid.UUID](t, d, `SELECT id FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC, id DESC LIMIT 1`)
}

// ruleRows is every row of the four tables apply writes, as text.
func ruleRows(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	return scalar[string](t, d, `SELECT string_agg(r, E'\n' ORDER BY r) FROM (
		SELECT x::text FROM registry.rule x UNION ALL SELECT x::text FROM registry.policy x
		UNION ALL SELECT x::text FROM registry.policy_rule x UNION ALL SELECT x::text FROM registry.policy_scope x) AS rows (r)`)
}

func wantCounts(t *testing.T, sum registry.ApplySummary, rules, policies registry.Counts) {
	t.Helper()
	if sum.Rules != rules || sum.Policies != policies {
		t.Errorf("rules %+v and policies %+v, want %+v and %+v", sum.Rules, sum.Policies, rules, policies)
	}
}

func TestApply(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	pool := d.PoolAs(t, "auro_registry")

	t.Run("who applied", func(t *testing.T) {
		before := scalar[int](t, d, `SELECT count(*) FROM registry.apply`)
		for name, by := range map[string]uuid.NullUUID{
			"no one, with people registered": {},
			"no registered person":           {UUID: uuid.MustParse("00000000-0000-4000-8000-000000000000"), Valid: true},
		} {
			in := applyInput(northwind(t, nil))
			in.AppliedBy = by
			if _, err := registry.Apply(t.Context(), pool, in); !errors.Is(err, registry.ErrAppliedBy) {
				t.Errorf("%s: %v, want ErrAppliedBy", name, err)
			}
		}
		if n := scalar[int](t, d, `SELECT count(*) FROM registry.apply`); n != before {
			t.Errorf("registry.apply holds %d rows, want %d", n, before)
		}
		if id, err := registry.RegisteredPerson(t.Context(), pool, "jordan.blake"); err != nil || id != jordan.UUID {
			t.Errorf("RegisteredPerson(jordan.blake) = %s, %v, want %s", id, err, jordan.UUID)
		}
		if _, err := registry.RegisteredPerson(t.Context(), pool, "no-such-person"); !errors.Is(err, registry.ErrAppliedBy) {
			t.Errorf("RegisteredPerson(no-such-person): %v, want ErrAppliedBy", err)
		}
	})

	// The row's summary and the notification are the locked "Northwind's repo
	// over the seed"'s to check.
	t.Run("Northwind's repo over the seed", func(t *testing.T) {
		sum := mustApply(t, pool, applyInput(northwind(t, nil)))

		// The seed hashes each policy as "<key> <version>", so each changes once.
		wantCounts(t, sum, registry.Counts{}, registry.Counts{Changed: 3})
		if sum.PreviousVersion == nil || *sum.PreviousVersion != "" {
			t.Errorf("PreviousVersion is %v, want \"\": the seed's apply recorded none", sum.PreviousVersion)
		}
		if latest := latestApply(t, d); latest != sum.ID {
			t.Errorf("the latest applied apply is %s, want %s", latest, sum.ID)
		}
	})

	t.Run("the same commit twice", func(t *testing.T) {
		sum := mustApply(t, pool, applyInput(northwind(t, nil)))

		wantCounts(t, sum, registry.Counts{}, registry.Counts{})
		if sum.PreviousVersion == nil || *sum.PreviousVersion != "test" {
			t.Errorf("PreviousVersion is %v, want the last apply's \"test\"", sum.PreviousVersion)
		}
		if n := scalar[int](t, d, `SELECT (SELECT count(*) FROM registry.rule WHERE last_apply_id = $1)
			+ (SELECT count(*) FROM registry.policy WHERE last_apply_id = $1)`, sum.ID); n != 0 {
			t.Errorf("%d rules and policies name the apply, want none", n)
		}
	})

	t.Run("the counts", func(t *testing.T) {
		sum := mustApply(t, pool, applyInput(northwind(t, func(files fstest.MapFS) {
			delete(files, "rules/finance-reads.cedar")
			replace(t, files, "policies/northwind-access.yaml", "  - finance-reads\n", "")
			files["rules/finance-reads-twice.cedar"] = &fstest.MapFile{Data: []byte(`@id("finance-reads-twice")
@rule("Finance leads may read any data source.")
permit (principal in group::"finance-leads", action == Action::"read", resource is data_source);`)}
			files["policies/finance-leads-only.yaml"] = &fstest.MapFile{Data: []byte(`schema_version: 1
key: finance-leads-only
name: Finance leads only
version: 0.1.0
scope:
  group: [finance-leads]
  data_class: [internal]
rules:
  - finance-reads-twice
`)}
		})))

		wantCounts(t, sum, registry.Counts{Added: 1, Retired: 1}, registry.Counts{Added: 1, Changed: 1})
		if got := scalar[string](t, d, `SELECT status || ' ' || (retired_at IS NOT NULL)::text
			|| ' ' || (SELECT count(*) FROM registry.policy_rule WHERE rule_id = r.id)
			FROM registry.rule r WHERE key = 'finance-reads'`); got != "retired true 0" {
			t.Errorf("finance-reads' status, retired_at set and links are %q, want retired, set and none", got)
		}
		if got := scalar[string](t, d, `SELECT p.status || ' ' || p.origin || ': ' || string_agg(
			s.target_kind || '=' || coalesce(g.key, s.target_value), ', ' ORDER BY s.target_kind)
			FROM registry.policy p JOIN registry.policy_scope s ON s.policy_id = p.id
			LEFT JOIN registry."group" g ON g.id = s.target_id
			WHERE p.key = 'finance-leads-only' GROUP BY p.status, p.origin`); got != "active custom: data_class=internal, group=finance-leads" {
			t.Errorf("finance-leads-only is %q, want active and custom, scoped to finance-leads and internal", got)
		}
	})

	t.Run("reactivation", func(t *testing.T) {
		sum := mustApply(t, pool, applyInput(northwind(t, nil)))

		wantCounts(t, sum, registry.Counts{Added: 1, Retired: 1}, registry.Counts{Changed: 1, Retired: 1})
		if got := scalar[string](t, d, `SELECT status || ' ' || (retired_at IS NULL)::text || ' ' || (last_apply_id = $1)::text
			FROM registry.rule WHERE key = 'finance-reads'`, sum.ID); got != "active true true" {
			t.Errorf("finance-reads' status, retired_at cleared and last apply are %q, want active, cleared and this one", got)
		}
		if got := scalar[string](t, d, `SELECT status || ' ' || (SELECT count(*) FROM registry.policy_scope WHERE policy_id = p.id)
			FROM registry.policy p WHERE key = 'finance-leads-only'`); got != "retired 0" {
			t.Errorf("finance-leads-only's status and scope rows are %q, want retired and none", got)
		}
	})

	t.Run("a rule whose origin changes", func(t *testing.T) {
		if _, err := d.Pool.Exec(t.Context(), `UPDATE registry.rule SET origin = 'custom' WHERE key = 'model-approval'`); err != nil {
			t.Fatal(err)
		}

		sum := mustApply(t, pool, applyInput(northwind(t, nil)))

		wantCounts(t, sum, registry.Counts{Changed: 1}, registry.Counts{})
		if got := scalar[string](t, d, `SELECT origin || ' ' || (last_apply_id = $1)::text FROM registry.rule
			WHERE key = 'model-approval'`, sum.ID); got != "auro_default true" {
			t.Errorf("model-approval's origin and last apply are %q, want auro_default and this one", got)
		}
	})
}

// An apply cancelled with a query in flight loses its connection, and its row
// is still set failed, saying why (Piyal, S1 on #571).
func TestApplyCancelled(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	pool := d.PoolAs(t, "auro_registry")
	in := applyInput(northwind(t, nil))

	// The apply changes the seed's three policies, so it stops on this lock
	// with its first policy update in flight.
	block, err := d.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = block.Rollback(context.Background()) }()
	if _, err := block.Exec(t.Context(), `LOCK TABLE registry.policy IN EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	type result struct {
		sum registry.ApplySummary
		err error
	}
	done := make(chan result, 1)
	go func() { s, err := registry.Apply(ctx, pool, in); done <- result{s, err} }()
	for deadline := time.Now().Add(30 * time.Second); !scalar[bool](t, d,
		`SELECT EXISTS (SELECT 1 FROM pg_locks WHERE relation = 'registry.policy'::regclass AND NOT granted)`); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the apply never waited on registry.policy")
		}
	}
	cancel()
	r := <-done

	if r.err == nil || strings.Contains(r.err.Error(), "failed: ") {
		t.Errorf("Apply gave %v, want the cancellation alone", r.err)
	}
	if row := scalar[string](t, d, `SELECT status || ': ' || coalesce(error, '<no error>') FROM registry.apply WHERE id = $1`,
		r.sum.ID); !strings.HasPrefix(row, "failed: ") || !strings.Contains(row, "context canceled") {
		t.Errorf("the apply's row is %q, want it failed with the cancellation", row)
	}
}

func TestApplyFails(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	pool := d.PoolAs(t, "auro_registry")

	refusal := fmt.Errorf("%w: policies/northwind-access.yaml: no-such-rule", policy.ErrRefused)
	for name, tc := range map[string]struct {
		repo    repo.Repo
		refusal error
		want    []string
	}{
		"a scope key that resolves to nothing": {repo: northwind(t, func(files fstest.MapFS) {
			replace(t, files, "policies/northwind-access.yaml", "rules:\n", "scope:\n  group: [no-such-group]\nrules:\n")
		}), want: []string{"northwind-access", "no-such-group"}},
		// repo.Load returns an empty Repo with its refusals (Sabesan, 7 Dec).
		"a refused repo writes and retires nothing": {want: []string{"holds no policy"}},
		"repo.Load's refusal":                       {refusal: refusal, want: []string{refusal.Error()}},
	} {
		t.Run(name, func(t *testing.T) {
			before, latest := ruleRows(t, d), latestApply(t, d)
			in := applyInput(tc.repo)
			in.Refusal = tc.refusal

			sum, err := registry.Apply(t.Context(), pool, in)

			if !errors.Is(err, policy.ErrRefused) {
				t.Errorf("%v, want a refusal", err)
			}
			row := scalar[string](t, d, `SELECT status || ': ' || error FROM registry.apply WHERE id = $1`, sum.ID)
			for _, want := range append([]string{"failed: "}, tc.want...) {
				if !strings.Contains(row, want) {
					t.Errorf("the apply's row is %q, want it to hold %q", row, want)
				}
			}
			if ruleRows(t, d) != before {
				t.Error("the rules, policies or their links changed")
			}
			if now := latestApply(t, d); now != latest {
				t.Errorf("the latest applied apply is %s, want %s", now, latest)
			}
		})
	}
}

// A second apply waits for the lock before it writes its row, so the rows start
// in the order the applies write, and the latest applied apply is the one whose
// rows are deciding (design.md, decision 6).
func TestApplyWaits(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	pool := d.PoolAs(t, "auro_registry")
	ctx := t.Context()
	const leak = "case-files-stay-in-the-agency"
	first := applyInput(northwind(t, nil))
	second := applyInput(northwind(t, func(files fstest.MapFS) {
		replace(t, files, "rules/"+leak+".cedar", `"case-system.send-case-file");`, `"case-system.send-case-file") when { true };`)
	}))
	waited := make(chan uuid.NullUUID, 1)
	second.Waiting = func(running uuid.NullUUID) { waited <- running }

	// The first apply changes the seed's three policies, so it stops on this
	// lock in its write transaction, holding the apply lock.
	block, err := d.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = block.Rollback(context.Background()) }()
	if _, err := block.Exec(ctx, `LOCK TABLE registry.policy IN EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	type result struct {
		sum registry.ApplySummary
		err error
	}
	done := [2]chan result{make(chan result, 1), make(chan result, 1)}
	go func() { s, err := registry.Apply(ctx, pool, first); done[0] <- result{s, err} }()
	var running uuid.UUID
	for deadline := time.Now().Add(30 * time.Second); running == uuid.Nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the first apply never wrote its running row")
		}
		_ = d.Pool.QueryRow(ctx, `SELECT id FROM registry.apply WHERE status = 'running'`).Scan(&running)
	}
	go func() { s, err := registry.Apply(ctx, pool, second); done[1] <- result{s, err} }()
	select {
	case r := <-waited:
		if r.UUID != running {
			t.Errorf("the second apply waited for %v, want the running apply, %s", r, running)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the second apply never waited")
	}
	if n := scalar[int](t, d, `SELECT count(*) FROM registry.apply WHERE status = 'running'`); n != 1 {
		t.Errorf("%d applies are running, want the first only: the second wrote its row before it held the lock", n)
	}
	if err := block.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	a, b := <-done[0], <-done[1]
	if a.err != nil || b.err != nil {
		t.Fatalf("the applies gave %v and %v", a.err, b.err)
	}
	if !scalar[bool](t, d, `SELECT (SELECT finished_at FROM registry.apply WHERE id = $1)
		<= (SELECT started_at FROM registry.apply WHERE id = $2)`, a.sum.ID, b.sum.ID) {
		t.Error("the second apply's row started before the first was applied")
	}
	if latest := latestApply(t, d); latest != b.sum.ID {
		t.Errorf("the latest applied apply is %s, want the second, %s", latest, b.sum.ID)
	}
	if hash := scalar[string](t, d, `SELECT content_hash FROM registry.rule WHERE key = $1`, leak); hash != second.Repo.Rules[leak].Hash {
		t.Errorf("%s holds %s, want the second apply's %s", leak, hash, second.Repo.Rules[leak].Hash)
	}
}
