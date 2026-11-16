//go:build acceptance

package demoenvironment

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The reset as design.md gives it: scripts/uat-reset.sh <ssh-host>
// <postgres-container> <compose-project>, run from the repository on a laptop, with
// every remote command through UAT_SSH, every SQL on standard input, the answer to
// its prompt typed on standard input, and the demo tenant's values in
// ~/.config/auro/uat-seed.env.
const (
	resetScript   = "scripts/uat-reset.sh"
	postgresImage = "postgres:16"
	sshHost       = "northwind-uat-vm"
)

const (
	// refusalLimit is how long a reset that refuses may take.
	refusalLimit = time.Minute
	// stubLimit bounds a run the guard lets through. Past the drop and the
	// bootstrap, the stub can't run migrate or report a service healthy, so the
	// script may wait for them until the test stops it.
	stubLimit = time.Minute
)

// The demo tenant's values for the values file. Each is fictional, and each is
// distinct, so a leak can be found by its text.
const (
	tenantID  = "00000000-0000-4000-8000-00000000a0e1"
	mayaOID   = "00000000-0000-4000-8000-00000000b0e1"
	jordanOID = "00000000-0000-4000-8000-00000000b0e2"
	priyaOID  = "00000000-0000-4000-8000-00000000b0e3"
	labelID   = "00000000-0000-4000-8000-00000000c0e1"
)

// tenantValues are the tenant ID and the object IDs, which the "no tenant value
// in sight" scenario covers.
var tenantValues = []string{tenantID, mayaOID, jordanOID, priyaOID}

const existsAuro = "SELECT EXISTS (SELECT FROM pg_database WHERE datname = 'auro');"

// seedValues is the values file with the four settings design.md names. The
// formats of AURO-76's three are AURO-76's; the reset passes them on unread.
func seedValues() string {
	return strings.Join([]string{
		"AURO_SEED_ISSUER=https://login.microsoftonline.com/" + tenantID + "/v2.0",
		"AURO_SEED_MICROSOFT_TENANT=" + tenantID,
		"AURO_SEED_MICROSOFT_PEOPLE=maya.chen=" + mayaOID + ",jordan.blake=" + jordanOID + ",priya.nair=" + priyaOID,
		"AURO_SEED_MICROSOFT_LABELS=northwind-confidential=" + labelID,
	}, "\n") + "\n"
}

var valuesFile = filepath.Join(".config", "auro", "uat-seed.env")

// operatorHome is a laptop's home directory, holding the values file with mode.
func operatorHome(t *testing.T, mode os.FileMode) string {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, valuesFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("make the values file's folder: %v", err)
	}
	if err := os.WriteFile(path, []byte(seedValues()), 0o600); err != nil {
		t.Fatalf("write the values file: %v", err)
	}
	if err := os.Chmod(path, mode); err != nil {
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
// as task 1.8 leaves it: the bootstrap's roles and both logins, and, as the test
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
		"-e", "POSTGRES_USER=postgres",
		"-e", "POSTGRES_PASSWORD="+randomHex(16),
		"-e", "PGUSER=postgres",
		postgresImage)
	if r.failed() {
		t.Fatalf("start %s: %s", postgresImage, r.output())
	}
	t.Cleanup(func() {
		// t.Context is done by the time this runs, so it can't go through run.
		_ = exec.Command("docker", "rm", "-f", "-v", s.container).Run()
	})
	s.waitReady(t)

	s.psql(t, "postgres", "CREATE DATABASE auro;")
	s.psql(t, "auro", readRepoFile(t, "internal/db/bootstrap.sql"))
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

// resetStub stands in for the VM.
//
// UAT_SSH is a script that, like sshd, runs its command line with bash in a clean
// environment and passes standard input on. On that side, docker is a script that
// runs an exec into the Postgres container for real, and records every other call
// without doing it. On the laptop's side, docker records the call and fails,
// because the reset reaches docker only through UAT_SSH.
type resetStub struct {
	ssh       string // the UAT_SSH command
	bin       string // holds the fake docker, first on every PATH
	sshLog    string
	dockerLog string
	postgres  string // the <postgres-container> argument
	project   string // the <compose-project> argument
}

func newResetStub(t *testing.T, server *uatServer) *resetStub {
	t.Helper()
	dir := t.TempDir()
	s := &resetStub{
		ssh:       filepath.Join(dir, "uat-ssh"),
		bin:       filepath.Join(dir, "bin"),
		sshLog:    filepath.Join(dir, "ssh.log"),
		dockerLog: filepath.Join(dir, "docker.log"),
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
		shellQuote(s.dockerLog), shellQuote(s.postgres), strings.Join(realEnv, " "), shellQuote(realDocker)))
	writeScript(t, s.ssh, fmt.Sprintf(fakeSSH,
		shellQuote(s.sshLog), shellQuote(s.bin+string(os.PathListSeparator)+os.Getenv("PATH")), shellQuote(bash)))
	return s
}

const fakeDocker = `#!/bin/sh
# AURO-62's reset tests: docker, on the stub VM and on the laptop.
log=%[1]s
if [ "${UAT_STUB_REMOTE:-}" != 1 ]; then
	printf 'local\t%%s\n' "$*" >>"$log"
	echo "reset test stub: docker ran on the laptop, not through UAT_SSH" >&2
	exit 1
fi
verb=${1:-}
if [ "$verb" = container ]; then verb=${2:-}; fi
if [ "$verb" = exec ]; then
	for arg in "$@"; do
		if [ "$arg" = %[2]s ]; then
			printf 'postgres\t%%s\n' "$*" >>"$log"
			exec env -i %[3]s %[4]s "$@"
		fi
	done
fi
printf 'remote\t%%s\n' "$*" >>"$log"
exit 0
`

const fakeSSH = `#!/bin/sh
# AURO-62's reset tests: UAT_SSH in place of ssh -T <ssh-host>.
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

// resetRun is what one run of the reset did.
type resetRun struct {
	code    int  // the exit code, or -1 when the test stopped the script
	stopped bool // the test stopped it at its time limit
	stdout  string
	stderr  string
	ssh     string // each UAT_SSH command line, one per line
	docker  string // each docker call, after its kind and a tab
}

// run runs the reset from the repository with only what a laptop's shell would
// give it, and answer typed at its prompt. It stops the script, and everything the
// script started, at limit.
func (s *resetStub) run(t *testing.T, home, answer string, limit time.Duration) resetRun {
	t.Helper()
	root := repoRoot(t)
	cmd := exec.Command(filepath.Join(root, filepath.FromSlash(resetScript)), sshHost, s.postgres, s.project)
	cmd.Dir = root
	cmd.Env = []string{
		"PATH=" + s.bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"TMPDIR=" + t.TempDir(),
		"UAT_SSH=" + s.ssh,
	}
	cmd.Stdin = strings.NewReader(answer + "\n")
	var stdout, stderr lockedBuffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", resetScript, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	out := resetRun{}
	var err error
	select {
	case err = <-done:
	case <-time.After(limit):
		out.stopped = true
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		err = <-done
	}
	if cmd.ProcessState == nil {
		t.Fatalf("wait for %s: %v", resetScript, err)
	}
	out.code = cmd.ProcessState.ExitCode()
	out.stdout, out.stderr = stdout.String(), stderr.String()
	out.ssh = readIfThere(t, s.sshLog)
	out.docker = readIfThere(t, s.dockerLog)
	return out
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

func (r resetRun) output() string { return r.stdout + r.stderr }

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

func (r resetRun) describe() string {
	return fmt.Sprintf("exit %d, stopped by the test: %v\n--- output\n%s\n--- UAT_SSH command lines\n%s\n--- docker calls\n%s",
		r.code, r.stopped, r.output(), r.ssh, r.docker)
}

// wantDockerOnlyThroughSSH fails when the script ran docker on the laptop.
func wantDockerOnlyThroughSSH(t *testing.T, r resetRun) {
	t.Helper()
	if calls := r.calls("local"); len(calls) > 0 {
		t.Errorf("the script ran docker on the laptop, not through UAT_SSH: %q\n%s", calls, r.describe())
	}
}

// wantNoServerCall fails when the script made any docker call on the server other
// than an exec into the Postgres container: design.md's "record no call".
func wantNoServerCall(t *testing.T, r resetRun) {
	t.Helper()
	if calls := r.calls("remote"); len(calls) > 0 {
		t.Errorf("the script made docker calls on the server: %q\n%s", calls, r.describe())
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}
