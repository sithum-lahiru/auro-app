//go:build acceptance

package testpolicyapply

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The logins these tests create. Each dbtest.New is its own container, so the
// names can't clash.
const (
	authorizerLogin = "acceptance_authorizer_login"
	registryLogin   = "acceptance_registry_login"
)

// Northwind's policy repo and case file, relative to the repository root.
const (
	northwindPolicyPath = "demo/northwind/policy"
	northwindCasesPath  = "demo/northwind/cases.yaml"
)

const (
	// repoName is the repository's name as config names it (design.md, --repo).
	repoName = "northwind/policy"
	// jordan is a seeded person, as --by names one, and jordanKey is the
	// registry key behind it.
	jordan    = "person:jordan.blake"
	jordanKey = "jordan.blake"
	// applyChannel is policy.ApplyChannel, which the decision contract fixes.
	applyChannel = "auro_apply"
)

// The waits no scenario names: for one run of a binary, for a notification that
// should arrive, and for one that shouldn't.
const (
	runWait    = 2 * time.Minute
	notifyWait = 10 * time.Second
	quietWait  = 3 * time.Second
)

// env is one migrated database, and the DATABASE_URL of each login on it.
type env struct {
	db          *dbtest.DB
	readURL     string // holds auro_authorizer: test-policy and authorizer -cases
	registryURL string // holds auro_registry: apply
}

// newEnv is a migrated database with the two logins. It is loaded with the
// Northwind seed when seed is true, as `make db-reset` loads it.
func newEnv(t *testing.T, seed bool) *env {
	t.Helper()
	auroBinary(t) // a build failure shows before a container starts
	d := dbtest.New(t)
	if seed {
		d.Seed(t)
	}
	return &env{
		db:          d,
		readURL:     login(t, d, authorizerLogin, "auro_authorizer"),
		registryURL: login(t, d, registryLogin, "auro_registry"),
	}
}

// login creates a login holding role, and returns its DATABASE_URL.
func login(t *testing.T, d *dbtest.DB, name, role string) string {
	t.Helper()
	password := rand.Text()
	mustExec(t, d, "CREATE ROLE "+name+" LOGIN PASSWORD '"+password+"' IN ROLE "+role)
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(name, password)
	return u.String()
}

// run is one exit of a binary.
type run struct {
	code   int
	stdout string
	stderr string
}

// streams are stdout and stderr, apart, for checks that read line by line.
func (r run) streams() []string { return []string{r.stdout, r.stderr} }

// all is everything the run printed. The plan doesn't say which stream holds
// what, so a check for a name reads both.
func (r run) all() string { return r.stdout + "\n" + r.stderr }

func (r run) show() string {
	return fmt.Sprintf("exit %d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
}

// processEnv is a binary's whole environment: a PATH to find git with, a home
// of its own, no Git configuration but the repository's, and DATABASE_URL
// unless dbURL is empty.
func processEnv(home, dbURL string) []string {
	vars := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
	}
	if tmp := os.Getenv("TMPDIR"); tmp != "" {
		vars = append(vars, "TMPDIR="+tmp)
	}
	if dbURL != "" {
		vars = append(vars, "DATABASE_URL="+dbURL)
	}
	return vars
}

// execBinary runs bin from dir with exactly vars as its environment, and waits
// for it to exit. It never fails a test, so two can run at once.
func execBinary(ctx context.Context, bin, dir string, vars []string, args ...string) (run, error) {
	ctx, cancel := context.WithTimeout(ctx, runWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = vars
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := run{stdout: stdout.String(), stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return out, fmt.Errorf("still running after %s", runWait)
	case err == nil:
	case errors.As(err, &exit):
		out.code = exit.ExitCode()
	default:
		return out, err
	}
	return out, nil
}

func runBinary(t *testing.T, bin, dir string, vars []string, args ...string) run {
	t.Helper()
	out, err := execBinary(t.Context(), bin, dir, vars, args...)
	if err != nil {
		t.Fatalf("run %s %s: %v\n%s", filepath.Base(bin), strings.Join(args, " "), err, out.show())
	}
	return out
}

// runAuro runs `auro <args>` from dir. An empty dbURL leaves DATABASE_URL unset.
func runAuro(t *testing.T, dir, dbURL string, args ...string) run {
	t.Helper()
	return runBinary(t, auroBinary(t), dir, processEnv(t.TempDir(), dbURL), args...)
}

// testPolicy runs `auro test-policy <args>` from dir against e's database, as
// the login holding auro_authorizer, which reads the registry and can't write a
// rule (design.md, decision 3).
func (e *env) testPolicy(t *testing.T, dir string, args ...string) run {
	t.Helper()
	return runAuro(t, dir, e.readURL, append([]string{"test-policy"}, args...)...)
}

// applyArgs are `apply --ref <ref> --repo northwind/policy`, with --by unless
// by is empty.
func applyArgs(ref, by string) []string {
	args := []string{"apply", "--ref", ref, "--repo", repoName}
	if by != "" {
		args = append(args, "--by", by)
	}
	return args
}

// apply runs `auro apply` from the checkout's folder, so dir is its default,
// against e's database as auro_registry.
func (e *env) apply(t *testing.T, c *checkout, ref, by string) run {
	t.Helper()
	return runAuro(t, c.dir, e.registryURL, applyArgs(ref, by)...)
}

// The tests arrange and read registry rows with plain SQL through dbtest's Pool,
// the container's superuser. Every name is qualified, and every id is read as
// text.

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

// execOne runs sql and fails the test unless it touched exactly one row, so a
// scenario's change can't silently miss the seed.
func execOne(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	tag, err := d.Pool.Exec(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
	if n := tag.RowsAffected(); n != 1 {
		t.Fatalf("setup touched %d rows, want 1: %s %v", n, sql, args)
	}
}

func countRows(t *testing.T, d *dbtest.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("query failed: %v\n%s %v", err, sql, args)
	}
	return n
}

func queryString(t *testing.T, d *dbtest.DB, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("query failed: %v\n%s %v", err, sql, args)
	}
	return s
}

func allStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("query failed: %v\n%s %v", err, sql, args)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("query failed: %v\n%s %v", err, sql, args)
	}
	return values
}

// applyRow is one registry.apply row. Empty strings are nulls.
type applyRow struct {
	id        string
	ref       string
	commit    string
	repo      string
	appliedBy string // applied_by_id
	status    string
	summary   string // as JSON text
	errText   string // error
}

// applyIDs is every registry.apply row's id, so a test can tell the rows a run
// adds from the ones before it.
func (e *env) applyIDs(t *testing.T) []string {
	t.Helper()
	return allStrings(t, e.db, `SELECT id::text FROM registry.apply ORDER BY 1`)
}

// newApplies is every registry.apply row whose id isn't in before, in the order
// the rows started.
func (e *env) newApplies(t *testing.T, before []string) []applyRow {
	t.Helper()
	if before == nil {
		before = []string{}
	}
	rows, err := e.db.Pool.Query(t.Context(), `
		SELECT id::text, coalesce(ref, ''), commit_sha, coalesce(repo, ''), coalesce(applied_by_id::text, ''),
		       status, coalesce(summary::text, ''), coalesce(error, '')
		FROM registry.apply
		WHERE NOT (id::text = ANY($1::text[]))
		ORDER BY started_at, id`, before)
	if err != nil {
		t.Fatalf("read registry.apply: %v", err)
	}
	applies, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (applyRow, error) {
		var a applyRow
		err := row.Scan(&a.id, &a.ref, &a.commit, &a.repo, &a.appliedBy, &a.status, &a.summary, &a.errText)
		return a, err
	})
	if err != nil {
		t.Fatalf("read registry.apply: %v", err)
	}
	return applies
}

// latestApplied is the id of the latest applied apply, as the Authorizer picks
// it, and "" when the registry has none.
func (e *env) latestApplied(t *testing.T) string {
	t.Helper()
	ids := allStrings(t, e.db, `
		SELECT id::text FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1`)
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

// wantApplied fails the test unless the run exited 0 and registry.apply gained
// exactly one row, which is applied. It returns that row.
func (e *env) wantApplied(t *testing.T, out run, before []string) applyRow {
	t.Helper()
	if out.code != 0 {
		t.Fatalf("auro apply exited %d, want 0, applied\n%s", out.code, out.show())
	}
	rows := e.newApplies(t, before)
	if len(rows) != 1 {
		t.Fatalf("registry.apply gained %d rows, want the apply's one: %+v", len(rows), rows)
	}
	if rows[0].status != "applied" {
		t.Fatalf("the apply's row has status %q and error %q, want applied\n%s", rows[0].status, rows[0].errText, out.show())
	}
	return rows[0]
}

// wantFailed fails the test unless the run exited 1 and registry.apply gained
// exactly one row, which is failed. It returns that row.
func (e *env) wantFailed(t *testing.T, out run, before []string) applyRow {
	t.Helper()
	if out.code != 1 {
		t.Errorf("auro apply exited %d, want 1, refused or failed\n%s", out.code, out.show())
	}
	rows := e.newApplies(t, before)
	if len(rows) != 1 {
		t.Fatalf("registry.apply gained %d rows, want the failed apply's one: %+v\n%s", len(rows), rows, out.show())
	}
	if rows[0].status != "failed" {
		t.Fatalf("the apply's row has status %q, want failed\n%s", rows[0].status, out.show())
	}
	return rows[0]
}

// wantNoApply fails the test if registry.apply gained a row.
func (e *env) wantNoApply(t *testing.T, before []string) {
	t.Helper()
	if rows := e.newApplies(t, before); len(rows) != 0 {
		t.Errorf("registry.apply gained %d rows, want none: %+v", len(rows), rows)
	}
}

// tally is what an apply added, changed and retired of one kind.
type tally struct{ added, changed, retired int }

// summary is registry.apply.summary, as design.md shapes it.
type summary struct {
	rules    tally
	policies tally
	version  string // auro_version
}

// readSummary decodes an apply row's summary, and fails the test unless it has
// every count of both kinds and the CLI's version.
func readSummary(t *testing.T, a applyRow) summary {
	t.Helper()
	type counts struct {
		Added   *int `json:"added"`
		Changed *int `json:"changed"`
		Retired *int `json:"retired"`
	}
	var raw struct {
		Rules    *counts `json:"rules"`
		Policies *counts `json:"policies"`
		Version  *string `json:"auro_version"`
	}
	if err := json.Unmarshal([]byte(a.summary), &raw); err != nil {
		t.Fatalf("apply %s's summary is not design.md's object: %v\n%s", a.id, err, a.summary)
	}
	read := func(kind string, c *counts) tally {
		if c == nil || c.Added == nil || c.Changed == nil || c.Retired == nil {
			t.Fatalf("apply %s's summary has no added, changed and retired for %s:\n%s", a.id, kind, a.summary)
		}
		return tally{added: *c.Added, changed: *c.Changed, retired: *c.Retired}
	}
	if raw.Version == nil {
		t.Fatalf("apply %s's summary has no auro_version:\n%s", a.id, a.summary)
	}
	return summary{rules: read("rules", raw.Rules), policies: read("policies", raw.Policies), version: *raw.Version}
}

// The tables a scenario names when it says which rows stay as they were.
var (
	ruleTables = []string{"registry.rule", "registry.policy", "registry.policy_rule", "registry.policy_scope"}

	entityTables = []string{
		"registry.principal", "registry.principal_identity", `registry."group"`, "registry.group_member",
		"registry.resource", "registry.model", "registry.model_approval", "registry.label_mapping",
	}
)

// registryTables is every table in the registry schema but registry.apply.
func registryTables(t *testing.T, d *dbtest.DB) []string {
	t.Helper()
	tables := allStrings(t, d, `
		SELECT format('%I.%I', schemaname, tablename) FROM pg_catalog.pg_tables
		WHERE schemaname = 'registry' AND tablename <> 'apply' ORDER BY 1`)
	if len(tables) == 0 {
		t.Fatal("found no tables in the registry schema")
	}
	return tables
}

// snapshot is every row of each table as JSON text, sorted, by table.
func snapshot(t *testing.T, d *dbtest.DB, tables []string) map[string][]string {
	t.Helper()
	rows := make(map[string][]string, len(tables))
	for _, table := range tables {
		rows[table] = allStrings(t, d, `SELECT to_jsonb(r)::text FROM `+table+` r ORDER BY 1`)
	}
	return rows
}

// applySnapshot is the registry.apply rows with those ids, as JSON text.
func (e *env) applySnapshot(t *testing.T, ids []string) map[string][]string {
	t.Helper()
	if ids == nil {
		ids = []string{}
	}
	return map[string][]string{"registry.apply": allStrings(t, e.db, `
		SELECT to_jsonb(r)::text FROM registry.apply r WHERE r.id::text = ANY($1::text[]) ORDER BY 1`, ids)}
}

// wantSame fails the test for each table whose rows differ, showing only the
// rows that went and came.
func wantSame(t *testing.T, before, after map[string][]string) {
	t.Helper()
	for table, was := range before {
		is := after[table]
		if slices.Equal(was, is) {
			continue
		}
		var gone, came []string
		for _, row := range was {
			if !slices.Contains(is, row) {
				gone = append(gone, row)
			}
		}
		for _, row := range is {
			if !slices.Contains(was, row) {
				came = append(came, row)
			}
		}
		t.Errorf("%s changed, want every row as it was\nrows no longer there:\n%s\nrows now there:\n%s",
			table, strings.Join(gone, "\n"), strings.Join(came, "\n"))
	}
}

// decidingRules are the keys of the rules the next build of the ruleset holds:
// the active rules of the active policies (cedar-evaluator, "Only active rules
// in active policies decide").
func decidingRules(t *testing.T, d *dbtest.DB) []string {
	t.Helper()
	return allStrings(t, d, `
		SELECT DISTINCT r.key
		FROM registry.rule r
		JOIN registry.policy_rule pr ON pr.rule_id = r.id
		JOIN registry.policy p ON p.id = pr.policy_id
		WHERE r.status = 'active' AND p.status = 'active'
		ORDER BY 1`)
}

// rulesOnlyIn are the keys of the rules that policy holds and no other policy
// does.
func rulesOnlyIn(t *testing.T, d *dbtest.DB, policy string) []string {
	t.Helper()
	keys := allStrings(t, d, `
		SELECT r.key
		FROM registry.rule r
		JOIN registry.policy_rule pr ON pr.rule_id = r.id
		JOIN registry.policy p ON p.id = pr.policy_id
		WHERE p.key = $1
		  AND NOT EXISTS (
		    SELECT 1 FROM registry.policy_rule o
		    JOIN registry.policy q ON q.id = o.policy_id
		    WHERE o.rule_id = r.id AND q.key <> $1)
		ORDER BY 1`, policy)
	if len(keys) == 0 {
		t.Fatalf("setup: the registry holds no rule that only %s holds", policy)
	}
	return keys
}

// ruleColumn is one column of a rule's row as text, and "" when it is null. It
// fails the test when the registry holds no rule with that key.
func ruleColumn(t *testing.T, d *dbtest.DB, key, column string) string {
	t.Helper()
	return queryString(t, d, `SELECT coalesce(`+column+`::text, '') FROM registry.rule WHERE key = $1`, key)
}

// lastApplies is "<key>=<last_apply_id>" for every row of a table that has a
// key, but the row keyed except.
func lastApplies(t *testing.T, d *dbtest.DB, table, except string) []string {
	t.Helper()
	return allStrings(t, d, `
		SELECT key || '=' || coalesce(last_apply_id::text, '') FROM `+table+` WHERE key <> $1 ORDER BY 1`, except)
}

// listener is a connection of the test's own, listening on auro_apply.
type listener struct{ conn *pgx.Conn }

// listen starts listening before the scenario's apply runs, so no notification
// can be missed.
func (e *env) listen(t *testing.T) *listener {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), e.db.URL)
	if err != nil {
		t.Fatalf("connect to listen on %s: %v", applyChannel, err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	if _, err := conn.Exec(t.Context(), "LISTEN "+applyChannel); err != nil {
		t.Fatalf("LISTEN %s: %v", applyChannel, err)
	}
	return &listener{conn: conn}
}

// next is the payload of the next notification, and false when none arrives
// within wait.
func (l *listener) next(t *testing.T, wait time.Duration) (string, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()
	n, err := l.conn.WaitForNotification(ctx)
	if err != nil {
		if ctx.Err() != nil && t.Context().Err() == nil {
			return "", false
		}
		t.Fatalf("wait for a notification on %s: %v", applyChannel, err)
	}
	return n.Payload, true
}

// answer is one DecideResponse as `authorizer -cases` prints it: protojson with
// proto field names and enum names. Unset fields are left out, so they decode as
// zero.
type answer struct {
	Result     string  `json:"result"`
	ReasonCode string  `json:"reason_code"`
	Winning    *match  `json:"winning"`
	Matched    []match `json:"matched"`
	RoutedTo   string  `json:"routed_to"`
	ApplyID    string  `json:"apply_id"`

	line string // the line as the binary wrote it
}

type match struct {
	Rule string `json:"rule"`
}

func (a answer) winningRule() string {
	if a.Winning == nil {
		return ""
	}
	return a.Winning.Rule
}

// names reports whether the answer's winning rule or any matched rule is key.
func (a answer) names(key string) bool {
	if a.winningRule() == key {
		return true
	}
	return slices.ContainsFunc(a.Matched, func(m match) bool { return m.Rule == key })
}

// answers runs `authorizer -cases <path>` against e's database, as AURO-19's
// tests run it, wants exit 0, and returns one answer per case, in file order. An
// exit 0 is the Authorizer building the ruleset the registry yields.
func (e *env) answers(t *testing.T, path string, n int) []answer {
	t.Helper()
	out := runBinary(t, authorizerBinary(t), root(t), processEnv(t.TempDir(), e.readURL), "-cases", path)
	if out.code != 0 {
		t.Fatalf("authorizer -cases %s exited %d, want 0: the Authorizer builds what the registry holds\n%s",
			path, out.code, out.show())
	}
	var lines []string
	if out.stdout != "" {
		lines = strings.Split(strings.TrimSuffix(out.stdout, "\n"), "\n")
	}
	if len(lines) != n {
		t.Fatalf("authorizer -cases printed %d lines, want one per case, %d:\n%s", len(lines), n, out.stdout)
	}
	answers := make([]answer, n)
	for i, line := range lines {
		if err := json.Unmarshal([]byte(line), &answers[i]); err != nil {
			t.Fatalf("line %d of authorizer -cases is not one DecideResponse: %v\n%s", i+1, err, line)
		}
		answers[i].line = line
	}
	return answers
}
