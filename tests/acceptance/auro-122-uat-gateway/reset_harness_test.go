//go:build acceptance

package uatgateway

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The reset as AURO-62 made it: scripts/uat-reset.sh <ssh-host>
// <postgres-container> <compose-project>, run from the repository on a laptop, with
// every remote command through UAT_SSH, every SQL on standard input, the answer to
// its prompt typed on standard input, and the demo tenant's values in
// ~/.config/auro/uat-seed.env.
const (
	resetScript   = "scripts/uat-reset.sh"
	seedFile      = "demo/northwind/seed.sql"
	bootstrapFile = "internal/db/bootstrap.sql"
	postgresImage = "postgres:16"
	sshHost       = "northwind-uat-vm"
)

const (
	// refusalLimit is how long a reset that refuses may take.
	refusalLimit = time.Minute
	// stubLimit bounds a run the guard lets through. With migrate faked, the seed
	// fails on the bootstrap-only database and the script stops there, so this is
	// only a backstop.
	stubLimit = 2 * time.Minute
)

// The demo tenant's values for the values file. Each is fictional, and each is
// distinct, so a leak can be found by its text.
const (
	tenantID  = "00000000-0000-4000-8000-00000000a0e1"
	mayaOID   = "00000000-0000-4000-8000-00000000b0e1"
	jordanOID = "00000000-0000-4000-8000-00000000b0e2"
	priyaOID  = "00000000-0000-4000-8000-00000000b0e3"
	labelID   = "00000000-0000-4000-8000-00000000c0e1"

	// The two agents' Entra client IDs, which this change adds: lower-case GUIDs,
	// as Entra's azp is.
	intakeAgentClientID     = "00000000-0000-4000-8000-00000000d0e1"
	applicantHelperClientID = "00000000-0000-4000-8000-00000000d0e2"
)

// tenantValues are the tenant ID and the object IDs, which "no tenant value in
// sight" covers.
var tenantValues = []string{tenantID, mayaOID, jordanOID, priyaOID}

// The two settings this change adds to the values file, and the two seed settings
// the reset gives them to (design.md, "The reset's values file").
const (
	intakeAgentSetting     = "AURO_SEED_INTAKE_AGENT_CLIENT_ID"
	applicantHelperSetting = "AURO_SEED_APPLICANT_HELPER_CLIENT_ID"
	intakeAgentGUC         = "auro.seed_intake_agent_client_id"
	applicantHelperGUC     = "auro.seed_applicant_helper_client_id"
)

const existsAuro = "SELECT EXISTS (SELECT FROM pg_database WHERE datname = 'auro');"

// fourSettings are the values file's lines before this change. The formats of
// AURO-76's three are AURO-76's; the reset passes them on unread.
func fourSettings() []string {
	return []string{
		"AURO_SEED_ISSUER=https://login.microsoftonline.com/" + tenantID + "/v2.0",
		"AURO_SEED_MICROSOFT_TENANT=" + tenantID,
		"AURO_SEED_MICROSOFT_PEOPLE=maya.chen=" + mayaOID + ",jordan.blake=" + jordanOID + ",priya.nair=" + priyaOID,
		"AURO_SEED_MICROSOFT_LABELS=northwind-confidential=" + labelID,
	}
}

// agentSettings are the two lines this change adds, with the values given.
func agentSettings(intake, helper string) []string {
	return []string{intakeAgentSetting + "=" + intake, applicantHelperSetting + "=" + helper}
}

// uatValues is the values file as UAT's is once task 5.1 adds the two lines.
func uatValues() []string {
	return append(fourSettings(), agentSettings(intakeAgentClientID, applicantHelperClientID)...)
}

var valuesFile = filepath.Join(".config", "auro", "uat-seed.env")

// operatorHome is a laptop's home directory, holding a values file of lines, mode 600.
func operatorHome(t *testing.T, lines ...string) string {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, valuesFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("make the values file's folder: %v", err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write the values file: %v", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("set the values file's mode: %v", err)
	}
	return home
}

// homeFiles is every file under home but the values file, by path, with its text.
func homeFiles(t *testing.T, home string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(home, path)
		if err != nil || rel == valuesFile {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("read %s: %v", home, err)
	}
	return files
}

// uatServer is a throwaway Postgres 16 container standing in for auro-uat-postgres
// as AURO-62 leaves it: the bootstrap's roles and both logins, and, as the test
// asks, the marker on the postgres database and the auro database with a canary row.
type uatServer struct {
	container string
}

type serverState struct {
	marker string // auro.environment on the postgres database; "" sets none
	auro   bool   // whether the auro database exists
}

func newUATServer(t *testing.T, state serverState) *uatServer {
	t.Helper()
	s := &uatServer{container: "northwind-uat-db-" + randomHex(6)}
	r := run(t, "", dockerEnv(), "", 10*time.Minute, "docker", "run", "-d", "--name", s.container,
		"--label", testLabel,
		"-e", "POSTGRES_USER=postgres",
		"-e", "POSTGRES_PASSWORD="+randomHex(16),
		"-e", "PGUSER=postgres",
		postgresImage)
	if r.failed() {
		t.Fatalf("start %s: %s", postgresImage, r.output())
	}
	t.Cleanup(func() { detached("rm", "-f", "-v", s.container) })
	s.waitReady(t)

	s.psql(t, "postgres", "CREATE DATABASE auro;")
	s.psql(t, "auro", readRepoFile(t, bootstrapFile))
	s.psql(t, "auro", fmt.Sprintf(`
		CREATE ROLE auro_migrate_login LOGIN PASSWORD '%s' IN ROLE auro_migrate;
		CREATE ROLE auro_registry_login LOGIN PASSWORD '%s' IN ROLE auro_registry;
		CREATE TABLE public.northwind_canary (note text NOT NULL);
		INSERT INTO public.northwind_canary VALUES ('Northwind Housing Agency, before the reset');`,
		randomHex(16), randomHex(16)))
	if state.marker != "" {
		s.psql(t, "postgres", fmt.Sprintf("ALTER DATABASE postgres SET auro.environment = '%s';", state.marker))
	}
	if !state.auro {
		s.psql(t, "postgres", "DROP DATABASE auro;")
	}
	return s
}

func (s *uatServer) waitReady(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		// Only the final server listens on TCP. The one the image's first start runs
		// for initdb doesn't.
		r := run(t, "", dockerEnv(), "", 30*time.Second, "docker", "exec", s.container,
			"pg_isready", "-q", "-h", "127.0.0.1", "-U", "postgres")
		if !r.failed() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s was not ready within 2 minutes: %s", s.container, r.output())
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// psql runs sql on db as the server's superuser and returns what it prints.
func (s *uatServer) psql(t *testing.T, db, sql string) string {
	t.Helper()
	r := run(t, "", dockerEnv(), sql, time.Minute, "docker", "exec", "-i", s.container,
		"psql", "-X", "-q", "-t", "-A", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", db)
	if r.failed() {
		t.Fatalf("psql on %s failed: %s\n%s", db, r.output(), sql)
	}
	return r.stdout
}

// has runs a query that returns one boolean.
func (s *uatServer) has(t *testing.T, db, query string) bool {
	t.Helper()
	return strings.TrimSpace(s.psql(t, db, query)) == "t"
}

// snapshot is everything on the server a reset could change, as text: each
// database with its OID, which a drop and create would change, the postgres
// database's settings, the auro roles, and the canary.
func (s *uatServer) snapshot(t *testing.T) string {
	t.Helper()
	out := s.psql(t, "postgres", `
		SELECT string_agg(datname || ' ' || oid::text, ', ' ORDER BY datname) FROM pg_database WHERE NOT datistemplate;
		SELECT coalesce((
		  SELECT array_to_string(s.setconfig, ', ')
		  FROM pg_db_role_setting s JOIN pg_database d ON d.oid = s.setdatabase
		  WHERE d.datname = 'postgres' AND s.setrole = 0), 'no settings');
		SELECT string_agg(rolname, ', ' ORDER BY rolname) FROM pg_roles WHERE rolname LIKE 'auro%';`)
	if !s.has(t, "postgres", existsAuro) {
		return out + "no auro database\n"
	}
	if !s.has(t, "auro", "SELECT to_regclass('public.northwind_canary') IS NOT NULL;") {
		return out + "no canary table\n"
	}
	return out + s.psql(t, "auro", "SELECT string_agg(note, ', ') FROM public.northwind_canary;")
}

// The stub's names for the compose project's two containers: migrate, and one more
// service.
const (
	migrateContainer = "northwindmigrate0001"
	serviceContainer = "northwindregistry0001"
)

// stubMark starts each line the stub writes among the script's output, so the
// output can be read without them, and in order with them.
const stubMark = "##northwind-reset-stub##"

// resetStub stands in for the VM.
//
// UAT_SSH is a script that, like sshd, runs its command line with bash in a clean
// environment and passes standard input on. On that side, docker is a script that:
//
//   - runs an exec into the Postgres container for real, after keeping a copy of
//     its standard input and its arguments, numbered in call order, and marking
//     the output when that input drops a database
//   - answers docker ps with the project's two containers, or with migrate alone
//     when the call filters on the migrate service, docker wait with 0, because the
//     script compares wait's output, not its exit code, and docker inspect with
//     nothing
//   - records every other call, such as start and stop, without doing it, and
//     marks the output with it
//
// On the laptop's side, docker records the call and fails, because the reset
// reaches docker only through UAT_SSH.
type resetStub struct {
	dir       string // holds every file below, and each psql call's input
	ssh       string // the UAT_SSH command
	bin       string // holds the fake docker, first on every PATH
	sshLog    string
	dockerLog string
	timeline  string // the script's stdout and stderr, with the stub's marks among them
	postgres  string // the <postgres-container> argument
	project   string // the <compose-project> argument
}

func newResetStub(t *testing.T, server *uatServer) *resetStub {
	t.Helper()
	dir := t.TempDir()
	s := &resetStub{
		dir:       dir,
		ssh:       filepath.Join(dir, "uat-ssh"),
		bin:       filepath.Join(dir, "bin"),
		sshLog:    filepath.Join(dir, "ssh.log"),
		dockerLog: filepath.Join(dir, "docker.log"),
		timeline:  filepath.Join(dir, "timeline"),
		postgres:  server.container,
		project:   "northwind-uat-reset-" + randomHex(4),
	}
	realDocker, err := exec.LookPath("docker")
	if err != nil {
		t.Fatalf("docker is not on the path: %v", err)
	}
	if realDocker, err = filepath.Abs(realDocker); err != nil {
		t.Fatalf("find docker: %v", err)
	}
	// Ubuntu's login shell, which runs an ssh command line on the VM.
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatalf("bash is not on the path: %v", err)
	}
	if bash, err = filepath.Abs(bash); err != nil {
		t.Fatalf("find bash: %v", err)
	}
	// The real docker gets the test's own settings, so it reaches the same daemon.
	var realEnv []string
	for _, entry := range dockerEnv() {
		realEnv = append(realEnv, shellQuote(entry))
	}
	if err := os.MkdirAll(s.bin, 0o755); err != nil {
		t.Fatalf("make the stub's bin: %v", err)
	}
	writeScript(t, filepath.Join(s.bin, "docker"), fmt.Sprintf(fakeDocker,
		shellQuote(s.dockerLog), shellQuote(s.postgres), strings.Join(realEnv, " "), shellQuote(realDocker),
		shellQuote(s.dir), shellQuote(s.timeline), shellQuote(stubMark),
		shellQuote(migrateContainer), shellQuote(serviceContainer)))
	writeScript(t, s.ssh, fmt.Sprintf(fakeSSH,
		shellQuote(s.sshLog), shellQuote(s.bin+string(os.PathListSeparator)+os.Getenv("PATH")), shellQuote(bash)))
	return s
}

const fakeDocker = `#!/bin/sh
# AURO-122's reset tests: docker, on the stub VM and on the laptop.
log=%[1]s
dir=%[5]s
timeline=%[6]s
mark=%[7]s
if [ "${UAT_STUB_REMOTE:-}" != 1 ]; then
	printf 'local\t%%s\n' "$*" >>"$log"
	echo "reset test stub: docker ran on the laptop, not through UAT_SSH" >&2
	exit 1
fi
verb=${1:-}
if [ "$verb" = container ]; then verb=${2:-}; fi
if [ "$verb" = exec ]; then
	for arg in "$@"; do
		[ "$arg" = %[2]s ] || continue
		printf 'postgres\t%%s\n' "$*" >>"$log"
		for flag in "$@"; do
			case $flag in
			-i | --interactive)
				n=$(($(cat "$dir/psql-count" 2>/dev/null || echo 0) + 1))
				echo "$n" >"$dir/psql-count"
				call=$(printf '%%s/psql-%%04d' "$dir" "$n")
				printf '%%s\n' "$*" >"$call.args"
				cat >"$call.sql"
				if grep -qiE 'drop[[:space:]]+database' "$call.sql"; then
					printf '%%s drop: %%s\n' "$mark" "$*" >>"$timeline"
				fi
				exec env -i %[3]s %[4]s "$@" <"$call.sql"
				;;
			esac
		done
		exec env -i %[3]s %[4]s "$@"
	done
fi
printf 'remote\t%%s\n' "$*" >>"$log"
case $verb in
ps)
	case " $* " in
	*com.docker.compose.service=migrate*) echo %[8]s ;;
	*) printf '%%s\n%%s\n' %[8]s %[9]s ;;
	esac
	;;
wait) echo 0 ;;
inspect) ;;
*) printf '%%s %%s: %%s\n' "$mark" "$verb" "$*" >>"$timeline" ;;
esac
exit 0
`

const fakeSSH = `#!/bin/sh
# AURO-122's reset tests: UAT_SSH in place of ssh -T <ssh-host>.
printf '%%s\n' "$*" >>%[1]s
exec env -i PATH=%[2]s UAT_STUB_REMOTE=1 %[3]s -c "$*"
`

func writeScript(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// psqlCall is one psql the reset ran in the Postgres container: its docker
// arguments, and the SQL it was sent on standard input.
type psqlCall struct {
	args string
	sql  string
}

// resetRun is what one run of the reset did.
type resetRun struct {
	code     int  // the exit code, or -1 when the test stopped the script
	stopped  bool // the test stopped it at its time limit
	timeline string
	ssh      string // each UAT_SSH command line, one per line
	docker   string // each docker call, after its kind and a tab
	psql     []psqlCall
}

// run runs the reset from the repository with only what a laptop's shell would
// give it, and answer typed at its prompt. Its stdout and stderr go to one file the
// stub also marks, so their order against the stub's calls is kept. It stops the
// script, and everything the script started, at limit.
func (s *resetStub) run(t *testing.T, home, answer string, limit time.Duration) resetRun {
	t.Helper()
	root := repoRoot(t)
	out, err := os.OpenFile(s.timeline, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("open the script's output file: %v", err)
	}
	defer out.Close()

	cmd := exec.Command(filepath.Join(root, filepath.FromSlash(resetScript)), sshHost, s.postgres, s.project)
	cmd.Dir = root
	cmd.Env = []string{
		"PATH=" + s.bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"TMPDIR=" + t.TempDir(),
		"UAT_SSH=" + s.ssh,
	}
	cmd.Stdin = strings.NewReader(answer + "\n")
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", resetScript, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	r := resetRun{}
	select {
	case err = <-done:
	case <-time.After(limit):
		r.stopped = true
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		err = <-done
	}
	if cmd.ProcessState == nil {
		t.Fatalf("wait for %s: %v", resetScript, err)
	}
	r.code = cmd.ProcessState.ExitCode()
	r.timeline = readIfThere(t, s.timeline)
	r.ssh = readIfThere(t, s.sshLog)
	r.docker = readIfThere(t, s.dockerLog)
	r.psql = s.psqlCalls(t)
	return r
}

// psqlCalls are the psql calls the stub kept, in call order.
func (s *resetStub) psqlCalls(t *testing.T) []psqlCall {
	t.Helper()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		t.Fatalf("read %s: %v", s.dir, err)
	}
	var names []string
	for _, entry := range entries {
		if name := entry.Name(); strings.HasPrefix(name, "psql-") && strings.HasSuffix(name, ".sql") {
			names = append(names, name)
		}
	}
	// Numbered with four digits, so their order is the calls'.
	slices.Sort(names)
	calls := make([]psqlCall, 0, len(names))
	for _, name := range names {
		base := filepath.Join(s.dir, strings.TrimSuffix(name, ".sql"))
		calls = append(calls, psqlCall{
			args: strings.TrimSpace(readIfThere(t, base+".args")),
			sql:  readIfThere(t, base+".sql"),
		})
	}
	return calls
}

func readIfThere(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// output is what the script wrote to stdout and stderr, without the stub's marks.
func (r resetRun) output() string {
	var b strings.Builder
	for line := range strings.Lines(r.timeline) {
		if !strings.HasPrefix(line, stubMark) {
			b.WriteString(line)
		}
	}
	return b.String()
}

// changes are the stub's marks: each docker call on the server that would start,
// stop or remove something, and each psql sent a DROP DATABASE, in order.
func (r resetRun) changes() []string {
	var found []string
	for line := range strings.Lines(r.timeline) {
		if strings.HasPrefix(line, stubMark) {
			found = append(found, strings.TrimSpace(strings.TrimPrefix(line, stubMark)))
		}
	}
	return found
}

// lineWith is the first line of the script's output that holds every one of words,
// whether there is one, and whether it came before the script stopped or dropped
// anything.
func (r resetRun) lineWith(words ...string) (line string, found, beforeChanges bool) {
	changed := false
	for l := range strings.Lines(r.timeline) {
		if strings.HasPrefix(l, stubMark) {
			changed = true
			continue
		}
		all := true
		for _, word := range words {
			if !strings.Contains(l, word) {
				all = false
				break
			}
		}
		if all {
			return strings.TrimSpace(l), true, !changed
		}
	}
	return "", false, false
}

// calls are the docker calls of one kind: local, postgres or remote.
func (r resetRun) calls(kind string) []string {
	var found []string
	for line := range strings.Lines(r.docker) {
		if k, args, ok := strings.Cut(strings.TrimRight(line, "\n"), "\t"); ok && k == kind {
			found = append(found, args)
		}
	}
	return found
}

// seedCall is the psql call the seed went to, and the SQL sent on it before the
// seed's own text. The script sends the seed file as it is, and its settings must
// be in the same session to reach it, so that's where they're looked for.
func (r resetRun) seedCall(t *testing.T) (call psqlCall, before string, found bool) {
	t.Helper()
	seed := strings.TrimSpace(readRepoFile(t, seedFile))
	if seed == "" {
		t.Fatalf("%s is empty", seedFile)
	}
	for _, c := range r.psql {
		if i := strings.Index(c.sql, seed); i >= 0 {
			return c, c.sql[:i], true
		}
	}
	return psqlCall{}, "", false
}

func (r resetRun) describe() string {
	return fmt.Sprintf("exit %d, stopped by the test: %v\n--- output, with the stub's marks\n%s\n--- UAT_SSH command lines\n%s\n--- docker calls\n%s",
		r.code, r.stopped, r.timeline, r.ssh, r.docker)
}

// wantDockerOnlyThroughSSH fails when the script ran docker on the laptop.
func wantDockerOnlyThroughSSH(t *testing.T, r resetRun) {
	t.Helper()
	if calls := r.calls("local"); len(calls) > 0 {
		t.Errorf("the script ran docker on the laptop, not through UAT_SSH: %q\n%s", calls, r.describe())
	}
}

// wantNothingStoppedOrDropped fails when the script stopped, started or removed a
// container on the server, or sent a DROP DATABASE.
func wantNothingStoppedOrDropped(t *testing.T, r resetRun) {
	t.Helper()
	if changes := r.changes(); len(changes) > 0 {
		t.Errorf("the script changed the server: %q\n%s", changes, r.describe())
	}
}

// settingPatterns find the value SQL gives a Postgres setting, by SET or set_config.
func settingPatterns(name string) []*regexp.Regexp {
	q := regexp.QuoteMeta(name)
	return []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bSET\s+(?:SESSION\s+|LOCAL\s+)?` + q + `\s*(?:=|\bTO\b)\s*'((?:[^']|'')*)'`),
		regexp.MustCompile(`(?i)\bset_config\(\s*'` + q + `'\s*,\s*'((?:[^']|'')*)'`),
	}
}

// settingValue is the value sql gives the setting name, and whether it gives one.
func settingValue(sql, name string) (string, bool) {
	for _, re := range settingPatterns(name) {
		if m := re.FindStringSubmatch(sql); m != nil {
			return strings.ReplaceAll(m[1], "''", "'"), true
		}
	}
	return "", false
}

// setsAtAll reports whether sql sets the setting name, to any value.
func setsAtAll(sql, name string) bool {
	q := regexp.QuoteMeta(name)
	return regexp.MustCompile(`(?i)\bSET\s+(?:SESSION\s+|LOCAL\s+)?`+q+`\b`).MatchString(sql) ||
		regexp.MustCompile(`(?i)\bset_config\(\s*'`+q+`'`).MatchString(sql)
}

// targetsDatabase reports whether a psql call's docker arguments name db as its
// database.
func targetsDatabase(args, db string) bool {
	fields := strings.Fields(args)
	for i, field := range fields {
		switch {
		case (field == "-d" || field == "--dbname") && i+1 < len(fields) && fields[i+1] == db:
			return true
		case field == "-d"+db || field == "--dbname="+db:
			return true
		}
	}
	return false
}
