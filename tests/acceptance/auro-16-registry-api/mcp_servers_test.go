//go:build acceptance

package registryapi

import (
	"fmt"
	"slices"
	"testing"
)

// The systems and tool the scenarios name, all the seed's.
const (
	keyCaseSystem = "case-system"
	keyUpdateCase = "case-system.update-case"
)

var unlistedSystems = []string{"hr-payroll", "northwind-m365"}

// Requirement: The MCP server list.
func TestTheMCPServerList(t *testing.T) {
	t.Run("Northwind's MCP servers", func(t *testing.T) {
		e := newEnv(t)
		jordan := e.personNamed(t, "Jordan Blake")

		p := e.page(t, mcpServersPath, e.auditor(t))
		items := decodeMcpServers(t, p)

		var names []string
		for _, s := range items {
			names = append(names, s.name())
		}
		if len(items) != 1 {
			t.Errorf("%s lists %d MCP servers, %q, want only case-system", p.what, len(items), names)
		}
		for _, key := range unlistedSystems {
			if _, ok := mcpServerByKey(items, key); ok {
				t.Errorf("%s lists %s", p.what, key)
			}
		}

		s, ok := mcpServerByKey(items, keyCaseSystem)
		if !ok {
			t.Fatalf("%s doesn't list case-system", p.what)
		}
		const what = "case-system"
		if s.DisplayName == nil || *s.DisplayName != "Case system" {
			t.Errorf("%s's displayName is %s, want \"Case system\"", what, describe(s.DisplayName))
		}
		if s.Source != "seeded" {
			t.Errorf("%s's source is %q, want seeded", what, s.Source)
		}
		wantToolCount(t, what, s, 3)
		wantOwner(t, what, s.Owner, jordan, "Jordan Blake", "")
	})

	t.Run("only the tools with a route count", func(t *testing.T) {
		e := newEnv(t)
		caseSystem := e.systemID(t, keyCaseSystem)
		retired := ownerExec(t, e.db, `
			UPDATE registry.resource SET status = 'retired', retired_at = now(), updated_at = now()
			WHERE type = 'tool' AND key = $1`, keyUpdateCase)
		if retired != 1 {
			t.Fatalf("retired %d tools keyed %s, want the seed's one", retired, keyUpdateCase)
		}
		addTool(t, e.db, caseSystem, "case-system.look-up-tenancy", false)

		items := e.allMcpServers(t, mcpServersPath, e.auditor(t))
		s, ok := mcpServerByKey(items, keyCaseSystem)
		if !ok {
			t.Fatalf("GET %s doesn't list case-system", mcpServersPath)
		}
		wantToolCount(t, "case-system, with update-case retired and an unrouted tool added,", s, 2)
	})

	t.Run("a system with no routed tool, and a retired one", func(t *testing.T) {
		e := newEnv(t)
		added := addSystems(t, e.db, []mcpSystem{
			{key: "northwind-unrouted-system", routed: false},
			{key: "northwind-retired-system", status: "retired", routed: true},
		})
		unrouted, retired := added[0], added[1]

		items := e.allMcpServers(t, mcpServersPath, e.auditor(t))
		for _, s := range items {
			switch s.ID {
			case unrouted:
				t.Errorf("GET %s lists the active system whose only tool has no registry.tool row", mcpServersPath)
			case retired:
				t.Errorf("GET %s lists the retired system with an active routed tool", mcpServersPath)
			}
		}
		if _, ok := mcpServerByKey(items, keyCaseSystem); !ok {
			t.Errorf("GET %s doesn't list case-system, so leaving the two out proves nothing", mcpServersPath)
		}
	})

	t.Run("following the cursor across the MCP servers", func(t *testing.T) {
		e := newEnv(t)
		// Every third system has no key. The keyed ones are committed in reverse
		// key order, so the order they were written in isn't the list's.
		var systems []mcpSystem
		for i := range 60 {
			if i%3 == 2 {
				systems = append(systems, mcpSystem{routed: true})
				continue
			}
			systems = append(systems, mcpSystem{key: fmt.Sprintf("northwind-mcp-%02d", 59-i), routed: true})
		}
		added := addSystems(t, e.db, systems)
		s := e.auditor(t)

		unpagedPage := e.page(t, mcpServersPath+"?limit=200", s)
		if unpagedPage.next != "" {
			t.Fatalf("%s has a nextCursor, so the unpaged list isn't one page", unpagedPage.what)
		}
		unpaged := mcpServersListed(decodeMcpServers(t, unpagedPage))
		unpagedIDs := ids(unpaged)
		for _, id := range added {
			if !slices.Contains(unpagedIDs, id) {
				t.Fatalf("%s doesn't list the added system %s", unpagedPage.what, id)
			}
		}

		const limit = 25
		path := fmt.Sprintf("%s?limit=%d", mcpServersPath, limit)
		var pages [][]listed
		for _, p := range e.follow(t, path, s) {
			pages = append(pages, mcpServersListed(decodeMcpServers(t, p)))
		}
		wantFollowed(t, "GET "+path+", followed", unpaged, pages, limit)
	})
}

// wantToolCount wants the server's toolCount to be want.
func wantToolCount(t *testing.T, what string, s mcpServerItem, want int64) {
	t.Helper()
	if s.ToolCount == nil {
		t.Errorf("%s has no toolCount, want %d", what, want)
		return
	}
	if *s.ToolCount != want {
		t.Errorf("%s's toolCount is %d, want %d", what, *s.ToolCount, want)
	}
}
