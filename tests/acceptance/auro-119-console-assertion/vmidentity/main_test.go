//go:build acceptance

// Package vmidentity holds the locked acceptance tests of AURO-119 for the
// azure_vm source, written from the plan before any code exists (ADR-007,
// ADR-008). As design.md's test strategy says, they call azurevm.NewAt against a
// fake metadata service of their own: an httptest server on this machine that
// records every request and answers as the VM's metadata service does.
//
// The proxy rule can't be tested against that fake. It is on loopback, and Go
// never proxies loopback, so a client that honoured HTTP_PROXY would still pass.
// So TestMain points HTTP_PROXY and HTTPS_PROXY, in upper and lower case, at a
// recording proxy on loopback before any request, because Go reads them once per
// process. It also clears NO_PROXY and no_proxy, because a runner's value that
// matched 192.0.2.1 or * would let a client that honours them skip the proxy and
// pass for the wrong reason, and REQUEST_METHOD, under which Go ignores
// HTTP_PROXY. The no-proxy scenario then asks 192.0.2.1, in TEST-NET-1, which
// isn't loopback and answers nothing.
//
// The one Test is the requirement "The VM's identity gives the assertion" of
// specs/console-login/spec.md, and each subtest is one of its scenarios, by
// name. This package needs no database, Docker or binary, and nothing in it
// reaches beyond this machine.
package vmidentity

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"
)

// proxy is the recording proxy that every proxy variable names.
var proxy *recordingProxy

func TestMain(m *testing.M) {
	proxy = startRecordingProxy()
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		if err := os.Setenv(name, proxy.srv.URL); err != nil {
			fmt.Fprintln(os.Stderr, "set", name+":", err)
			os.Exit(1)
		}
	}
	for _, name := range []string{"NO_PROXY", "no_proxy", "REQUEST_METHOD"} {
		if err := os.Unsetenv(name); err != nil {
			fmt.Fprintln(os.Stderr, "unset", name+":", err)
			os.Exit(1)
		}
	}
	code := m.Run()
	proxy.srv.Close()
	os.Exit(code)
}

// recordingProxy records every request it receives, and answers one as a proxy
// that forwarded it to a metadata service would, so a client that used it would
// get a token back and fail the test for that too.
type recordingProxy struct {
	srv *httptest.Server

	mu   sync.Mutex
	seen []string
}

func startRecordingProxy() *recordingProxy {
	p := &recordingProxy{}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.seen = append(p.seen, r.Method+" "+r.Host+r.URL.Path)
		p.mu.Unlock()
		if r.Method == http.MethodConnect {
			http.Error(w, "northwind recording proxy", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"northwind-proxied-token","token_type":"Bearer"}`))
	}))
	return p
}

// requests is every request the proxy has received, as method, host and path.
func (p *recordingProxy) requests() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.seen)
}
