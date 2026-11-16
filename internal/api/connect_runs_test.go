package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/connect"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// connectID is Connect's principal, made as the registry makes it at start-up.
func connectID(t *testing.T, d *dbtest.DB) uuid.UUID {
	t.Helper()
	id, err := registry.EnsureConnect(t.Context(), d.Pool)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func asConnect() http.Header { return http.Header{"Authorization": {"Bearer " + connectToken}} }

// Each refusal from the connect area reaches Connect as its own Problem type.
func TestConnectsRunsAnswerWithTheirProblemTypes(t *testing.T) {
	d := dbtest.New(t)
	f := newServingFixture(t, "http://localhost:8080", connectConfig(), &api.Server{Connect: connect.New(d.PoolAs(t, "auro_registry"), connectID(t, d))})
	send := func(method, path, body string) *http.Response {
		return f.send(nil, method, path, asConnect(), body)
	}
	open := func(kind string) string {
		t.Helper()
		resp := send(http.MethodPost, runsPath, `{"vendor":"microsoft","kind":"`+kind+`","accountRef":"northwind-tenant"}`)
		var run struct{ ID string }
		if resp.StatusCode != http.StatusCreated || json.NewDecoder(resp.Body).Decode(&run) != nil {
			t.Fatalf("opening a %s run answered %d", kind, resp.StatusCode)
		}
		return run.ID
	}
	export := open("interaction_export")
	finished := open("labels")
	if resp := send(http.MethodPost, runsPath+"/"+finished+"/fail", `{"code":"microsoft_throttled"}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("failing the labels run answered %d", resp.StatusCode)
	}
	unknown := uuid.Must(uuid.NewV7()).String()
	labels := `{"labels":[{"externalId":"nw-label-pi"}]}`
	interactions := `{"interactions":[{"threadRef":"nw-thread","messageRef":"nw-msg","occurredAt":"2026-11-06T08:00:00Z",
		"agent":{"type":"agent","issuer":"urn:auro:microsoft:copilot","subject":"microsoft-365-copilot"},"items":[]}]}`

	for _, c := range []struct {
		name, method, path, body string
		status                   int
		typ                      string
	}{
		{"a second open", http.MethodPost, runsPath, `{"vendor":"microsoft","kind":"interaction_export","accountRef":"northwind-tenant"}`, http.StatusConflict, "run-in-progress"},
		{"labels on an export run", http.MethodPut, runsPath + "/" + export + "/labels", labels, http.StatusConflict, "wrong-kind"},
		{"interactions before Auro decides them", http.MethodPut, runsPath + "/" + export + "/interactions", interactions, http.StatusServiceUnavailable, "unavailable"},
		{"labels on a finished run", http.MethodPut, runsPath + "/" + finished + "/labels", labels, http.StatusConflict, "run-not-running"},
		{"interactions on a finished run", http.MethodPut, runsPath + "/" + finished + "/interactions", interactions, http.StatusConflict, "run-not-running"},
		{"succeed on a finished run", http.MethodPost, runsPath + "/" + finished + "/succeed", `{"recordsRead":0}`, http.StatusConflict, "run-not-running"},
		{"labels on an unknown run", http.MethodPut, runsPath + "/" + unknown + "/labels", labels, http.StatusNotFound, "not-found"},
		{"interactions on an unknown run", http.MethodPut, runsPath + "/" + unknown + "/interactions", interactions, http.StatusNotFound, "not-found"},
		{"succeed on an unknown run", http.MethodPost, runsPath + "/" + unknown + "/succeed", `{"recordsRead":0}`, http.StatusNotFound, "not-found"},
		{"fail on an unknown run", http.MethodPost, runsPath + "/" + unknown + "/fail", `{"code":"microsoft_throttled"}`, http.StatusNotFound, "not-found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if status, typ := problemType(t, send(c.method, c.path, c.body)); status != c.status || typ != c.typ {
				t.Errorf("answered %d %q, want %d %q", status, typ, c.status, c.typ)
			}
		})
	}
}

// A database that can't be reached is a 503, so Connect tries again, and the
// error is logged without the request.
func TestConnectsRunsAnswer503WithoutTheDatabase(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://auro_registry@127.0.0.1:1/auro?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	f := newServingFixture(t, "http://localhost:8080", connectConfig(), &api.Server{Connect: connect.New(pool, uuid.Nil)})

	status, typ := problemType(t, f.send(nil, http.MethodPost, runsPath, asConnect(), createBody))
	if status != http.StatusServiceUnavailable || typ != "unavailable" {
		t.Errorf("answered %d %q, want 503 unavailable", status, typ)
	}
	if logs := f.logs.String(); !strings.Contains(logs, `"msg":"api.failed"`) || strings.Contains(logs, "northwind-tenant") {
		t.Errorf("the log is %s, want one api.failed line without the request's values", logs)
	}
}

// A database that refuses the statement for a lasting reason, here a role with no
// grant on connect's tables, is a 500 and not an outage, since retrying won't fix
// it. The error is logged without the request.
func TestConnectsRunsAnswer500WhenTheDatabaseRefuses(t *testing.T) {
	d := dbtest.New(t)
	f := newServingFixture(t, "http://localhost:8080", connectConfig(), &api.Server{Connect: connect.New(d.PoolAs(t, "auro_authorizer"), connectID(t, d))})

	status, typ := problemType(t, f.send(nil, http.MethodPost, runsPath, asConnect(), createBody))
	if status != http.StatusInternalServerError || typ != "internal" {
		t.Errorf("answered %d %q, want 500 internal", status, typ)
	}
	if logs := f.logs.String(); !strings.Contains(logs, `"msg":"api.failed"`) || strings.Contains(logs, "northwind-tenant") {
		t.Errorf("the log is %s, want one api.failed line without the request's values", logs)
	}
}
