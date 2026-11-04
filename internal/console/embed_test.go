package console

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func build() fstest.MapFS {
	return fstest.MapFS{
		"index.html":     {Data: []byte("<!doctype html><div id=\"root\"></div>")},
		"assets/app.js":  {Data: []byte("console.log(1)")},
		"assets/app.css": {Data: []byte("body{}")},
	}
}

// open is the gate a registry with no sessions passes.
func open(h http.Handler) http.Handler { return h }

// closed is a gate that sends everyone away, as a gate does without a session.
func closed(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/auth/login", http.StatusFound)
	})
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, h, http.MethodGet, target)
}

func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestServesBuiltFiles(t *testing.T) {
	rec := get(t, handler(build(), open), "/assets/app.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("assets are immutable, got Cache-Control %q", got)
	}
}

func TestRoutesFallBackToTheShell(t *testing.T) {
	for _, target := range []string{"/", "/approvals", "/decisions/abc?tab=log"} {
		rec := get(t, handler(build(), open), target)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="root"`) {
			t.Errorf("%s: got %d %q", target, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: the shell is never cached, got %q", target, got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("%s: got Referrer-Policy %q", target, got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: got X-Frame-Options %q", target, got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Errorf("%s: got Content-Security-Policy %q", target, got)
		}
	}
}

func TestTheGateGuardsOnlyTheShell(t *testing.T) {
	h := handler(build(), closed)
	for _, target := range []string{"/", "/approvals", "/decisions/abc?tab=log"} {
		if rec := get(t, h, target); rec.Code != http.StatusFound {
			t.Errorf("%s: got %d, want the gate's 302", target, rec.Code)
		}
	}
	if rec := get(t, h, "/assets/app.js"); rec.Code != http.StatusOK {
		t.Errorf("a built file: got %d, want 200 past a closed gate", rec.Code)
	}
	if rec := get(t, h, "/assets/missing.js"); rec.Code != http.StatusNotFound {
		t.Errorf("a missing asset: got %d, want 404 past a closed gate", rec.Code)
	}
}

func TestAMissingAssetIsNotTheShell(t *testing.T) {
	rec := get(t, handler(build(), open), "/assets/missing.js")
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), `id="root"`) {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestOnlyGetAndHead(t *testing.T) {
	h := handler(build(), open)
	if rec := do(t, h, http.MethodHead, "/decisions"); rec.Code != http.StatusOK {
		t.Errorf("HEAD: got %d", rec.Code)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		rec := do(t, h, method, "/decisions")
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("%s: got %d, Allow %q", method, rec.Code, rec.Header().Get("Allow"))
		}
	}
}

func TestNoBuildAnswersNotFound(t *testing.T) {
	rec := get(t, handler(fstest.MapFS{".gitkeep": {}}, open), "/")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestEmbeddedBuild(t *testing.T) {
	rec := get(t, Handler(open), "/")
	want := http.StatusNotFound
	if _, err := fs.Stat(dist, "dist/index.html"); err == nil {
		want = http.StatusOK
	}
	if rec.Code != want {
		t.Fatalf("got %d, want %d (dist/index.html present: %v)", rec.Code, want, want == http.StatusOK)
	}
}
