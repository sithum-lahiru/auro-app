//go:build acceptance

package datamodel

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// Paths are relative to the repository root, as the scenarios write them.
const (
	composeFile       = "deploy/compose/coolify.yaml"
	composeEnvExample = "deploy/compose/coolify.env.example"
)

type composeRun struct {
	failed bool
	stdout string
	stderr string
}

type composeDependency struct {
	Condition string `json:"condition"`
}

type composeService struct {
	Image       string                       `json:"image"`
	Command     any                          `json:"command"`
	PullPolicy  string                       `json:"pull_policy"`
	Restart     string                       `json:"restart"`
	DependsOn   map[string]composeDependency `json:"depends_on"`
	Environment map[string]any               `json:"environment"`
}

type composeConfig struct {
	Services map[string]composeService `json:"services"`
}

// repoRoot works because go test runs a package's tests in that package's directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	return root
}

// dockerEnv is what the docker CLI needs and no more, so a value in the developer's
// shell can't stand in for one the env example should document.
func dockerEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if name == "PATH" || name == "HOME" || strings.HasPrefix(name, "DOCKER_") || strings.HasPrefix(name, "XDG_") {
			env = append(env, entry)
		}
	}
	return env
}

func compose(t *testing.T, env []string, args ...string) composeRun {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "docker", append([]string{"compose"}, args...)...)
	cmd.Dir = repoRoot(t)
	cmd.Env = append(dockerEnv(), env...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("docker compose did not run: %v", err)
	}
	return composeRun{failed: err != nil, stdout: stdout.String(), stderr: stderr.String()}
}

func loadComposeConfig(t *testing.T) composeConfig {
	t.Helper()
	run := compose(t, nil, "--env-file", composeEnvExample, "-f", composeFile, "config", "--format", "json")
	if run.failed {
		t.Fatalf("docker compose config failed:\n%s", run.stderr)
	}
	var config composeConfig
	if err := json.Unmarshal([]byte(run.stdout), &config); err != nil {
		t.Fatalf("parse docker compose config: %v", err)
	}
	return config
}

// commandLine reads a command in either of the shapes Compose may print it.
func commandLine(command any) string {
	parts, ok := command.([]any)
	if !ok {
		return fmt.Sprint(command)
	}
	words := make([]string, 0, len(parts))
	for _, part := range parts {
		words = append(words, fmt.Sprint(part))
	}
	return strings.Join(words, " ")
}

func TestCoolifysComposeFileFailsLoudly(t *testing.T) {
	t.Run("a missing value", func(t *testing.T) {
		// With nothing set, Compose may stop at any required value. Every other value
		// is set here, so KEYCLOAK_DB_PASSWORD is the only one it can name. A temporary
		// env file also keeps out any .env beside the compose file.
		example, err := os.ReadFile(filepath.Join(repoRoot(t), composeEnvExample))
		if err != nil {
			t.Fatalf("read the env example: %v", err)
		}
		var kept []string
		for line := range strings.Lines(string(example)) {
			if !strings.HasPrefix(line, "KEYCLOAK_DB_PASSWORD=") {
				kept = append(kept, line)
			}
		}
		envFile := filepath.Join(t.TempDir(), "coolify.env")
		if err := os.WriteFile(envFile, []byte(strings.Join(kept, "")), 0o600); err != nil {
			t.Fatalf("write the env file: %v", err)
		}

		run := compose(t, nil, "--env-file", envFile, "-f", composeFile, "config", "-q")
		if !run.failed {
			t.Fatal("want a non-zero exit with KEYCLOAK_DB_PASSWORD unset")
		}
		if !strings.Contains(run.stderr, "KEYCLOAK_DB_PASSWORD") {
			t.Fatalf("want the error to name KEYCLOAK_DB_PASSWORD, got:\n%s", run.stderr)
		}
	})

	t.Run("a missing migrate value", func(t *testing.T) {
		run := compose(t, []string{"AURO_MIGRATE_DATABASE_URL="},
			"--env-file", composeEnvExample, "-f", composeFile, "config", "-q")
		if !run.failed {
			t.Fatal("want a non-zero exit with AURO_MIGRATE_DATABASE_URL empty")
		}
		if !strings.Contains(run.stderr, "AURO_MIGRATE_DATABASE_URL") {
			t.Fatalf("want the error to name AURO_MIGRATE_DATABASE_URL, got:\n%s", run.stderr)
		}
	})

	t.Run("every value is documented", func(t *testing.T) {
		run := compose(t, nil, "--env-file", composeEnvExample, "-f", composeFile, "config", "-q")
		if run.failed {
			t.Fatalf("want exit 0, got:\n%s", run.stderr)
		}
	})

	t.Run("the registry waits for the migrations", func(t *testing.T) {
		config := loadComposeConfig(t)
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
		if got := commandLine(migrate.Command); got != "/registry -migrate" {
			t.Errorf("migrate command is %q", got)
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

	// Not a scenario: the requirement's "SHALL pull on every deploy". It lists the
	// services the requirement names and doesn't refuse others, because later plans
	// add to this file (A-005) and this test stays locked.
	t.Run("every named service pulls on every deploy", func(t *testing.T) {
		config := loadComposeConfig(t)
		for _, name := range []string{"migrate", "registry", "keycloak", "connect", "evidence", "redact"} {
			service, ok := config.Services[name]
			if !ok {
				t.Errorf("no %s service", name)
				continue
			}
			if service.PullPolicy != "always" {
				t.Errorf("%s pull_policy is %q", name, service.PullPolicy)
			}
		}
	})
}

// Not a spec scenario: design.md's interface for cmd/registry. The compose scenarios
// prove the command is written down, and only this proves it runs. The binary gets
// the one value the migrate service holds, because -migrate has to work before main
// reads any other configuration.
func TestRegistryMigrateFlag(t *testing.T) {
	d := dbtest.New(t)
	ctx := t.Context()

	binary := filepath.Join(t.TempDir(), "registry")
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/registry")
	build.Dir = repoRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/registry: %v\n%s", err, out)
	}

	migrate := func() {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary, "-migrate")
		cmd.Env = []string{"AURO_MIGRATE_DATABASE_URL=" + d.URL}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("registry -migrate: %v\n%s", err, out)
		}
	}

	if err := db.MigrateDownTo(ctx, d.URL, 0); err != nil {
		t.Fatalf("migrate down to 0: %v", err)
	}
	migrate()
	wantStrings(t, "schemas after registry -migrate", allStrings(t, d, presentSchemasSQL, eightSchemas), sorted(eightSchemas))

	// Nothing left to run still exits 0: design.md's rollout leans on that.
	migrate()
}
