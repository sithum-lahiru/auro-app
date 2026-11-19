//go:build acceptance

package uatgateway

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// daeGatewayValues are the gateway's seven values on DAE, which "a missing gateway
// value" names.
var daeGatewayValues = []string{
	"OPENAI_API_KEY",
	"ANTHROPIC_API_KEY",
	"AZURE_OPENAI_RESOURCE",
	"AZURE_TENANT_ID",
	"AZURE_CLIENT_ID",
	"AZURE_CLIENT_SECRET",
	"AGENTGATEWAY_SESSION_KEY",
}

// uatGatewayValues are DAE's without the client secret, which "a missing UAT
// gateway value" names, because UAT's gateway reaches Azure as its managed identity.
var uatGatewayValues = []string{
	"OPENAI_API_KEY",
	"ANTHROPIC_API_KEY",
	"AZURE_OPENAI_RESOURCE",
	"AZURE_TENANT_ID",
	"AZURE_CLIENT_ID",
	"AGENTGATEWAY_SESSION_KEY",
}

// uatIdentityValues are the three values UAT's registry reads for Entra.
var uatIdentityValues = []string{"ENTRA_TENANT_ID", "ENTRA_CONSOLE_CLIENT_ID", "AURO_CONSOLE_IDENTITY_CLIENT_ID"}

// The services the requirement names for each file. UAT's is DAE's without
// Keycloak, and since this change with agentgateway.
var (
	daeServices = []string{"migrate", "registry", "authorizer", "case-system", "keycloak", "connect", "evidence", "redact", "agentgateway"}
	uatServices = []string{"migrate", "registry", "authorizer", "case-system", "connect", "evidence", "redact", "agentgateway"}
)

// wantMissing runs docker compose config -q on file with envFile, and name set to
// the empty string, and wants a non-zero exit naming name.
func wantMissing(t *testing.T, envFile, file, name string) {
	t.Helper()
	// A value in the environment overrides the env file's, so this empties one value
	// and leaves the others as the example documents them.
	r := compose(t, []string{name + "="}, "--env-file", envFile, "-f", file, "config", "-q")
	if !r.failed() {
		t.Errorf("%s with %s empty: want a non-zero exit, got exit 0", file, name)
		return
	}
	if !strings.Contains(r.output(), name) {
		t.Errorf("%s with %s empty: want the error to name %s, got:\n%s", file, name, name, r.output())
	}
}

// deploy-flow: Coolify's compose file fails loudly. design.md locks the requirement
// whole, its unchanged scenarios included, because only this change's suite runs
// on its final PR.
func TestCoolifysComposeFileFailsLoudly(t *testing.T) {
	t.Run("a missing value", func(t *testing.T) {
		// With nothing set, Compose may stop at any required value. Every other value
		// is set here, so KEYCLOAK_DB_PASSWORD is the only one it can name. A temporary
		// env file also keeps out any .env beside the compose file.
		var kept []string
		for line := range strings.Lines(readRepoFile(t, daeEnv)) {
			if !strings.HasPrefix(line, "KEYCLOAK_DB_PASSWORD=") {
				kept = append(kept, line)
			}
		}
		envFile := filepath.Join(t.TempDir(), "coolify.env")
		if err := os.WriteFile(envFile, []byte(strings.Join(kept, "")), 0o600); err != nil {
			t.Fatalf("write the env file: %v", err)
		}

		r := compose(t, nil, "--env-file", envFile, "-f", daeCompose, "config", "-q")
		if !r.failed() {
			t.Fatal("want a non-zero exit with KEYCLOAK_DB_PASSWORD unset")
		}
		if !strings.Contains(r.output(), "KEYCLOAK_DB_PASSWORD") {
			t.Fatalf("want the error to name KEYCLOAK_DB_PASSWORD, got:\n%s", r.output())
		}
	})

	t.Run("a missing migrate value", func(t *testing.T) {
		wantMissing(t, daeEnv, daeCompose, "AURO_MIGRATE_DATABASE_URL")
	})

	t.Run("a missing gateway value", func(t *testing.T) {
		for _, name := range daeGatewayValues {
			t.Run(name, func(t *testing.T) {
				wantMissing(t, daeEnv, daeCompose, name)
			})
		}
	})

	t.Run("a missing Authorizer value", func(t *testing.T) {
		wantMissing(t, daeEnv, daeCompose, "AURO_AUTHORIZER_DATABASE_URL")
	})

	t.Run("a missing UAT identity value", func(t *testing.T) {
		for _, name := range uatIdentityValues {
			t.Run(name, func(t *testing.T) {
				wantMissing(t, uatEnv, uatCompose, name)
			})
		}
	})

	t.Run("a missing UAT gateway value", func(t *testing.T) {
		for _, name := range uatGatewayValues {
			t.Run(name, func(t *testing.T) {
				wantMissing(t, uatEnv, uatCompose, name)
			})
		}
	})

	t.Run("every value is documented", func(t *testing.T) {
		for _, c := range []struct{ env, file string }{{daeEnv, daeCompose}, {uatEnv, uatCompose}} {
			r := compose(t, nil, "--env-file", c.env, "-f", c.file, "config", "-q")
			if r.failed() {
				t.Errorf("%s with %s: want exit 0, got:\n%s", c.file, c.env, r.output())
			}
		}
	})

	t.Run("the registry waits for the migrations", func(t *testing.T) {
		for _, c := range []struct{ env, file string }{{daeEnv, daeCompose}, {uatEnv, uatCompose}} {
			t.Run(filepath.Base(c.file), func(t *testing.T) {
				config := loadCompose(t, c.env, c.file)
				migrate := config.service(t, "migrate")
				registry := config.service(t, "registry")

				migrateImage, registryImage := text(migrate["image"]), text(registry["image"])
				if imageName(migrateImage) != "auro-registry" || migrateImage != registryImage {
					t.Errorf("want migrate on the registry's auro-registry image, got %q and %q", migrateImage, registryImage)
				}
				if got := commandLine(migrate["command"]); got != "-migrate" {
					t.Errorf("migrate's command is %q, want -migrate", got)
				}
				if migrate["entrypoint"] != nil {
					t.Errorf("migrate has an entrypoint of its own, %v, so the image's /registry entrypoint doesn't run -migrate", migrate["entrypoint"])
				}
				if got := text(migrate["pull_policy"]); got != "always" {
					t.Errorf("migrate's pull_policy is %q, want always", got)
				}
				if got := text(migrate["restart"]); got != "no" {
					t.Errorf("migrate's restart is %q, want no", got)
				}
				if got := text(dig(registry, "depends_on", "migrate", "condition")); got != "service_completed_successfully" {
					t.Errorf("registry waits on migrate with condition %q, want service_completed_successfully", got)
				}
				for _, name := range slices.Sorted(maps.Keys(config.Services)) {
					_, carries := environment(config.Services[name])["AURO_MIGRATE_DATABASE_URL"]
					if carries != (name == "migrate") {
						t.Errorf("service %s: carries AURO_MIGRATE_DATABASE_URL is %v, want %v", name, carries, name == "migrate")
					}
				}
			})
		}
	})

	t.Run("the Authorizer's service", func(t *testing.T) {
		config := loadCompose(t, daeEnv, daeCompose)
		authorizer := config.service(t, "authorizer")

		if got := text(authorizer["image"]); imageName(got) != "auro-authorizer" {
			t.Errorf("authorizer's image is %q, want the auro-authorizer image", got)
		}
		if got := text(authorizer["pull_policy"]); got != "always" {
			t.Errorf("authorizer's pull_policy is %q, want always", got)
		}
		if got := text(authorizer["restart"]); got != "unless-stopped" {
			t.Errorf("authorizer's restart is %q, want unless-stopped", got)
		}
		want := exampleValue(t, daeEnv, "AURO_AUTHORIZER_DATABASE_URL")
		if got, ok := environment(authorizer)["DATABASE_URL"]; !ok || got != want {
			t.Errorf("authorizer's DATABASE_URL is %q (set: %v), want the example's AURO_AUTHORIZER_DATABASE_URL", got, ok)
		}
		if got := commandLine(dig(authorizer, "healthcheck", "test")); !strings.Contains(got, "/authorizer -readycheck") {
			t.Errorf("authorizer's healthcheck runs %q, want /authorizer -readycheck", got)
		}
		if got := authorizer["stop_grace_period"]; !isDuration(got, 30*time.Second) {
			t.Errorf("authorizer's stop_grace_period is %v, want 30s", got)
		}
		if !absent(authorizer["ports"]) {
			t.Errorf("authorizer has ports %v, want none", authorizer["ports"])
		}
		if exposed := stringList(authorizer["expose"]); !slices.Contains(exposed, "9090") {
			t.Errorf("authorizer exposes %q, want 9090 among them", exposed)
		}
	})

	t.Run("UAT has no Keycloak and no secret for sign-in", func(t *testing.T) {
		config := loadCompose(t, uatEnv, uatCompose)
		if _, ok := config.Services["keycloak"]; ok {
			t.Error("coolify.uat.yaml has a keycloak service")
		}
		for name, service := range config.Services {
			for variable := range environment(service) {
				if strings.HasPrefix(variable, "KEYCLOAK_") {
					t.Errorf("service %s has %s", name, variable)
				}
			}
		}
		registry := environment(config.service(t, "registry"))
		for variable := range registry {
			if strings.HasSuffix(variable, "_SECRET") {
				t.Errorf("registry has %s", variable)
			}
		}
		if got := registry["AURO_ISSUERS_FILE"]; got != "/etc/auro/issuers.entra.yaml" {
			t.Errorf("registry's AURO_ISSUERS_FILE is %q, want /etc/auro/issuers.entra.yaml", got)
		}
	})

	// Not a scenario: the requirement's "SHALL each pull on every deploy", and the
	// services it names for each file, agentgateway on UAT among them. It refuses no
	// others, because services join both files as their tickets land, such as
	// AURO-29's teams-bot (design.md, "Test strategy").
	t.Run("every named service pulls on every deploy", func(t *testing.T) {
		for _, c := range []struct {
			env, file string
			services  []string
		}{
			{daeEnv, daeCompose, daeServices},
			{uatEnv, uatCompose, uatServices},
		} {
			config := loadCompose(t, c.env, c.file)
			for _, name := range c.services {
				service, ok := config.Services[name]
				if !ok {
					t.Errorf("%s has no %s service", c.file, name)
					continue
				}
				if got := text(service["pull_policy"]); got != "always" {
					t.Errorf("%s: %s's pull_policy is %q, want always", c.file, name, got)
				}
			}
		}
	})
}

// isDuration reports whether Compose printed want, as a duration string or as
// nanoseconds.
func isDuration(v any, want time.Duration) bool {
	switch v := v.(type) {
	case string:
		d, err := time.ParseDuration(v)
		return err == nil && d == want
	case float64:
		return time.Duration(v) == want
	}
	return false
}
