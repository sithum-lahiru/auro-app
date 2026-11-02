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

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestServesBuiltFiles(t *testing.T) {
	rec := get(t, handler(build()), "/assets/app.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Errorf("assets are immutable, got Cache-Control %q", got)
	}
}

func TestRoutesFallBackToTheShell(t *testing.T) {
	for _, target := range []string{"/", "/approvals", "/decisions/abc?tab=log"} {
		rec := get(t, handler(build()), target)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="root"`) {
			t.Errorf("%s: got %d %q", target, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: the shell is never cached, got %q", target, got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("%s: got Referrer-Policy %q", target, got)
		}
	}
}

func TestNoBuildAnswersNotFound(t *testing.T) {
	rec := get(t, handler(fstest.MapFS{".gitkeep": {}}), "/")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestEmbeddedBuild(t *testing.T) {
	rec := get(t, Handler(), "/")
	want := http.StatusNotFound
	if _, err := fs.Stat(dist, "dist/index.html"); err == nil {
		want = http.StatusOK
	}
	if rec.Code != want {
		t.Fatalf("got %d, want %d (dist/index.html present: %v)", rec.Code, want, want == http.StatusOK)
	}
}
