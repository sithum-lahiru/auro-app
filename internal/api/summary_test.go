package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	reg "github.com/Type-B-Digital/auro/internal/registry"
)

// The summary over HTTP (AURO-162): its range, its deadline and its roles. What
// each count means is the readers' tests'. The test's clock and every range are
// in January 2026, which no seeded week reaches, so a range holds only the
// test's own rows.

// clock is the summary's now in these tests: 12:00 UTC on Thu 15 Jan 2026.
var clock = time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

type summarising struct {
	*fixture
	d   *dbtest.DB
	srv *api.Server
}

func newSummarising(t *testing.T) *summarising {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	pool := d.PoolAs(t, "auro_registry")
	srv := &api.Server{
		Decisions: decisionlog.NewReader(pool), Approvals: approvals.NewReader(pool), Registry: reg.NewReader(pool),
	}
	api.SetClock(srv, func() time.Time { return clock })
	return &summarising{fixture: newServingFixture(t, publicURL, nil, srv), d: d, srv: srv}
}

// decision adds an allowed decision at at, by the seed's agent, as the owner.
func (s *summarising) decision(t *testing.T, at time.Time) {
	t.Helper()
	_, err := s.d.Pool.Exec(t.Context(), `
		INSERT INTO decisions.decision (id, seq, at, entry_point, kind, actor_id, identification, action, result, reason)
		VALUES ($1, nextval('decisions.decision_seq'), $2, 'gateway', 'decision', $3, 'signed', 'invoke', 'allow',
		        'Northwind unit test decision.')`, uuid.New(), at, seedAgent)
	if err != nil {
		t.Fatal(err)
	}
}

// decode reads a 200 into v, and fails on any other status.
func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("answered %d: %s", resp.StatusCode, body(t, resp))
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

// summaryURL is /api/v1/summary with from and to when they aren't zero.
func summaryURL(from, to time.Time) string {
	q := url.Values{}
	if !from.IsZero() {
		q.Set("from", from.Format(time.RFC3339Nano))
	}
	if !to.IsZero() {
		q.Set("to", to.Format(time.RFC3339Nano))
	}
	if len(q) == 0 {
		return "/api/v1/summary"
	}
	return "/api/v1/summary?" + q.Encode()
}

type summaryBody struct {
	Decisions struct {
		All int32 `json:"all"`
	} `json:"decisions"`
}

func (s *summarising) all(t *testing.T, b *browser, from, to time.Time) int32 {
	t.Helper()
	var got summaryBody
	decode(t, b.get(summaryURL(from, to)), &got)
	return got.Decisions.All
}

func TestSummaryRange(t *testing.T) {
	s := newSummarising(t)
	auditor := s.browser()
	auditor.signIn(t, "auditor")
	day := 24 * time.Hour

	t.Run("no range", func(t *testing.T) {
		for _, at := range []time.Time{
			clock.Add(-time.Hour),             // in
			clock,                             // to: out
			clock.Add(-day),                   // from: in
			clock.Add(-day).Add(-time.Minute), // before from: out
		} {
			s.decision(t, at)
		}
		if got := s.all(t, auditor, time.Time{}, time.Time{}); got != 2 {
			t.Errorf("counted %d, want 2: [now - 24 hours, now)", got)
		}
	})

	t.Run("half-open", func(t *testing.T) {
		// Postgres keeps microseconds, so "just before" is a microsecond.
		from, to := clock.Add(-10*day), clock.Add(-9*day)
		s.decision(t, from.Add(-time.Microsecond))
		s.decision(t, from)
		s.decision(t, to.Add(-time.Microsecond))
		s.decision(t, to)
		if got := s.all(t, auditor, from, to); got != 2 {
			t.Errorf("counted %d, want 2: the rows at from and just before to", got)
		}
	})

	t.Run("one end given", func(t *testing.T) {
		to := clock.Add(-3 * day)
		s.decision(t, to.Add(-time.Hour))           // in [to - 24 hours, to)
		s.decision(t, to.Add(-day).Add(-time.Hour)) // before it
		if got := s.all(t, auditor, time.Time{}, to); got != 1 {
			t.Errorf("only to: counted %d, want 1", got)
		}
		// Its own row, in [clock - 30 minutes, clock), where no other subtest writes.
		s.decision(t, clock.Add(-10*time.Minute))
		if got := s.all(t, auditor, clock.Add(-30*time.Minute), time.Time{}); got != 1 {
			t.Errorf("only from: counted %d, want 1, [from, now)", got)
		}
	})

	t.Run("a range refused", func(t *testing.T) {
		for _, c := range []struct {
			name     string
			from, to time.Time
		}{
			{"from equal to to", clock.Add(-day), clock.Add(-day)},
			// The same instant written in two zones: compared as instants, not text.
			{"from equal to to in another zone", clock.In(time.FixedZone("NZDT", 13*60*60)), clock},
			{"from after to", clock.Add(-day), clock.Add(-2 * day)},
			{"only from, after the clock", clock.Add(time.Hour), time.Time{}},
			{"over 31 days", clock.Add(-31 * day).Add(-time.Second), clock},
			{"only from, 32 days back", clock.Add(-32 * day), time.Time{}},
		} {
			t.Run(c.name, func(t *testing.T) {
				resp := auditor.get(summaryURL(c.from, c.to))
				if resp.StatusCode != http.StatusBadRequest {
					t.Fatalf("answered %d, want 400", resp.StatusCode)
				}
				var p struct{ Type, Title string }
				if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
					t.Fatal(err)
				}
				if p.Type != "invalid-request" || p.Title == "" || strings.Contains(p.Title, "2026") {
					t.Errorf("got %+v, want invalid-request with a title that names no date", p)
				}
			})
		}
	})

	t.Run("the longest range", func(t *testing.T) {
		if resp := auditor.get(summaryURL(clock.Add(-31*day), clock)); resp.StatusCode != http.StatusOK {
			t.Errorf("31 days: answered %d, want 200", resp.StatusCode)
		}
	})

	t.Run("the whole summary's shape", func(t *testing.T) {
		var top map[string]json.RawMessage
		decode(t, auditor.get("/api/v1/summary"), &top)
		var waiting int32
		if err := json.Unmarshal(top["approvalsWaiting"], &waiting); err != nil {
			t.Errorf("approvalsWaiting is %s, want a number: %v", top["approvalsWaiting"], err)
		}
		got := map[string]map[string]json.RawMessage{}
		for _, part := range []string{"decisions", "aiInUse", "policies"} {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(top[part], &fields); err != nil {
				t.Fatalf("%s is %s: %v", part, top[part], err)
			}
			got[part] = fields
		}
		for part, fields := range map[string][]string{
			"decisions": {"all", "blocked", "rerouted", "flagged", "pending"},
			"aiInUse":   {"apps", "agents", "vendorAgents"},
			"policies":  {"activeAuroDefault", "activeCustom", "notApplied", "rulesInUse", "rulesShared"},
		} {
			for _, f := range fields {
				if _, ok := got[part][f]; !ok {
					t.Errorf("%s has no %s", part, f)
				}
			}
		}
	})
}

func TestSummaryDeadline(t *testing.T) {
	s := newSummarising(t)
	api.SetSummaryTimeout(s.srv, 200*time.Millisecond)
	auditor := s.browser()
	auditor.signIn(t, "auditor")

	// Another transaction holds the decision log, so the count waits on it.
	tx, err := s.d.Pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "LOCK TABLE decisions.decision IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	resp := auditor.get("/api/v1/summary")
	if took := time.Since(start); took > time.Second {
		t.Errorf("answered after %s, want within a second", took)
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("answered %d, want 503", resp.StatusCode)
	}
	var p struct{ Type, Title string }
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Type != "unavailable" || !strings.Contains(p.Title, "too long") || strings.Contains(p.Title, "database") {
		t.Errorf("got %+v, want unavailable with a title that says it took too long, not the database's", p)
	}
	if logs := s.logs.String(); !strings.Contains(logs, `"msg":"api.failed"`) || !strings.Contains(logs, `"request_id":"`) {
		t.Errorf("no api.failed line with a request id in %s", logs)
	}

	var waiting int
	if err := s.d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
		WHERE wait_event_type = 'Lock' AND query ILIKE '%decisions.decision%' AND pid <> pg_backend_pid()`).Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	if waiting != 0 {
		t.Errorf("%d registry queries still wait on the lock after the 503", waiting)
	}
}

func TestSummaryRoles(t *testing.T) {
	s := newSummarising(t)
	for _, c := range []struct {
		role string
		want int
	}{
		{"admin", http.StatusOK},
		{"auditor", http.StatusOK},
		{"approver", http.StatusForbidden},
	} {
		b := s.browser()
		b.signIn(t, c.role)
		resp := b.get("/api/v1/summary")
		if resp.StatusCode != c.want {
			t.Errorf("%s: answered %d, want %d", c.role, resp.StatusCode, c.want)
		}
		if c.want == http.StatusForbidden {
			if _, typ := problemType(t, resp); typ != "no-role" {
				t.Errorf("%s: the Problem's type is %q, want no-role", c.role, typ)
			}
		}
	}
}

// TestSummaryFields moves every count by an amount of its own, so a field
// GetSummary copies from the wrong count fails, not only one left at zero.
func TestSummaryFields(t *testing.T) {
	s := newSummarising(t)
	auditor := s.browser()
	auditor.signIn(t, "auditor")
	from, to := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	read := func() generated.Summary {
		t.Helper()
		var got generated.Summary
		decode(t, auditor.get(summaryURL(from, to)), &got)
		return got
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := s.d.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	times := func(n int, add func()) {
		for range n {
			add()
		}
	}
	before := read()

	at := from.Add(9 * time.Hour)
	decision := func(kind, result string, routedTo *uuid.UUID) func() {
		return func() {
			exec(`INSERT INTO decisions.decision (id, seq, at, entry_point, kind, actor_id, identification, action,
			                                     result, reason, routed_to_id)
				VALUES ($1, nextval('decisions.decision_seq'), $2, 'gateway', $3, $4, 'signed', 'invoke',
				        $5::vocab.result, 'Northwind unit test decision.', $6)`, uuid.New(), at, kind, seedAgent, result, routedTo)
		}
	}
	times(1, decision("decision", "deny", nil))            // blocked
	times(2, decision("observation", "deny", nil))         // flagged
	times(3, decision("decision", "allow", &seedResource)) // rerouted
	times(4, decision("decision", "pending", nil))         // pending
	exec(`INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, created_at, updated_at)
		VALUES ($1, 'pending', now(), now() + interval '1 day', $2, 'write', now(), now())`, uuid.New(), seedAgent)
	principal := func(typ, source string, key *string) func() {
		return func() {
			k := key
			if k != nil {
				unique := *k + "-" + uuid.NewString()[:8]
				k = &unique
			}
			exec(`INSERT INTO registry.principal (id, type, key, source, status, created_at, updated_at)
				VALUES ($1, $2::vocab.principal_type, $3, $4::vocab.object_source, 'active', now(), now())`, uuid.New(), typ, k, source)
		}
	}
	app := "northwind-app"
	times(1, principal("agent", "observed", nil))
	times(2, principal("app", "seeded", &app))
	times(3, principal("vendor_agent", "observed", nil))
	policy := func(origin, status string) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO registry.policy (id, key, origin, status, content_hash, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'test', now(), now())`, id, "northwind-"+id.String()[:8], origin, status)
		return id
	}
	hold := func(policy, rule uuid.UUID) {
		exec(`INSERT INTO registry.policy_rule (policy_id, rule_id) VALUES ($1, $2)`, policy, rule)
	}
	times(3, func() { policy("auro_default", "not_applied") })
	library := policy("auro_default", "active")
	for range 4 { // four new rules, in use once each
		rule := uuid.New()
		exec(`INSERT INTO registry.rule (id, key, origin, content_hash, status, created_at, updated_at)
			VALUES ($1, $2, 'custom', 'test', 'active', now(), now())`, rule, "northwind-rule-"+rule.String()[:8])
		hold(library, rule)
	}
	custom := policy("custom", "active")
	policy("custom", "active")
	// Five rules one active policy holds now, so a second holder shares them.
	sharedRows, err := s.d.Pool.Query(t.Context(), `SELECT pr.rule_id FROM registry.policy_rule pr
		JOIN registry.policy p ON p.id = pr.policy_id AND p.status = 'active'
		JOIN registry.rule ru ON ru.id = pr.rule_id AND ru.status = 'active'
		WHERE pr.policy_id <> $1 GROUP BY pr.rule_id HAVING count(*) = 1 LIMIT 5`, library)
	if err != nil {
		t.Fatal(err)
	}
	var shared []uuid.UUID
	for sharedRows.Next() {
		var id uuid.UUID
		if err := sharedRows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		shared = append(shared, id)
	}
	sharedRows.Close()
	if len(shared) != 5 {
		t.Fatalf("found %d rules held once, want 5", len(shared))
	}
	for _, rule := range shared {
		hold(custom, rule)
	}

	after := read()
	d, a, p := before.Decisions, before.AiInUse, before.Policies
	want := generated.Summary{
		Decisions: generated.DecisionCounts{
			All: d.All + 10, Blocked: d.Blocked + 1, Flagged: d.Flagged + 2, Rerouted: d.Rerouted + 3, Pending: d.Pending + 4,
		},
		ApprovalsWaiting: before.ApprovalsWaiting + 1,
		AiInUse:          generated.AiInUse{Agents: a.Agents + 1, Apps: a.Apps + 2, VendorAgents: a.VendorAgents + 3},
		Policies: generated.PolicyCounts{
			ActiveAuroDefault: p.ActiveAuroDefault + 1, ActiveCustom: p.ActiveCustom + 2, NotApplied: p.NotApplied + 3,
			RulesInUse: p.RulesInUse + 4, RulesShared: p.RulesShared + 5,
		},
	}
	if after != want {
		t.Errorf("got %+v\nwant %+v", after, want)
	}
}
