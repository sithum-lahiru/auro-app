package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serve starts a server that answers with status on 127.0.0.1 and returns the
// address it listens on, in the form ADDR takes.
func serve(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String()
}

func port(t *testing.T, addr string) string {
	t.Helper()
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHealthcheckPassesOn200(t *testing.T) {
	if err := healthcheck(serve(t, http.StatusOK)); err != nil {
		t.Fatal(err)
	}
}

func TestHealthcheckAcceptsTheImagesAddr(t *testing.T) {
	addr := ":" + port(t, serve(t, http.StatusOK))
	if err := healthcheck(addr); err != nil {
		t.Fatalf("ADDR %q: %v", addr, err)
	}
}

func TestHealthcheckFailsOnAnyOtherStatus(t *testing.T) {
	err := healthcheck(serve(t, http.StatusServiceUnavailable))
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("got %v, want an error naming 503", err)
	}
}

func TestHealthcheckFailsWhenNothingListens(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	if err := healthcheck(addr); err == nil {
		t.Fatal("got nil, want a connection error")
	}
}

func TestHealthcheckRefusesABadAddr(t *testing.T) {
	err := healthcheck("not-an-address")
	if err == nil || !strings.Contains(err.Error(), "not-an-address") {
		t.Fatalf("got %v, want an error naming the address", err)
	}
}

// An empty URL would make pgx fall back to its defaults and connect somewhere.
func TestMigrateRefusesAnEmptyURL(t *testing.T) {
	err := runMigrate("")
	if err == nil || !strings.Contains(err.Error(), "AURO_MIGRATE_DATABASE_URL") {
		t.Fatalf("got %v, want an error naming AURO_MIGRATE_DATABASE_URL", err)
	}
}
