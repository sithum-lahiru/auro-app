//go:build acceptance

package uatgateway

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testLabel marks every container these tests make, so one that a killed run leaves
// behind is found by docker ps -a --filter label=auro.acceptance=auro-122-uat-gateway.
const testLabel = "auro.acceptance=auro-122-uat-gateway"

// docker runs the docker CLI from the root with dockerEnv as its whole environment.
// The limit allows for a pull.
func docker(t *testing.T, args ...string) cmdRun {
	t.Helper()
	return run(t, repoRoot(t), dockerEnv(), "", 10*time.Minute, "docker", args...)
}

// mustDocker fails the test unless docker exits 0, and returns its stdout, trimmed.
func mustDocker(t *testing.T, args ...string) string {
	t.Helper()
	r := docker(t, args...)
	if r.failed() {
		t.Fatalf("docker %s failed:\n%s", strings.Join(args, " "), r.output())
	}
	return strings.TrimSpace(r.stdout)
}

// detached runs docker on a context of its own. Cleanups need it, because the test's
// context is done before they run, and so do reads that mustn't fail the test.
func detached(args ...string) cmdRun {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = dockerEnv()
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil {
		return cmdRun{code: -1, stderr: fmt.Sprint(err)}
	}
	return cmdRun{code: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

// pinnedGatewayImage is the agentgateway image deploy/compose/compose.yaml pins,
// pulled first if this machine lacks it, so that no start a scenario times includes
// a download.
func pinnedGatewayImage(t *testing.T) string {
	t.Helper()
	image := text(loadCompose(t, laptopEnv, laptopCompose).service(t, "agentgateway")["image"])
	if image == "" {
		t.Fatalf("%s's agentgateway service names no image", laptopCompose)
	}
	if docker(t, "image", "inspect", image).failed() {
		mustDocker(t, "pull", image)
	}
	return image
}

// container is one container this run made. It's removed when the test that made
// it ends.
type container struct {
	id   string
	what string // what it is, for failure messages
}

// newContainer runs docker create with the run's label and args.
func newContainer(t *testing.T, what string, args ...string) *container {
	t.Helper()
	out := mustDocker(t, append([]string{"create", "--label", testLabel}, args...)...)
	c := &container{id: strings.TrimSpace(out[strings.LastIndex(out, "\n")+1:]), what: what}
	t.Cleanup(func() { detached("rm", "--force", "--volumes", c.id) })
	return c
}

func (c *container) start(t *testing.T) {
	t.Helper()
	mustDocker(t, "start", c.id)
}

// copyIn copies a file from this machine into the container.
func (c *container) copyIn(t *testing.T, src, dst string) {
	t.Helper()
	mustDocker(t, "cp", src, c.id+":"+dst)
}

// state is the container's status, such as running or exited, and its exit code.
func (c *container) state(t *testing.T) (string, int) {
	t.Helper()
	out := mustDocker(t, "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}}", c.id)
	status, code, _ := strings.Cut(out, " ")
	n, err := strconv.Atoi(code)
	if err != nil {
		t.Fatalf("docker inspect printed %q, want a status and an exit code", out)
	}
	return status, n
}

// exitCode waits up to within for the container to stop, and returns its exit
// code. One still running then has started to serve, which fails the test.
func (c *container) exitCode(t *testing.T, within time.Duration) int {
	t.Helper()
	started := time.Now()
	for {
		if status, code := c.state(t); status == "exited" || status == "dead" {
			return code
		}
		if time.Since(started) > within {
			t.Fatalf("%s was still running after %s:\n%s", c.what, within, tail(c.logs()))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

// logs is everything the container has written, stdout and stderr together, with
// any terminal colour codes taken out.
func (c *container) logs() string {
	return ansi.ReplaceAllString(detached("logs", c.id).output(), "")
}

// writeEnvFile writes env as a file for docker's --env-file, which takes each value
// as written, and returns its path.
func writeEnvFile(t *testing.T, env map[string]string) string {
	t.Helper()
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(env)) {
		fmt.Fprintf(&b, "%s=%s\n", name, env[name])
	}
	path := t.TempDir() + string(os.PathSeparator) + "container.env"
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// keyServer is an issuer of the test's own: it serves one RSA key set where a
// container reaches this process, so a gateway that fetches it at start loads it.
type keyServer struct {
	issuer  string
	jwksURL string
}

func newKeyServer(t *testing.T) *keyServer {
	t.Helper()
	ln := hostListener(t)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("read the key server's port: %v", err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate an RSA key: %v", err)
	}
	k := &keyServer{issuer: "http://host.docker.internal:" + port + "/realms/auro"}
	k.jwksURL = k.issuer + "/protocol/openid-connect/certs"

	b64 := base64.RawURLEncoding
	set := map[string]any{"keys": []any{map[string]any{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": "northwind-" + randomHex(4),
		"n":   b64.EncodeToString(key.PublicKey.N.Bytes()),
		"e":   b64.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes()),
	}}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /realms/auro/protocol/openid-connect/certs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(set)
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return k
}

// hostListener listens where a container reaches this process as
// host.docker.internal, mapped to host-gateway. On Linux that is the default
// bridge's gateway address, which is one of this host's own. Docker Desktop instead
// forwards host.docker.internal to this machine's loopback, and the bridge's
// address isn't local there, so that listen fails and loopback is used.
func hostListener(t *testing.T) net.Listener {
	t.Helper()
	bridge := docker(t, "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{.Gateway}} {{end}}")
	if !bridge.failed() {
		for _, addr := range strings.Fields(bridge.stdout) {
			if ip := net.ParseIP(addr); ip == nil || ip.To4() == nil {
				continue
			}
			if ln, err := net.Listen("tcp", net.JoinHostPort(addr, "0")); err == nil {
				return ln
			}
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen where containers reach this process: %v", err)
	}
	return ln
}

// tail is the end of s, for failure messages.
func tail(s string) string {
	const keep = 4000
	if len(s) > keep {
		return "..." + s[len(s)-keep:]
	}
	return s
}
