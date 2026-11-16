//go:build acceptance

package demoenvironment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// uatIdentityValues are the three values UAT's registry reads for Entra, each
// required as ${VAR:?message} (design.md, Coolify values for UAT).
var uatIdentityValues = []string{"ENTRA_TENANT_ID", "ENTRA_CONSOLE_CLIENT_ID", "AURO_CONSOLE_IDENTITY_CLIENT_ID"}

// deploy-flow: Coolify's compose file fails loudly, as this change leaves it, with
// coolify.uat.yaml beside coolify.yaml. The DAE-only scenarios are unchanged from
// AURO-67 and run again here, because only this change's suite runs on its final PR.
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
		r := compose(t, []string{"AURO_MIGRATE_DATABASE_URL="},
			"--env-file", daeEnv, "-f", daeCompose, "config", "-q")
		if !r.failed() {
			t.Fatal("want a non-zero exit with AURO_MIGRATE_DATABASE_URL empty")
		}
		if !strings.Contains(r.output(), "AURO_MIGRATE_DATABASE_URL") {
			t.Fatalf("want the error to name AURO_MIGRATE_DATABASE_URL, got:\n%s", r.output())
		}
	})

	// Not a scenario: the requirement's "SHALL each ... refuse to start with a
	// required value missing", for the migrate value in UAT's file, which design.md
	// makes coolify.yaml without Keycloak.
	t.Run("a missing migrate value on UAT", func(t *testing.T) {
		r := compose(t, []string{"AURO_MIGRATE_DATABASE_URL="},
			"--env-file", uatEnv, "-f", uatCompose, "config", "-q")
		if !r.failed() {
			t.Fatal("want a non-zero exit with AURO_MIGRATE_DATABASE_URL empty")
		}
		if !strings.Contains(r.output(), "AURO_MIGRATE_DATABASE_URL") {
			t.Fatalf("want the error to name AURO_MIGRATE_DATABASE_URL, got:\n%s", r.output())
		}
	})

	t.Run("a missing UAT identity value", func(t *testing.T) {
		for _, name := range uatIdentityValues {
			t.Run(name, func(t *testing.T) {
				// A value in the environment overrides the env file's, so this empties
				// one value and leaves the others as the example documents them.
				r := compose(t, []string{name + "="},
					"--env-file", uatEnv, "-f", uatCompose, "config", "-q")
				if !r.failed() {
					t.Fatalf("want a non-zero exit with %s empty", name)
				}
				if !strings.Contains(r.output(), name) {
					t.Fatalf("want the error to name %s, got:\n%s", name, r.output())
				}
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
				config := loadComposeConfig(t, c.env, c.file)
				migrate, ok := config.Services["migrate"]
				if !ok {
					t.Fatal("no migrate service")
				}
				registry, ok := config.Services["registry"]
				if !ok {
					t.Fatal("no registry service")
				}

				if !strings.Contains(migrate.Image, "auro-registry") || migrate.Image != registry.Image {
					t.Errorf("want migrate on the registry's image, got %q and %q", migrate.Image, registry.Image)
				}
				if got := commandLine(migrate.Command); got != "-migrate" {
					t.Errorf("migrate command is %q, want -migrate", got)
				}
				if migrate.Entrypoint != nil {
					t.Errorf("migrate has an entrypoint of its own, %v, so the image's /registry entrypoint doesn't run -migrate", migrate.Entrypoint)
				}
				if migrate.PullPolicy != "always" {
					t.Errorf("migrate pull_policy is %q", migrate.PullPolicy)
				}
				if migrate.Restart != "no" {
					t.Errorf("migrate restart is %q", migrate.Restart)
				}
				if got := registry.DependsOn["migrate"].Condition; got != "service_completed_successfully" {
					t.Errorf("registry waits on migrate with condition %q", got)
				}
				for name, service := range config.Services {
					_, carries := service.Environment["AURO_MIGRATE_DATABASE_URL"]
					if carries != (name == "migrate") {
						t.Errorf("service %s: carries AURO_MIGRATE_DATABASE_URL is %v", name, carries)
					}
				}
			})
		}
	})

	t.Run("UAT has no Keycloak and no secret for sign-in", func(t *testing.T) {
		config := loadComposeConfig(t, uatEnv, uatCompose)
		if _, ok := config.Services["keycloak"]; ok {
			t.Error("coolify.uat.yaml has a keycloak service")
		}
		for name, service := range config.Services {
			for variable := range service.Environment {
				if strings.HasPrefix(variable, "KEYCLOAK_") {
					t.Errorf("service %s has %s", name, variable)
				}
			}
		}
		registry, ok := config.Services["registry"]
		if !ok {
			t.Fatal("no registry service")
		}
		for variable := range registry.Environment {
			if strings.HasSuffix(variable, "_SECRET") {
				t.Errorf("registry has %s", variable)
			}
		}
		if got := registry.Environment["AURO_ISSUERS_FILE"]; got != "/etc/auro/issuers.entra.yaml" {
			t.Errorf("registry's AURO_ISSUERS_FILE is %v, want /etc/auro/issuers.entra.yaml", got)
		}
	})

	// Not a scenario: the requirement's "SHALL each pull on every deploy", and that
	// coolify.uat.yaml runs the same services as coolify.yaml without Keycloak. It
	// lists the services the requirement names and refuses no others, because
	// services join both files as their tickets land (design.md).
	t.Run("every named service pulls on every deploy", func(t *testing.T) {
		for _, c := range []struct {
			env, file string
			services  []string
		}{
			{daeEnv, daeCompose, []string{"migrate", "registry", "keycloak", "connect", "evidence", "redact"}},
			{uatEnv, uatCompose, []string{"migrate", "registry", "connect", "evidence", "redact"}},
		} {
			config := loadComposeConfig(t, c.env, c.file)
			for _, name := range c.services {
				service, ok := config.Services[name]
				if !ok {
					t.Errorf("%s has no %s service", c.file, name)
					continue
				}
				if service.PullPolicy != "always" {
					t.Errorf("%s: %s pull_policy is %q", c.file, name, service.PullPolicy)
				}
			}
		}
	})
}
