//go:build acceptance

package approvedmodels

import (
	"slices"
	"testing"

	"github.com/Type-B-Digital/auro/internal/models"
)

// Requirement: A bad list fails to load as a whole.
//
// Every refusal wants an error and no models, because the requirement says Parse
// never returns part of a list. Each one first checks that the unchanged fixture
// loads, so the refusal comes from the one change the scenario makes.
func TestABadListFailsToLoadAsAWhole(t *testing.T) {
	t.Run("the Northwind file loads", func(t *testing.T) {
		list := loads(t, northwindPath, northwindFile(t))
		wantModels(t, northwindPath, list, 3)
		if got, want := keysOf(list), []string{claudeKey, miniKey, gpt4oKey}; !slices.Equal(got, want) {
			t.Errorf("the Northwind models are %q, want %q", got, want)
		}

		mini := modelOf(t, list, miniKey)
		if mini.Version != "2025-04-14" {
			t.Errorf("%s is pinned to %q, want 2025-04-14", miniKey, mini.Version)
		}

		// design.md writes this entry out in full, so Parse carries each field.
		for _, field := range []struct{ name, got, want string }{
			{"family", mini.Family, "gpt-4.1-mini"},
			{"provider", mini.Provider, "azure-openai"},
			{"deployment_kind", mini.DeploymentKind, "standard"},
			{"region", mini.Region, "canadaeast"},
			{"residency", mini.Residency, "CA"},
			{"status", mini.Status, "approved"},
			{"conditions.residency", mini.Conditions.Residency, "CA"},
		} {
			if field.got != field.want {
				t.Errorf("%s's %s is %q, want %q", miniKey, field.name, field.got, field.want)
			}
		}
		if mini.DisplayName == "" {
			t.Errorf("%s has no display name", miniKey)
		}
		if got, want := classesOf(mini), []string{"internal", "pii", "public"}; !slices.Equal(got, want) {
			t.Errorf("%s allows %q, want %q", miniKey, got, want)
		}
		if got := mini.Conditions.DeploymentKinds; !slices.Equal(got, []string{"standard"}) {
			t.Errorf("%s's conditions.deployment_kinds are %q, want [standard]", miniKey, got)
		}

		// ADR-020: only the two pinned Standard deployments in Canada East receive
		// personal information, and the third model takes non-personal data only.
		var personal []string
		for _, m := range list.Models {
			if slices.Contains(m.AllowedDataClasses, models.DataClass("pii")) {
				personal = append(personal, m.Key)
			}
		}
		slices.Sort(personal)
		if want := []string{miniKey, gpt4oKey}; !slices.Equal(personal, want) {
			t.Errorf("the models that allow pii are %q, want only %q (ADR-020)", personal, want)
		}
		gpt4o := modelOf(t, list, gpt4oKey)
		if gpt4o.Version != "2024-11-20" {
			t.Errorf("%s is pinned to %q, want 2024-11-20", gpt4oKey, gpt4o.Version)
		}
		if gpt4o.DeploymentKind != "standard" || gpt4o.Region != "canadaeast" || gpt4o.Residency != "CA" {
			t.Errorf("%s is %s in %s, residency %s, want standard in canadaeast, residency CA",
				gpt4oKey, gpt4o.DeploymentKind, gpt4o.Region, gpt4o.Residency)
		}
		claude := modelOf(t, list, claudeKey)
		if claude.Provider != "anthropic" || claude.Residency != "US" {
			t.Errorf("%s is provider %q, residency %q, want anthropic and US", claudeKey, claude.Provider, claude.Residency)
		}
		if got, want := classesOf(claude), []string{"internal", "public"}; !slices.Equal(got, want) {
			t.Errorf("%s allows %q, want only %q", claudeKey, got, want)
		}
	})

	t.Run("an unknown field", func(t *testing.T) {
		for _, field := range unknownFields {
			t.Run(field.name, func(t *testing.T) {
				msg := refusedAfter(t, func(f map[string]any) { field.add(t, f) })
				wantNamed(t, msg, "notes")
			})
		}
	})

	t.Run("a floating version", func(t *testing.T) {
		// yaml.Marshal quotes "*", so the file holds a string, not an alias.
		for _, version := range []string{"latest", "*", "2024-latest"} {
			t.Run(version, func(t *testing.T) {
				msg := refusedAfter(t, func(f map[string]any) {
					entry(t, f, gpt4oKey)["version"] = version
				})
				wantNamed(t, msg, gpt4oKey)
			})
		}
	})

	t.Run("a repeated key", func(t *testing.T) {
		// The second entry is another deployment, in Canada Central, so only its
		// key can repeat. Under a key of its own, it loads.
		addCentral := func(f map[string]any, key string) {
			m := copyOf(t, entry(t, f, gpt4oKey))
			m["key"] = key
			m["display_name"] = "GPT-4o (Canada Central)"
			m["region"] = "canadacentral"
			appendEntry(t, f, m)
		}
		f := fixture(t)
		addCentral(f, "gpt-4o-canada-central")
		wantModels(t, "the fixture with gpt-4o-canada-central", loads(t, "the fixture with gpt-4o-canada-central", encode(t, f)), 4)

		msg := refusedAfter(t, func(f map[string]any) { addCentral(f, gpt4oKey) })
		wantNamed(t, msg, gpt4oKey)
	})

	t.Run("a repeated deployment", func(t *testing.T) {
		// A second key for the deployment gpt-4o-canada-east names. The keys don't
		// contain each other, so naming one never names the other.
		const twinKey = "northwind-intake-4o"
		addTwin := func(f map[string]any, region string) {
			m := copyOf(t, entry(t, f, gpt4oKey))
			m["key"] = twinKey
			m["display_name"] = "Northwind intake assistant model"
			m["allowed_data_classes"] = []any{"public"}
			if region != "" {
				m["region"] = region
			}
			appendEntry(t, f, m)
		}
		// The five fields together are the deployment, so in another region the
		// twin is a deployment of its own, and loads.
		f := fixture(t)
		addTwin(f, "canadacentral")
		wantModels(t, "the fixture with the twin in canadacentral", loads(t, "the fixture with the twin in canadacentral", encode(t, f)), 4)

		msg := refusedAfter(t, func(f map[string]any) { addTwin(f, "") })
		wantNamed(t, msg, gpt4oKey, twinKey)
	})

	t.Run("another schema version", func(t *testing.T) {
		msg := refusedAfter(t, func(f map[string]any) { f["schema_version"] = 2 })
		wantNamed(t, msg, "schema_version")
	})

	t.Run("an approval its own deployment breaks", func(t *testing.T) {
		msg := refusedAfter(t, func(f map[string]any) {
			m := entry(t, f, miniKey)
			m["status"] = "approved"
			m["residency"] = "US"
			conditionsOf(t, m)["residency"] = "CA"
		})
		wantNamed(t, msg, miniKey, "residency")
	})

	t.Run("an approval its own deployment kind breaks", func(t *testing.T) {
		msg := refusedAfter(t, func(f map[string]any) {
			m := entry(t, f, miniKey)
			m["status"] = "approved"
			m["deployment_kind"] = "global"
			conditionsOf(t, m)["deployment_kinds"] = []any{"standard"}
		})
		wantNamed(t, msg, miniKey, "deployment_kind")
	})

	t.Run("an unknown data class", func(t *testing.T) {
		msg := refusedAfter(t, func(f map[string]any) {
			entry(t, f, gpt4oKey)["allowed_data_classes"] = []any{"public", "internal", "secret"}
		})
		wantNamed(t, msg, "secret")
	})

	t.Run("a repeated data class", func(t *testing.T) {
		msg := refusedAfter(t, func(f map[string]any) {
			entry(t, f, gpt4oKey)["allowed_data_classes"] = []any{"pii", "pii"}
		})
		wantNamed(t, msg, gpt4oKey, "pii")
	})

	t.Run("a file over 1 MiB", func(t *testing.T) {
		valid := encode(t, fixture(t))
		// "Over" 1 MiB: a file of exactly 1 MiB still loads.
		wantModels(t, "a valid file of exactly 1 MiB", loads(t, "a valid file of exactly 1 MiB", padTo(t, valid, mib)), 3)

		msg := refused(t, "a valid file of 1 MiB and one byte", padTo(t, valid, mib+1))
		if !saysOverMiB(msg) {
			t.Errorf("the error doesn't say the file is over 1 MiB: %s", msg)
		}
	})
}
