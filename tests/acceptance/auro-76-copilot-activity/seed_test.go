//go:build acceptance

package copilotactivity

import (
	"slices"
	"testing"
)

// Requirement: The seed links Northwind's people and labels to the demo tenant.
func TestTheSeedLinksNorthwindsPeopleAndLabelsToTheDemoTenant(t *testing.T) {
	t.Run("a mapped label", func(t *testing.T) {
		d := newSeededDB(t, seedIssuer, map[string]string{
			"auro.seed_microsoft_tenant": "northwind-tenant-2",
			"auro.seed_microsoft_labels": "nw-label-pi=pii,nw-label-general=internal",
		})
		got := allStrings(t, d, `
			SELECT external_id || '=' || data_class::text FROM registry.label_mapping
			WHERE vendor = 'microsoft' AND account_ref = 'northwind-tenant-2'`)
		for _, want := range []string{"nw-label-pi=pii", "nw-label-general=internal"} {
			if !slices.Contains(got, want) {
				t.Errorf("registry.label_mapping under microsoft and northwind-tenant-2 holds %q, want %s among them", got, want)
			}
		}
	})

	t.Run("an unknown data class", func(t *testing.T) {
		d := unseededDB(t, seedIssuer, map[string]string{
			"auro.seed_microsoft_tenant": "northwind-tenant",
			"auro.seed_microsoft_labels": "nw-label-x=secret",
		})
		if failed, _ := seedOutcome(t, d); !failed {
			t.Error("the seed succeeded with the data class secret, want it to fail")
		}
		if n := countRows(t, d, `SELECT count(*) FROM registry.label_mapping WHERE external_id = 'nw-label-x'`); n != 0 {
			t.Errorf("registry.label_mapping holds %d rows for nw-label-x, want none", n)
		}
	})

	t.Run("a linked person", func(t *testing.T) {
		e := newEnv(t, map[string]string{
			"auro.seed_microsoft_tenant": tenant,
			"auro.seed_microsoft_people": "maya.chen=nw-oid-maya",
		})
		maya := person("nw-oid-maya")
		seeded := allStrings(t, e.db, `
			SELECT p.key || ' ' || i.kind || ' ' || i.source::text
			FROM registry.principal_identity i
			JOIN registry.principal p ON p.id = i.principal_id
			WHERE i.issuer = $1 AND i.subject = $2`, maya.Issuer, maya.Subject)
		if !slices.Equal(seeded, []string{"maya.chen oidc seeded"}) {
			t.Errorf("the identities for %s under %s are %q, want maya.chen's, oidc and seeded", maya.Subject, maya.Issuer, seeded)
		}

		s := e.serve(t)
		principals := countRows(t, e.db, `SELECT count(*) FROM registry.principal`)
		s.results(t, s.export(t, prompt("nw-thread-1", "nw-msg-1", maya, at(0), atCheck("a1b2", labelPI))), 1)

		want := queryString(t, e.db, `SELECT id::text FROM registry.principal WHERE key = 'maya.chen'`)
		if row := e.mustInteraction(t, tenant, "nw-thread-1", "nw-msg-1"); row.personID != want {
			t.Errorf("the interaction's person_id is %q, want maya.chen's principal %q", row.personID, want)
		}
		if after := countRows(t, e.db, `SELECT count(*) FROM registry.principal`); after != principals {
			t.Errorf("registry.principal holds %d rows, want still %d", after, principals)
		}
	})

	t.Run("an unknown person key", func(t *testing.T) {
		d := unseededDB(t, seedIssuer, map[string]string{
			"auro.seed_microsoft_tenant": "northwind-tenant",
			"auro.seed_microsoft_people": "nobody.here=nw-oid-x",
		})
		if failed, _ := seedOutcome(t, d); !failed {
			t.Error("the seed succeeded with the person key nobody.here, want it to fail")
		}
		if n := countRows(t, d, `SELECT count(*) FROM registry.principal_identity WHERE subject = 'nw-oid-x'`); n != 0 {
			t.Errorf("registry.principal_identity holds %d rows with subject nw-oid-x, want none", n)
		}
	})

	t.Run("the settings unset", func(t *testing.T) {
		d := newSeededDB(t, seedIssuer, nil) // fails the test if the seed fails
		n := countRows(t, d, `
			SELECT count(*) FROM registry.principal_identity
			WHERE issuer LIKE 'https://login.microsoftonline.com/%'`)
		if n != 0 {
			t.Errorf("registry.principal_identity holds %d rows under Entra issuers, want none", n)
		}
	})
}

// Requirement: The seed holds the Microsoft resources.
func TestTheSeedHoldsTheMicrosoftResources(t *testing.T) {
	t.Run("the Microsoft resources", func(t *testing.T) {
		d := newSeededDB(t, seedIssuer, nil)

		if n := countRows(t, d, `
			SELECT count(*) FROM registry.resource WHERE key = 'northwind-m365' AND type = 'system'`); n != 1 {
			t.Fatalf("registry.resource holds %d systems with key northwind-m365, want 1", n)
		}
		systemID := queryString(t, d, `SELECT id::text FROM registry.resource WHERE key = 'northwind-m365'`)
		if got := queryString(t, d, `SELECT source::text FROM registry.resource WHERE id = $1`, systemID); got != "seeded" {
			t.Errorf("northwind-m365's source is %q, want seeded", got)
		}

		got := allStrings(t, d, `
			SELECT format('%s %s {%s} %s %s', r.key, r.type, array_to_string(r.data_classes, ','), r.source,
			              coalesce((r.system_id = $1::uuid)::text, 'no-system'))
			FROM registry.resource r
			WHERE r.key = ANY($2::text[])
			ORDER BY r.key`,
			systemID, []string{"policy-library", "northwind-sharepoint", "northwind-onedrive"})
		want := []string{
			"northwind-onedrive data_source {} seeded true",
			"northwind-sharepoint data_source {} seeded true",
			"policy-library data_source {internal} seeded true",
		}
		if !slices.Equal(got, want) {
			t.Errorf("the Microsoft data sources, as key, type, data classes, source and whether in northwind-m365:\n got %q\nwant %q", got, want)
		}

		identities := allStrings(t, d, `
			SELECT i.source::text
			FROM registry.principal p
			JOIN registry.principal_identity i ON i.principal_id = p.id
			WHERE p.key = 'm365-copilot' AND i.issuer = $1 AND i.subject = $2`, copilotIssuer, copilotSubject)
		if !slices.Equal(identities, []string{"seeded"}) {
			t.Errorf("m365-copilot's identities under %s and %s have the sources %q, want one, seeded",
				copilotIssuer, copilotSubject, identities)
		}
	})
}
