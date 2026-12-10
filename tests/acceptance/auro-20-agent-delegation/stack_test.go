//go:build acceptance

package agentdelegation

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v3"
)

// The stub's three listeners, by the names the stack's network gives it.
const (
	caseSystemHost = "case-system"
	modelsURL      = "http://models:8091"
	jwksURL        = "http://issuer:8092/jwks.json"
)

const (
	fallbackIssuer   = "https://auth.northwind.test/realms/auro"
	fallbackAudience = "auro-gateway"
)

// Fake provider keys and session key, new on every run.
var (
	openAIKey    = "northwind-openai-key-" + randomHex(12)
	anthropicKey = "northwind-anthropic-key-" + randomHex(12)
	azureKey     = "northwind-azure-key-" + randomHex(12)
	sessionKey   = randomHex(32)
)

// stack is design.md's end-to-end stack: AURO-114's shape, under the laptop's
// claim map, with the delegation test pack in its registry.
type stack struct {
	network    string
	stub       string
	postgres   string
	authorizer string
	gateway    string

	modelBase string
	mcpBase   string

	issuer   string
	audience string

	db       *pgxpool.Pool
	cleanups []func()
}

func (s *stack) onClose(f func()) { s.cleanups = append(s.cleanups, f) }

func (s *stack) close() {
	for i := len(s.cleanups) - 1; i >= 0; i-- {
		s.cleanups[i]()
	}
	s.cleanups = nil
}

// shared is the one stack every agent-delegation scenario uses. The first test to
// ask for it starts it, and TestMain closes it.
var shared struct {
	once  sync.Once
	stack *stack
	ok    bool
}

func endToEnd(t *testing.T) *stack {
	t.Helper()
	shared.once.Do(func() {
		shared.stack = &stack{}
		shared.stack.start(t)
		shared.stack.waitForModelCallsAllowed(t)
		shared.ok = true
	})
	if !shared.ok {
		t.Fatal("the end-to-end stack didn't start; the first test that asked for it says why")
	}
	return shared.stack
}

func closeShared() {
	if shared.stack != nil {
		shared.stack.close()
	}
	for i := len(built.cleanups) - 1; i >= 0; i-- {
		built.cleanups[i]()
	}
}

var built = struct {
	values   map[string]string
	cleanups []func()
}{values: map[string]string{}}

func buildOnce(t *testing.T, what string, build func(t *testing.T) string) string {
	t.Helper()
	value, done := built.values[what]
	if !done {
		built.values[what] = ""
		value = build(t)
		built.values[what] = value
	}
	if value == "" {
		t.Fatalf("building %s failed in an earlier test", what)
	}
	return value
}

func stubImage(t *testing.T) string {
	t.Helper()
	return buildOnce(t, "the stub's image", func(t *testing.T) string {
		platform := mustDocker(t, "version", "--format", "{{.Server.Os}}/{{.Server.Arch}}")
		goos, goarch, ok := strings.Cut(platform, "/")
		if !ok {
			t.Fatalf("docker version printed %q, want the server's os/arch", platform)
		}
		dir := t.TempDir()
		goBuild(t, []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"},
			"-tags", "acceptance", "-trimpath", "-o", filepath.Join(dir, "stub"), stubPackage)
		writeFile(t, filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\nCOPY stub /stub\nENTRYPOINT [\"/stub\"]\n"))

		tag := "auro-20-stub:acceptance-" + randomHex(6)
		if r := docker(t, "build", "--label", testLabel, "--tag", tag, dir); r.failed {
			t.Fatalf("docker build of the stub failed:\n%s", tail(r.output()))
		}
		built.cleanups = append(built.cleanups, func() { detached("image", "rm", "--force", tag) })
		return tag
	})
}

func registryBinary(t *testing.T) string {
	t.Helper()
	return buildOnce(t, "cmd/registry", func(t *testing.T) string {
		dir, err := os.MkdirTemp("", "auro-20-registry-")
		if err != nil {
			t.Fatalf("make a directory for the registry's binary: %v", err)
		}
		built.cleanups = append(built.cleanups, func() { _ = os.RemoveAll(dir) })
		binary := filepath.Join(dir, "registry")
		goBuild(t, nil, "-o", binary, "./cmd/registry")
		return binary
	})
}

func goBuild(t *testing.T, env []string, args ...string) {
	t.Helper()
	dir, err := root()
	if err != nil {
		t.Fatalf("find the repository root: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"build"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", strings.Join(args, " "), err, tail(string(out)))
	}
}

func authorizerImage(t *testing.T, laptop composeConfig, service map[string]any) string {
	t.Helper()
	return buildOnce(t, "the Authorizer's image", func(t *testing.T) string {
		image := text(service["image"])
		if service["build"] != nil {
			r := compose(t, nil, "--env-file", laptopEnvExample, "-f", laptopCompose, "build", "authorizer")
			if r.failed {
				t.Fatalf("docker compose build authorizer failed:\n%s", tail(r.output()))
			}
			if image == "" {
				image = laptop.Name + "-authorizer"
			}
			return image
		}
		if image == "" {
			t.Fatalf("%s's authorizer service names no image and has no build section", laptopCompose)
		}
		if docker(t, "image", "inspect", image).failed && docker(t, "pull", image).failed {
			t.Fatalf("the local stack runs the Authorizer from %s, which isn't on this machine and can't be pulled", image)
		}
		return image
	})
}

// Containers.

type container struct {
	image      string
	aliases    []string
	env        map[string]string
	publish    []string
	mounts     []string
	entrypoint string
	user       string
	workdir    string
	args       []string
	files      map[string][]byte
}

func (s *stack) run(t *testing.T, c container) string {
	t.Helper()
	dir := t.TempDir()
	var env strings.Builder
	for _, name := range slices.Sorted(maps.Keys(c.env)) {
		fmt.Fprintf(&env, "%s=%s\n", name, c.env[name])
	}
	envPath := filepath.Join(dir, "container.env")
	writeFile(t, envPath, []byte(env.String()))

	args := []string{"create", "--label", testLabel, "--network", s.network, "--env-file", envPath}
	for _, alias := range c.aliases {
		args = append(args, "--network-alias", alias)
	}
	for _, port := range c.publish {
		args = append(args, "--publish", "127.0.0.1::"+port)
	}
	for _, mount := range c.mounts {
		args = append(args, "--volume", mount)
	}
	if c.entrypoint != "" {
		args = append(args, "--entrypoint", c.entrypoint)
	}
	if c.user != "" {
		args = append(args, "--user", c.user)
	}
	if c.workdir != "" {
		args = append(args, "--workdir", c.workdir)
	}
	args = append(args, c.image)
	args = append(args, c.args...)
	id := lastLine(mustDocker(t, args...))
	s.onClose(func() { detached("rm", "--force", "--volumes", id) })

	for _, path := range slices.Sorted(maps.Keys(c.files)) {
		local := filepath.Join(dir, "file-"+randomHex(4))
		writeFile(t, local, c.files[path])
		mustDocker(t, "cp", local, id+":"+path)
	}
	mustDocker(t, "start", id)
	return id
}

// hostPort is where 127.0.0.1 reaches a container's published port, within 10 s.
func hostPort(t *testing.T, id, port string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if r := docker(t, "port", id, port+"/tcp"); !r.failed {
			for line := range strings.Lines(r.stdout) {
				if line = strings.TrimSpace(line); strings.HasPrefix(line, "127.0.0.1:") {
					return line
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("docker never said where %s's port %s is published", id, port)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (s *stack) waitFor(t *testing.T, what, id string, limit time.Duration, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !ready() {
		state := strings.TrimSpace(docker(t, "inspect", "--format", "{{.State.Status}}", id).stdout)
		if state != "running" {
			t.Fatalf("%s is %s, and never got ready:\n%s", what, state, tail(containerLogs(id)))
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s wasn't ready within %v:\n%s", what, limit, tail(containerLogs(id)))
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func containerLogs(id string) string {
	return detached("logs", id).output()
}

// Starting the stack.

// start brings the stack up: its network, the stub, the database with the
// delegation test pack, the Authorizer, then the gateway. The pack goes in before
// the Authorizer starts, so the Authorizer reads it as it loads the registry.
func (s *stack) start(t *testing.T) {
	t.Helper()
	laptop := loadCompose(t, laptopEnvExample, laptopCompose)
	laptopGateway := environment(laptop.service(t, "agentgateway"))
	s.issuer = cmp.Or(laptopGateway["AGENTGATEWAY_JWT_ISSUER"], fallbackIssuer)
	s.audience = cmp.Or(laptopGateway["AGENTGATEWAY_JWT_AUDIENCE"], fallbackAudience)

	s.network = "auro-20-" + randomHex(6)
	mustDocker(t, "network", "create", "--label", testLabel, s.network)
	s.onClose(func() { detached("network", "rm", s.network) })

	s.stub = s.run(t, container{
		image:   stubImage(t),
		aliases: []string{caseSystemHost, "models", "issuer"},
		env:     map[string]string{"STUB_JWKS": string(signer().jwks())},
	})
	s.startPostgres(t, laptop)
	s.insertDelegationPack(t)
	s.startAuthorizer(t, laptop)
	s.startGateway(t, laptop, laptopGateway)
}

func (s *stack) startPostgres(t *testing.T, laptop composeConfig) {
	t.Helper()
	service := laptop.service(t, "postgres")
	env := environment(service)
	user := cmp.Or(env["POSTGRES_USER"], "postgres")
	database := cmp.Or(env["POSTGRES_DB"], user)

	s.postgres = s.run(t, container{
		image:   ensureImage(t, text(service["image"])),
		aliases: []string{"postgres"},
		env:     env,
		publish: []string{"5432"},
	})
	s.waitFor(t, "Postgres", s.postgres, 60*time.Second, func() bool {
		return !docker(t, "exec", s.postgres, "pg_isready", "--quiet", "-h", "127.0.0.1", "-U", user, "-d", database).failed
	})

	dbURL := (&url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, env["POSTGRES_PASSWORD"]),
		Host:     hostPort(t, s.postgres, "5432"),
		Path:     "/" + database,
		RawQuery: "sslmode=disable",
	}).String()
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("connect to the stack's database: %v", err)
	}
	s.onClose(pool.Close)
	s.db = pool

	s.psql(t, user, database, readRepoFile(t, bootstrapSQL))

	example := envExample(t, laptopEnvExample)
	for _, login := range []struct{ name, role, variable string }{
		{"auro_registry_login", "auro_registry", "AURO_REGISTRY_LOGIN_PASSWORD"},
		{"auro_authorizer_login", "auro_authorizer", "AURO_AUTHORIZER_LOGIN_PASSWORD"},
	} {
		password := example[login.variable]
		if password == "" {
			t.Fatalf("%s has no %s, which scripts/db-reset.sh needs", laptopEnvExample, login.variable)
		}
		s.exec(t, "CREATE ROLE "+login.name+" LOGIN PASSWORD "+literal(password)+" IN ROLE "+login.role)
	}

	migrate := exec.CommandContext(t.Context(), registryBinary(t), "-migrate")
	migrate.Env = []string{"AURO_MIGRATE_DATABASE_URL=" + dbURL}
	if out, err := migrate.CombinedOutput(); err != nil {
		t.Fatalf("registry -migrate: %v\n%s", err, tail(string(out)))
	}

	s.exec(t, "ALTER DATABASE "+pgx.Identifier{database}.Sanitize()+" SET auro.seed_issuer = "+literal(s.issuer))
	seed := append([]byte("SET ROLE auro_migrate;\n"), readRepoFile(t, northwindSeed)...)
	s.psql(t, user, database, seed, "--single-transaction")
}

// latestApply is the seed's last applied apply, which the test pack's rows name.
const latestApply = `(SELECT id FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1)`

// The delegation test pack, as design.md's test strategy writes it.
const (
	testPolicy     = "delegation-test"
	ruleNoModelX   = "test-priya-no-model-x"
	ruleNoSearch   = "test-priya-no-search"
	sourceNoModelX = `@id("test-priya-no-model-x")
@rule("Priya Nair may not call Model X.")
forbid (principal == person::"priya.nair", action == Action::"invoke", resource == model::"model-x");`
	sourceNoSearch = `@id("test-priya-no-search")
@rule("Priya Nair may not search the case system.")
forbid (principal == person::"priya.nair", action == Action::"call", resource == tool::"case-system.search-cases");`
)

// insertDelegationPack inserts the delegation test pack as registry rows: one
// custom policy with no registry.policy_scope row, and its two rules.
func (s *stack) insertDelegationPack(t *testing.T) {
	t.Helper()
	s.exec(t, `
		INSERT INTO registry.policy (id, key, name, origin, status, content_hash, last_apply_id, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'Delegation test', 'custom', 'active',
		        'sha256:' || encode(sha256(convert_to($2::text, 'UTF8')), 'hex'), `+latestApply+`, now(), now())`,
		testPolicy, sourceNoModelX+"\n\n"+sourceNoSearch)
	for i, r := range []struct{ key, action, description, source string }{
		{ruleNoModelX, "invoke", "Priya Nair may not call Model X.", sourceNoModelX},
		{ruleNoSearch, "call", "Priya Nair may not search the case system.", sourceNoSearch},
	} {
		s.exec(t, `
			INSERT INTO registry.rule (id, key, origin, action, effect, condition, description, content_hash, status,
			  last_apply_id, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'custom', $2::text::vocab.action, 'deny'::vocab.effect, $3::text, $4,
			  'sha256:' || encode(sha256(convert_to($3::text, 'UTF8')), 'hex'), 'active', `+latestApply+`, now(), now())`,
			r.key, r.action, r.source, r.description)
		s.exec(t, `
			INSERT INTO registry.policy_rule (policy_id, rule_id, position)
			SELECT p.id, r.id, $3 FROM registry.policy p, registry.rule r WHERE p.key = $1 AND r.key = $2`,
			testPolicy, r.key, i+1)
	}
	if n := s.column(t, `SELECT count(*)::text FROM registry.policy_scope sc JOIN registry.policy p ON p.id = sc.policy_id WHERE p.key = $1`, testPolicy); len(n) != 1 || n[0] != "0" {
		t.Fatalf("the delegation test pack has scope rows %v, want none", n)
	}
}

func (s *stack) psql(t *testing.T, user, database string, sql []byte, flags ...string) {
	t.Helper()
	args := []string{"exec", "-i", s.postgres, "psql", "--quiet", "-v", "ON_ERROR_STOP=1", "-U", user, "-d", database}
	r, err := dockerCLI(t.Context(), bytes.NewReader(sql), nil, append(args, flags...)...)
	if err != nil {
		t.Fatalf("docker exec psql did not run: %v", err)
	}
	if r.failed {
		t.Fatalf("psql failed:\n%s", tail(r.output()))
	}
}

func (s *stack) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

func (s *stack) column(t *testing.T, sql string, args ...any) []string {
	t.Helper()
	rows, err := s.db.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
	return values
}

func literal(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func (s *stack) startAuthorizer(t *testing.T, laptop composeConfig) {
	t.Helper()
	service := laptop.service(t, "authorizer")
	c := container{
		image:   authorizerImage(t, laptop, service),
		aliases: []string{"authorizer"},
		env:     environment(service),
		user:    text(service["user"]),
		workdir: text(service["working_dir"]),
	}
	for _, volume := range list(service["volumes"]) {
		if text(dig(volume, "type")) != "bind" {
			continue
		}
		mount := text(dig(volume, "source")) + ":" + text(dig(volume, "target"))
		if dig(volume, "read_only") == true {
			mount += ":ro"
		}
		c.mounts = append(c.mounts, mount)
	}
	if entrypoint := stringList(service["entrypoint"]); len(entrypoint) > 0 {
		c.entrypoint = entrypoint[0]
		c.args = append(c.args, entrypoint[1:]...)
	}
	c.args = append(c.args, stringList(service["command"])...)

	s.authorizer = s.run(t, c)
	s.waitFor(t, "the Authorizer", s.authorizer, 60*time.Second, func() bool {
		return !docker(t, "exec", s.stub, "/stub", "-probe", "authorizer:9090").failed
	})
}

func (s *stack) startGateway(t *testing.T, laptop composeConfig, laptopGateway map[string]string) {
	t.Helper()
	config := stubbedConfig(t)
	s.gateway = s.run(t, container{
		image:   ensureImage(t, text(laptop.service(t, "agentgateway")["image"])),
		aliases: []string{"agentgateway"},
		env:     s.gatewayEnv(t, config, laptopGateway),
		publish: []string{"4000", "4002"},
		args:    []string{"-f", "/config.yaml"},
		files:   map[string][]byte{"/config.yaml": config},
	})
	s.modelBase = "http://" + hostPort(t, s.gateway, "4000")
	s.mcpBase = "http://" + hostPort(t, s.gateway, "4002")
	s.waitFor(t, "the gateway", s.gateway, 30*time.Second, func() bool {
		return listening(http.MethodGet, s.modelBase+"/v1/models") && listening(http.MethodPost, s.mcpBase+"/mcp")
	})
}

var pollClient = &http.Client{Timeout: 2 * time.Second}

func listening(method, address string) bool {
	req, err := http.NewRequest(method, address, nil)
	if err != nil {
		return false
	}
	resp, err := pollClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return true
}

// stubbedConfig is the shipped config.yaml with AURO-7's stubbed provider changes,
// as AURO-114's suite makes it.
func stubbedConfig(t *testing.T) []byte {
	t.Helper()
	doc := parseYAML(t, shippedConfig)
	llm, ok := doc["llm"].(map[string]any)
	if !ok {
		t.Fatalf("%s has no llm mapping", shippedConfig)
	}
	declared := list(llm["providers"])
	for _, entry := range declared {
		p, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("an entry of %s's llm.providers isn't a mapping: %v", shippedConfig, entry)
		}
		params, ok := p["params"].(map[string]any)
		if !ok {
			params = map[string]any{}
			p["params"] = params
		}
		switch p["provider"] {
		case "openAI", "anthropic":
			params["baseUrl"] = modelsURL + "/v1"
		case "azure":
			params["baseUrl"] = modelsURL
			defaults, ok := p["defaults"].(map[string]any)
			if !ok {
				defaults = map[string]any{}
				p["defaults"] = defaults
			}
			defaults["auth"] = map[string]any{"key": azureKey}
		default:
			t.Fatalf("%s declares provider %v of kind %v; the stubbed changes know openAI, anthropic and azure",
				shippedConfig, p["name"], p["provider"])
		}
	}
	llm["providers"] = append(declared, map[string]any{
		"name":     "local",
		"provider": "ollama",
		"params":   map[string]any{"baseUrl": modelsURL + "/v1"},
	})
	out, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("write the stubbed config: %v", err)
	}
	return out
}

var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)`)

// gatewayEnv sets the laptop's claim map, azp, sid and sub, as design.md's end-to-end
// stack has it.
func (s *stack) gatewayEnv(t *testing.T, config []byte, laptopGateway map[string]string) map[string]string {
	t.Helper()
	fixed := map[string]string{}
	for _, pair := range [][2]string{
		{"AGENTGATEWAY_JWT_ISSUER", s.issuer},
		{"AGENTGATEWAY_JWT_AUDIENCE", s.audience},
		{"AGENTGATEWAY_JWKS_URL", jwksURL},
		{"AGENTGATEWAY_AGENT_CLAIM", "azp"},
		{"AGENTGATEWAY_DELEGATION_CLAIM", "sid"},
		{"AGENTGATEWAY_PERSON_CLAIM", "sub"},
		{"OPENAI_API_KEY", openAIKey},
		{"ANTHROPIC_API_KEY", anthropicKey},
		{"AZURE_OPENAI_RESOURCE", "northwind-housing-test"},
	} {
		fixed[pair[0]] = pair[1]
	}
	dae := envExample(t, coolifyEnvExample)

	env := map[string]string{"SESSION_KEY": sessionKey}
	for _, match := range variable.FindAllSubmatch(config, -1) {
		name := string(match[1])
		switch {
		case fixed[name] != "":
			env[name] = fixed[name]
		case laptopGateway[name] != "":
			env[name] = laptopGateway[name]
		case dae[name] != "":
			env[name] = dae[name]
		default:
			t.Fatalf("%s names ${%s}, and neither the local stack nor %s gives it a value", shippedConfig, name, coolifyEnvExample)
		}
	}
	return env
}
