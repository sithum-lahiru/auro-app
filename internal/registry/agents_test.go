package registry_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/page"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// The console's agents and MCP servers (AURO-16), on the seeded database.

// keyOrNil is an item's key, or "<none>" for a keyless one.
func keyOrNil(k *string) string {
	if k == nil {
		return "<none>"
	}
	return *k
}

func agentKeys(list []registry.AgentSummary) []string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = keyOrNil(a.Key)
	}
	return out
}

func agentIDs(list []registry.AgentSummary) []uuid.UUID {
	out := make([]uuid.UUID, len(list))
	for i, a := range list {
		out[i] = a.ID
	}
	return out
}

func TestAgents(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := registry.NewReader(d.PoolAs(t, "auro_registry"))
	rows := rows{t, d}

	list := func(sources []string, after *page.KeyIDCursor, limit int) ([]registry.AgentSummary, *page.KeyIDCursor) {
		t.Helper()
		got, next, err := r.Agents(t.Context(), sources, after, limit)
		if err != nil {
			t.Fatal(err)
		}
		return got, next
	}

	// keyed is the active agents and vendor agents with a key and one of sources,
	// in key order, read from the database so that a ticket seeding another agent
	// doesn't break these tests (design.md's Risks).
	keyed := func(sources ...string) []string {
		t.Helper()
		q, err := d.Pool.Query(t.Context(), `SELECT key FROM registry.principal
			WHERE type IN ('agent', 'vendor_agent') AND status = 'active' AND key IS NOT NULL
			  AND source::text = ANY($1) ORDER BY key`, sources)
		if err != nil {
			t.Fatal(err)
		}
		out, err := pgx.CollectRows(q, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	byKey := func(list []registry.AgentSummary) map[string]registry.AgentSummary {
		out := map[string]registry.AgentSummary{}
		for _, a := range list {
			out[keyOrNil(a.Key)] = a
		}
		return out
	}
	every, seeded := keyed("declared", "seeded", "observed"), keyed("declared", "seeded")

	t.Run("the seeded agents in key order", func(t *testing.T) {
		got, next := list(nil, nil, 200)
		if !slices.Equal(agentKeys(got), every) || next != nil {
			t.Fatalf("got %v and next %v, want %v and no next page", agentKeys(got), next, every)
		}
		agents := byKey(got)
		for _, k := range []string{"applicant-helper", "intake-agent", "m365-copilot"} {
			if _, ok := agents[k]; !ok {
				t.Fatalf("%s isn't listed, in %v", k, agentKeys(got))
			}
		}
		helper, intake, copilot := agents["applicant-helper"], agents["intake-agent"], agents["m365-copilot"]
		if helper.Type != "vendor_agent" || helper.DisplayName == nil || *helper.DisplayName != "Applicant helper" ||
			helper.Source != "seeded" || helper.Owner == nil || helper.Owner.Type != "person" ||
			helper.Owner.DisplayName == nil || *helper.Owner.DisplayName != "Jordan Blake" {
			t.Errorf("applicant-helper is %+v, owned by %+v", helper, helper.Owner)
		}
		if intake.Type != "agent" || intake.ID != rows.idOf("principal", "intake-agent") ||
			intake.ExternalID == nil || *intake.ExternalID != "intake-agent" {
			t.Errorf("intake-agent is %+v, want the seed's id and external id intake-agent", intake)
		}
		if copilot.Owner != nil {
			t.Errorf("m365-copilot has owner %+v, want none", copilot.Owner)
		}
	})

	// An observed vendor agent with two identities, the later one second.
	seen := time.Date(2026, 11, 4, 9, 30, 0, 0, time.UTC)
	observed := uuid.New()
	rows.exec(`INSERT INTO registry.principal (id, type, source, status, first_seen_at, created_at, updated_at)
		VALUES ($1, 'vendor_agent', 'observed', 'active', $2, now(), now())`, observed, seen)
	rows.exec(`INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at) VALUES
		($1, $3, 'https://login.example.test', 'client-c', 'vendor', 'observed', $4),
		($2, $3, 'https://login.example.test', 'client-b', 'vendor', 'observed', $5)`,
		uuid.New(), uuid.New(), observed, seen.Add(time.Second), seen)
	rows.principal("agent", "old-intake-agent", "seeded", "retired")

	t.Run("an observed agent comes last, with its earliest identity", func(t *testing.T) {
		got, _ := list(nil, nil, 200)
		last := got[len(got)-1]
		if !slices.Equal(agentKeys(got[:len(got)-1]), every) ||
			last.ID != observed || last.Key != nil || last.DisplayName != nil || last.Owner != nil ||
			last.ExternalID == nil || *last.ExternalID != "client-b" || last.Source != "observed" ||
			last.FirstSeenAt == nil || !last.FirstSeenAt.Equal(seen) {
			t.Errorf("got %v, last %+v; want the observed agent last, with client-b, first seen %v", agentKeys(got), last, seen)
		}
	})

	t.Run("the source filter", func(t *testing.T) {
		if got, _ := list([]string{"observed"}, nil, 200); !slices.Equal(agentIDs(got), []uuid.UUID{observed}) {
			t.Errorf("observed lists %v, want the observed agent alone", agentKeys(got))
		}
		if got, _ := list([]string{"declared", "seeded"}, nil, 200); !slices.Equal(agentKeys(got), seeded) {
			t.Errorf("declared and seeded list %v, want %v", agentKeys(got), seeded)
		}
	})

	t.Run("paging across the keyed and keyless agents", func(t *testing.T) {
		for range 4 {
			rows.principal("agent", "", "observed", "active")
		}
		all, _ := list(nil, nil, 200)
		for _, limit := range []int{1, 2, 3} {
			var seen []uuid.UUID
			var after *page.KeyIDCursor
			for range 20 {
				got, next := list(nil, after, limit)
				seen = append(seen, agentIDs(got)...)
				if next == nil {
					break
				}
				// Each cursor goes through its string, as a client sends it.
				c, err := page.ParseKeyID(next.String())
				if err != nil {
					t.Fatalf("ParseKeyID(%q): %v", next.String(), err)
				}
				after = &c
			}
			if !slices.Equal(seen, agentIDs(all)) {
				t.Errorf("limit %d: the pages hold %v, want %v once each", limit, seen, agentIDs(all))
			}
		}
	})
}

func TestMcpServers(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	r := registry.NewReader(d.PoolAs(t, "auro_registry"))
	rows := rows{t, d}

	list := func(after *page.KeyIDCursor, limit int) ([]registry.McpServerSummary, *page.KeyIDCursor) {
		t.Helper()
		got, next, err := r.McpServers(t.Context(), after, limit)
		if err != nil {
			t.Fatal(err)
		}
		return got, next
	}
	// system adds an active or retired system with key, "" for none, and one
	// active tool, with a registry.tool row when routed.
	system := func(key, status string, routed bool) uuid.UUID {
		t.Helper()
		var k *string
		if key != "" {
			k = &key
		}
		sys, tool := uuid.New(), uuid.New()
		rows.exec(`INSERT INTO registry.resource (id, type, key, source, status, created_at, updated_at)
			VALUES ($1, 'system', $2, 'observed', $3, now(), now())`, sys, k, status)
		rows.exec(`INSERT INTO registry.resource (id, type, source, status, system_id, created_at, updated_at)
			VALUES ($1, 'tool', 'observed', 'active', $2, now(), now())`, tool, sys)
		if routed {
			rows.exec(`INSERT INTO registry.tool (resource_id, connector, tool_name) VALUES ($1, $2, 'search')`, tool, sys.String())
		}
		return sys
	}

	t.Run("Northwind's case system", func(t *testing.T) {
		got, next := list(nil, 200)
		if len(got) != 1 || next != nil {
			t.Fatalf("got %d servers and next %v, want case-system alone", len(got), next)
		}
		cs := got[0]
		if keyOrNil(cs.Key) != "case-system" || cs.DisplayName == nil || *cs.DisplayName != "Case system" ||
			cs.Source != "seeded" || cs.ToolCount != 3 || cs.Owner == nil || cs.Owner.DisplayName == nil ||
			*cs.Owner.DisplayName != "Jordan Blake" {
			t.Errorf("case-system is %+v, owned by %+v", cs, cs.Owner)
		}
	})

	t.Run("only active tools with a route count", func(t *testing.T) {
		rows.exec(`UPDATE registry.resource SET status = 'retired' WHERE key = 'case-system.update-case'`)
		rows.exec(`INSERT INTO registry.resource (id, type, source, status, system_id, created_at, updated_at)
			VALUES ($1, 'tool', 'observed', 'active', $2, now(), now())`, uuid.New(), rows.idOf("resource", "case-system"))
		if got, _ := list(nil, 200); len(got) != 1 || got[0].ToolCount != 2 {
			t.Errorf("got %+v, want case-system with 2 tools", got)
		}
	})

	t.Run("a system with no routed tool, and a retired one, stay out", func(t *testing.T) {
		system("unrouted", "active", false)
		system("retired-routed", "retired", true)
		if got, _ := list(nil, 200); len(got) != 1 {
			t.Errorf("got %d servers, want case-system alone", len(got))
		}
	})

	t.Run("paging across the keyed and keyless systems", func(t *testing.T) {
		for _, k := range []string{"crm", "", "ledger", ""} {
			system(k, "active", true)
		}
		all, _ := list(nil, 200)
		if len(all) != 5 || keyOrNil(all[0].Key) != "case-system" || keyOrNil(all[1].Key) != "crm" ||
			keyOrNil(all[2].Key) != "ledger" || all[3].Key != nil || all[4].Key != nil {
			t.Fatalf("got %d servers, want case-system, crm, ledger, then the two keyless ones", len(all))
		}
		var want []uuid.UUID
		for _, s := range all {
			want = append(want, s.ID)
		}
		var seen []uuid.UUID
		var after *page.KeyIDCursor
		for range 10 {
			got, next := list(after, 2)
			for _, s := range got {
				seen = append(seen, s.ID)
			}
			if next == nil {
				break
			}
			after = next
		}
		if !slices.Equal(seen, want) {
			t.Errorf("the pages hold %v, want %v once each", seen, want)
		}
	})
}
