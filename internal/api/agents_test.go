package api_test

import (
	"slices"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	reg "github.com/Type-B-Digital/auro/internal/registry"
)

// The agents and MCP servers over HTTP (AURO-16), once served: the readers get
// a page, not the stubs' 503. What each field means is the registry reader's
// tests', and the behaviour is the locked suite's.

func TestAgentsAndMcpServersServed(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	f := newServingFixture(t, publicURL, nil, &api.Server{Registry: reg.NewReader(d.PoolAs(t, "auro_registry"))})
	for _, role := range []string{"admin", "auditor"} {
		t.Run(role, func(t *testing.T) {
			b := f.browser()
			b.signIn(t, role)
			var agents, servers policyPage
			decode(t, b.get("/api/v1/agents"), &agents)
			if got := itemKeys(t, agents); !slices.Contains(got, "intake-agent") {
				t.Errorf("the agents are %v, want intake-agent among them", got)
			}
			decode(t, b.get("/api/v1/mcp-servers"), &servers)
			if got := itemKeys(t, servers); !slices.Equal(got, []string{"case-system"}) {
				t.Errorf("the MCP servers are %v, want case-system", got)
			}
		})
	}
}
