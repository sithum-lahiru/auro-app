//go:build acceptance

package gatewayjwt

import (
	"slices"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// Requirement: The Applicant helper's connector app names its seeded principal.
//
// The seed runs on dbtest's database, as seed_test.go's intake agent scenarios do.
// The two scenarios share their names with those, but these are about the principal
// keyed applicant-helper and auro.seed_applicant_helper_client_id.
func TestTheApplicantHelpersConnectorAppNamesItsSeededPrincipal(t *testing.T) {
	t.Run("on a laptop", func(t *testing.T) {
		d := dbtest.New(t)
		d.Seed(t)
		wantApplicantHelperIdentity(t, d, laptopIssuer, applicantHelper)
	})

	t.Run("with another issuer", func(t *testing.T) {
		const (
			issuer   = "https://login.microsoftonline.com/00000000-0000-4000-8000-00000000d3a0/v2.0"
			clientID = "00000000-0000-4000-8000-00000000c0a1"
		)
		d := dbtest.New(t)
		setDatabaseSetting(t, d, "auro.seed_issuer", issuer)
		setDatabaseSetting(t, d, "auro.seed_applicant_helper_client_id", clientID)
		d.Seed(t)
		wantApplicantHelperIdentity(t, d, issuer, clientID)
	})
}

// wantApplicantHelperIdentity wants the principal keyed applicant-helper to have
// one identity under issuer, with subject, kind oidc and source seeded. It's
// seed_test.go's wantIntakeIdentity, for the Applicant helper.
func wantApplicantHelperIdentity(t *testing.T, d *dbtest.DB, issuer, subject string) {
	t.Helper()
	if n := countRows(t, d, `SELECT count(*) FROM registry.principal WHERE key = $1`, applicantHelper); n != 1 {
		t.Fatalf("the seed holds %d principals keyed %s, want one", n, applicantHelper)
	}
	got := identitiesUnder(t, d, applicantHelper, issuer)
	if want := []string{subject + " oidc seeded"}; !slices.Equal(got, want) {
		t.Errorf("under %s the principal keyed %s has the identities %q, as subject, kind and source; want %q",
			issuer, applicantHelper, got, want)
	}
}
