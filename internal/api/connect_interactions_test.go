package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/authorizerclient"
	"github.com/Type-B-Digital/auro/internal/connect"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
)

// batch is one interaction from Copilot, for Maya's fictional Northwind id.
func batch(message, agentType string) string {
	return `{"interactions":[{"threadRef":"nw-thread-1","messageRef":"` + message + `","occurredAt":"2026-11-06T08:00:00Z",
		"agent":{"type":"` + agentType + `","issuer":"urn:auro:microsoft:copilot","subject":"microsoft-365-copilot"},
		"person":{"type":"person","issuer":"https://login.microsoftonline.com/northwind-tenant/v2.0","subject":"nw-oid-maya"},
		"items":[{"ref":"a1b2","resourceKey":"applicant-files","labelAtCheck":"nw-label-pi"}],"appClass":"word"}]}`
}

// Each outcome of an interactions batch reaches Connect as the contract and
// design.md's "Interactions" give it.
func TestConnectsInteractionsAreRecordedAndDecided(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	fake := &policytest.Fake{}
	f := newServingFixture(t, "http://localhost:8080", connectConfig(),
		&api.Server{Connect: connect.New(d.PoolAs(t, "auro_registry"), connectID(t, d)), Decider: fake})
	open := func(kind, account string) string {
		t.Helper()
		resp := f.send(nil, http.MethodPost, runsPath, asConnect(), `{"vendor":"microsoft","kind":"`+kind+`","accountRef":"`+account+`"}`)
		var run struct{ ID string }
		if resp.StatusCode != http.StatusCreated || json.NewDecoder(resp.Body).Decode(&run) != nil {
			t.Fatalf("opening a %s run answered %d", kind, resp.StatusCode)
		}
		return run.ID
	}
	put := func(run, body string) *http.Response {
		return f.send(nil, http.MethodPut, runsPath+"/"+run+"/interactions", asConnect(), body)
	}
	export := open("interaction_export", "nw-wire")

	t.Run("a batch is recorded and decided", func(t *testing.T) {
		resp := put(export, batch("nw-msg-1", "vendor_agent"))
		var got struct {
			Results []struct{ ThreadRef, MessageRef, InteractionID, Status, DecisionID string }
		}
		if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&got) != nil || len(got.Results) != 1 {
			t.Fatalf("answered %d with %+v, want 200 and one result", resp.StatusCode, got)
		}
		var stored string
		if err := d.Pool.QueryRow(t.Context(), `SELECT provisional_decision_id::text FROM connect.interaction WHERE id = $1`, got.Results[0].InteractionID).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if r := got.Results[0]; r.Status != "provisional" || r.MessageRef != "nw-msg-1" || r.DecisionID != stored {
			t.Errorf("the result is %+v, want provisional with the stored decision %s", r, stored)
		}
	})

	t.Run("a batch Decide would refuse names the index and the field, never the value", func(t *testing.T) {
		resp := put(export, batch("nw-msg-2", "person"))
		var p struct{ Type, Detail string }
		if resp.StatusCode != http.StatusBadRequest || json.NewDecoder(resp.Body).Decode(&p) != nil || p.Type != "invalid-request" ||
			!strings.HasPrefix(p.Detail, "Interaction 0: on_behalf_of") || strings.Contains(p.Detail, "nw-oid-maya") {
			t.Errorf("answered %d %+v, want 400 invalid-request naming interaction 0's on_behalf_of", resp.StatusCode, p)
		}
	})

	for _, c := range []struct {
		name   string
		err    error
		status int
		typ    string
	}{
		{"an Authorizer that's down is 503", fmt.Errorf("%w: the Authorizer answered Unavailable", authorizerclient.ErrUnavailable), http.StatusServiceUnavailable, "unavailable"},
		{"any other failure is 500", errors.New("authorizerclient: the Authorizer answered FailedPrecondition"), http.StatusInternalServerError, "internal"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake.Fail = func(policy.Request) error { return c.err }
			defer func() { fake.Fail = nil }()
			f.logs.Reset()
			if status, typ := problemType(t, put(export, batch("nw-msg-"+c.typ, "vendor_agent"))); status != c.status || typ != c.typ {
				t.Errorf("answered %d %q, want %d %q", status, typ, c.status, c.typ)
			}
			if logs := f.logs.String(); !strings.Contains(logs, "the Authorizer answered") || strings.Contains(logs, "nw-oid-maya") || strings.Contains(logs, "database") {
				t.Errorf("the log is %s, want the Authorizer's code, not the request, and no blame on the database", logs)
			}
		})
	}

	t.Run("a caller that stops waiting isn't logged as a failure", func(t *testing.T) {
		fake.Fail = func(policy.Request) error { return fmt.Errorf("authorizerclient: %w", context.Canceled) }
		defer func() { fake.Fail = nil }()
		f.logs.Reset()
		if status, _ := problemType(t, put(export, batch("nw-msg-cancelled", "vendor_agent"))); status != http.StatusServiceUnavailable || strings.Contains(f.logs.String(), "api.failed") {
			t.Errorf("answered %d and logged %s, want 503 and no api.failed line", status, f.logs.String())
		}
	})

	// With a Decider, the run's refusals come from Record, not before it.
	t.Run("a run that can't take interactions keeps its own answer", func(t *testing.T) {
		labels, asked := open("labels", "nw-wire"), len(fake.Requests())
		if status, typ := problemType(t, put(labels, batch("nw-msg-l", "vendor_agent"))); status != http.StatusConflict || typ != "wrong-kind" {
			t.Errorf("a labels run answered %d %q, want 409 wrong-kind", status, typ)
		}
		if resp := f.send(nil, http.MethodPost, runsPath+"/"+labels+"/fail", asConnect(), `{"code":"microsoft_throttled"}`); resp.StatusCode != http.StatusOK {
			t.Fatalf("failing the labels run answered %d", resp.StatusCode)
		}
		if status, typ := problemType(t, put(labels, batch("nw-msg-f", "vendor_agent"))); status != http.StatusConflict || typ != "run-not-running" {
			t.Errorf("a finished run answered %d %q, want 409 run-not-running", status, typ)
		}
		if status, typ := problemType(t, put("01900000-0000-7000-8000-000000000076", batch("nw-msg-u", "vendor_agent"))); status != http.StatusNotFound || typ != "not-found" {
			t.Errorf("an unknown run answered %d %q, want 404 not-found", status, typ)
		}
		if n := len(fake.Requests()) - asked; n != 0 {
			t.Errorf("Decide was asked %d times, want none", n)
		}
	})
}

// A retired Connect gets the same 401 as a refused token, from every operation,
// with the Authorizer set too.
func TestARetiredConnectIsRefusedLikeAWrongToken(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	fake := &policytest.Fake{}
	f := newServingFixture(t, "http://localhost:8080", connectConfig(),
		&api.Server{Connect: connect.New(d.PoolAs(t, "auro_registry"), connectID(t, d)), Decider: fake})
	resp := f.send(nil, http.MethodPost, runsPath, asConnect(), `{"vendor":"microsoft","kind":"interaction_export","accountRef":"nw-retire"}`)
	var run struct{ ID string }
	if resp.StatusCode != http.StatusCreated || json.NewDecoder(resp.Body).Decode(&run) != nil {
		t.Fatalf("opening a run answered %d", resp.StatusCode)
	}
	if _, err := d.Pool.Exec(t.Context(), `UPDATE registry.principal SET status = 'retired' WHERE key = 'connect'`); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ method, path, body string }{
		"open":         {http.MethodPost, runsPath, `{"vendor":"microsoft","kind":"audit","accountRef":"nw-retire"}`},
		"interactions": {http.MethodPut, runsPath + "/" + run.ID + "/interactions", batch("nw-msg-retired", "vendor_agent")},
		"succeed":      {http.MethodPost, runsPath + "/" + run.ID + "/succeed", `{"recordsRead":0}`},
	} {
		if status, typ := problemType(t, f.send(nil, c.method, c.path, asConnect(), c.body)); status != http.StatusUnauthorized || typ != "no-session" {
			t.Errorf("%s answered %d %q, want 401 no-session", name, status, typ)
		}
	}
	if n := len(fake.Requests()); n != 0 {
		t.Errorf("Decide was asked %d times, want none", n)
	}
}
