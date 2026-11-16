//go:build acceptance

package gatewayjwt

import (
	"slices"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// Requirement: The intake agent's client names its seeded principal.
func TestTheIntakeAgentsClientNamesItsSeededPrincipal(t *testing.T) {
	t.Run("on a laptop", func(t *testing.T) {
		d := dbtest.New(t)
		d.Seed(t)
		wantIntakeIdentity(t, d, laptopIssuer, intakeAgent)
	})

	t.Run("with another issuer", func(t *testing.T) {
		const (
			issuer   = "https://login.microsoftonline.com/00000000-0000-4000-8000-00000000d3a0/v2.0"
			clientID = "00000000-0000-4000-8000-00000000a6e1"
		)
		d := dbtest.New(t)
		setDatabaseSetting(t, d, "auro.seed_issuer", issuer)
		setDatabaseSetting(t, d, "auro.seed_intake_agent_client_id", clientID)
		d.Seed(t)
		wantIntakeIdentity(t, d, issuer, clientID)
	})
}

// wantIntakeIdentity wants the principal keyed intake-agent to have one identity
// under issuer, with subject, kind oidc and source seeded.
func wantIntakeIdentity(t *testing.T, d *dbtest.DB, issuer, subject string) {
	t.Helper()
	if n := countRows(t, d, `SELECT count(*) FROM registry.principal WHERE key = $1`, intakeAgent); n != 1 {
		t.Fatalf("the seed holds %d principals keyed %s, want one", n, intakeAgent)
	}
	got := identitiesUnder(t, d, intakeAgent, issuer)
	if want := []string{subject + " oidc seeded"}; !slices.Equal(got, want) {
		t.Errorf("under %s the principal keyed %s has the identities %q, as subject, kind and source; want %q",
			issuer, intakeAgent, got, want)
	}
}
