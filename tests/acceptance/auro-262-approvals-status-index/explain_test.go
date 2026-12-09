//go:build acceptance

package approvalsstatusindex

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// queriesFile is where the plan says every query it names is (proposal.md, Blast
// radius), relative to the repository's root.
const queriesFile = "internal/approvals/queries.sql"

// queryNamePattern is sqlc's annotation, "-- name: ListApprovals :many".
var queryNamePattern = regexp.MustCompile(`(?m)^--\s*name:\s*([A-Za-z0-9_]+)\s+:[a-z]+`)

// paramPattern is a parameter as sqlc reads one: sqlc.arg(name) or
// sqlc.narg(name), quoted or not, or @name.
var paramPattern = regexp.MustCompile(`^(?:sqlc\.n?arg\(\s*'?([A-Za-z_][A-Za-z0-9_]*)'?\s*\)|@([A-Za-z_][A-Za-z0-9_]*))`)

// embedPattern is sqlc.embed(alias), which sqlc writes out as the alias's
// columns. alias.* reads the same columns, so it plans the same.
var embedPattern = regexp.MustCompile(`^sqlc\.embed\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)`)

// queryText is the text of the query named name in queriesFile, from its sqlc
// annotation to the next one.
func queryText(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(queriesFile)))
	if err != nil {
		t.Fatalf("read %s, where the plan says %s is: %v", queriesFile, name, err)
	}
	src := string(data)
	marks := queryNamePattern.FindAllStringSubmatchIndex(src, -1)
	var found []string
	for k, m := range marks {
		if src[m[2]:m[3]] != name {
			continue
		}
		end := len(src)
		if k+1 < len(marks) {
			end = marks[k+1][0]
		}
		found = append(found, src[m[1]:end])
	}
	if len(found) != 1 {
		t.Fatalf("%s holds %d queries named %s, want the one the plan names", queriesFile, len(found), name)
	}
	return found[0]
}

// bindQuery makes a query's text into what pgx sends: its comments dropped, each
// sqlc parameter numbered in the order it first appears, as sqlc numbers them,
// and its arguments taken from values by name. A parameter values doesn't name
// fails the test. A name in values the query doesn't take is left out.
func bindQuery(t *testing.T, name, text string, values map[string]any) (string, []any) {
	t.Helper()
	var out strings.Builder
	numbers := map[string]int{}
	var args []any
	quoted := false
	for i := 0; i < len(text); {
		rest := text[i:]
		switch {
		case quoted:
			// '' inside a literal closes it and opens it again, which leaves it open.
			if rest[0] == '\'' {
				quoted = false
			}
			out.WriteByte(rest[0])
			i++
		case rest[0] == '\'':
			quoted = true
			out.WriteByte(rest[0])
			i++
		case strings.HasPrefix(rest, "--"):
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				end = len(rest)
			}
			i += end
		case rest[0] == '$' && len(rest) > 1 && rest[1] >= '0' && rest[1] <= '9':
			t.Fatalf("%s in %s has a numbered parameter, %s, which can't be bound by name", name, queriesFile, rest[:2])
		default:
			if m := embedPattern.FindStringSubmatch(rest); m != nil {
				out.WriteString(m[1] + ".*")
				i += len(m[0])
				continue
			}
			if m := paramPattern.FindStringSubmatch(rest); m != nil {
				param := m[1]
				if param == "" {
					param = m[2]
				}
				n, seen := numbers[param]
				if !seen {
					v, given := values[param]
					if !given {
						t.Fatalf("%s in %s takes @%s, which the plan gives no value for. The plan changes no query's text "+
							"(proposal.md, What changes), so a parameter these tests don't know is a deviation to log", name, queriesFile, param)
					}
					args = append(args, v)
					n = len(args)
					numbers[param] = n
				}
				fmt.Fprintf(&out, "$%d", n)
				i += len(m[0])
				continue
			}
			out.WriteByte(rest[0])
			i++
		}
	}
	sql := strings.TrimRight(strings.TrimSpace(out.String()), "; \t\r\n")
	if sql == "" {
		t.Fatalf("%s in %s has no statement", name, queriesFile)
	}
	return sql, args
}

// planNode is one node of EXPLAIN (FORMAT JSON, VERBOSE)'s plan, with the fields
// the scenarios read. Plans holds its children, its init plans and subplans
// included.
type planNode struct {
	NodeType     string     `json:"Node Type"`
	Schema       string     `json:"Schema"`
	RelationName string     `json:"Relation Name"`
	Alias        string     `json:"Alias"`
	IndexName    string     `json:"Index Name"`
	Plans        []planNode `json:"Plans"`
}

// explain runs EXPLAIN on the query named name, as queriesFile has it, with its
// parameters bound from values, on pool, and returns its plan. Bound parameters
// are planned with their values, as pgx's custom plans are. VERBOSE changes no
// plan: it adds each relation's schema, so approvals.approval is told apart by
// name.
func explain(t *testing.T, pool *pgxpool.Pool, name string, values map[string]any) planNode {
	t.Helper()
	sql, args := bindQuery(t, name, queryText(t, name), values)
	var out []byte
	if err := pool.QueryRow(t.Context(), "EXPLAIN (FORMAT JSON, VERBOSE) "+sql, args...).Scan(&out); err != nil {
		t.Fatalf("EXPLAIN %s: %v\n%s", name, err, sql)
	}
	var plans []struct {
		Plan planNode `json:"Plan"`
	}
	if err := json.Unmarshal(out, &plans); err != nil {
		t.Fatalf("EXPLAIN %s gave a plan that isn't JSON: %v\n%s", name, err, out)
	}
	if len(plans) != 1 {
		t.Fatalf("EXPLAIN %s gave %d plans, want one", name, len(plans))
	}
	return plans[0].Plan
}

// outline is a plan as one line per node, indented by depth, for failure
// messages.
func (p planNode) outline() string {
	var b strings.Builder
	var walk func(n planNode, depth int)
	walk = func(n planNode, depth int) {
		b.WriteString(strings.Repeat("  ", depth))
		b.WriteString(n.NodeType)
		if n.IndexName != "" {
			b.WriteString(" using " + n.IndexName)
		}
		if n.RelationName != "" {
			b.WriteString(" on " + n.Schema + "." + n.RelationName)
			if n.Alias != "" && n.Alias != n.RelationName {
				b.WriteString(" " + n.Alias)
			}
		}
		b.WriteByte('\n')
		for _, c := range n.Plans {
			walk(c, depth+1)
		}
	}
	walk(p, 0)
	return b.String()
}

// nodes are p and every node under it.
func (p planNode) nodes() []planNode {
	all := []planNode{p}
	for _, c := range p.Plans {
		all = append(all, c.nodes()...)
	}
	return all
}

// onApproval reports whether n reads approvals.approval.
func (n planNode) onApproval() bool {
	return n.Schema == "approvals" && n.RelationName == "approval"
}

// read is one way a plan reaches approvals.approval: the node that does, and the
// index it goes through, if any.
type read struct {
	node, index string
}

func (r read) String() string {
	if r.index == "" {
		return r.node
	}
	return r.node + " using " + r.index
}

// approvalReads are every way p reaches approvals.approval. A Bitmap Heap Scan
// counts as each Bitmap Index Scan under it, through any BitmapAnd or BitmapOr,
// since those name the index and the heap scan names the table. A plan that
// never reaches approvals.approval fails the test, since every query the
// scenarios name reads it, and no check on that plan would mean anything.
func approvalReads(t *testing.T, name string, p planNode) []read {
	t.Helper()
	var reads []read
	for _, n := range p.nodes() {
		if !n.onApproval() {
			continue
		}
		if n.NodeType != "Bitmap Heap Scan" {
			reads = append(reads, read{node: n.NodeType, index: n.IndexName})
			continue
		}
		for _, under := range n.nodes()[1:] {
			if under.NodeType == "Bitmap Index Scan" {
				reads = append(reads, read{node: under.NodeType, index: under.IndexName})
			}
		}
	}
	if len(reads) == 0 {
		t.Fatalf("%s's plan never reaches approvals.approval, so it shows nothing about how %s reads it:\n%s", name, name, p.outline())
	}
	return reads
}

// wantReadThrough wants p to reach approvals.approval through index, by one of
// the node types in how.
func wantReadThrough(t *testing.T, name string, p planNode, index string, how ...string) {
	t.Helper()
	reads := approvalReads(t, name, p)
	if !slices.ContainsFunc(reads, func(r read) bool { return r.index == index && slices.Contains(how, r.node) }) {
		t.Errorf("%s reaches approvals.approval by %v, want %s on %s:\n%s",
			name, reads, strings.Join(how, " or "), index, p.outline())
	}
}

// wantOnlyThrough wants p to reach approvals.approval through index alone, by an
// Index Scan, an Index Only Scan or a Bitmap Index Scan on it.
func wantOnlyThrough(t *testing.T, name string, p planNode, index string) {
	t.Helper()
	for _, r := range approvalReads(t, name, p) {
		if r.index != index || !slices.Contains([]string{"Index Scan", "Index Only Scan", "Bitmap Index Scan"}, r.node) {
			t.Errorf("%s reaches approvals.approval by %s, want only through %s:\n%s", name, r, index, p.outline())
		}
	}
}

// wantNoSeqScan wants no Seq Scan on approvals.approval in p. A parallel one is
// a Seq Scan node too.
func wantNoSeqScan(t *testing.T, name string, p planNode) {
	t.Helper()
	for _, r := range approvalReads(t, name, p) {
		if r.node == "Seq Scan" {
			t.Errorf("%s's plan holds a Seq Scan on approvals.approval:\n%s", name, p.outline())
			return
		}
	}
}

// wantNoSort wants no Sort node anywhere in p. An Incremental Sort counts: the
// Pending tab walks the index in the list's order, and either sort would mean it
// doesn't.
func wantNoSort(t *testing.T, name string, p planNode) {
	t.Helper()
	for _, n := range p.nodes() {
		if n.NodeType == "Sort" || n.NodeType == "Incremental Sort" {
			t.Errorf("%s's plan holds a %s node:\n%s", name, n.NodeType, p.outline())
			return
		}
	}
}
