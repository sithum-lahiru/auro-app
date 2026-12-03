//go:build acceptance

package claudegateway

import (
	"net/http"
	"regexp"
	"slices"
	"testing"
)

// gateway-decisions, as AURO-210 restates it. "a call is moved" keeps AURO-8's text
// and locked test, so it isn't here.

// Requirement: The Authorizer's route picks the model.
func TestTheAuthorizersRoutePicksTheModel(t *testing.T) {
	t.Run("the routes", func(t *testing.T) {
		for _, file := range configFiles {
			wantTheRoutes(t, file, parseYAML(t, file))
		}
	})

	st := newStack(t)

	t.Run("a call to Model C is moved", func(t *testing.T) {
		st.stub.reset()
		before := st.lastSeq(t)
		what := "the Chat Completions request for model-c with a valid token and x-auro-data-classes: pii"
		resp := st.gateway.chat(t, sayHello(modelC), st.token(), http.Header{"X-Auro-Data-Classes": {"pii"}})
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		if got := describe(st.stub.requests()); !slices.Equal(got, []string{modelYTarget}) {
			t.Errorf("for %s the stub received %q, want it once on %q and nothing on /v1/messages", what, got, modelYTarget)
		}

		rows := st.waitForDecisions(t, before)
		if len(rows) != 1 {
			t.Fatalf("within 5 s decisions.decision gained %d rows for %s, want one: %+v", len(rows), what, rows)
		}
		if want := resourceID(t, st.db, modelC); rows[0].resourceID != want {
			t.Errorf("the row's resource_id is %q, want %s, the resource keyed model-c", rows[0].resourceID, want)
		}
		if want := resourceID(t, st.db, "model-y"); rows[0].routedToID != want {
			t.Errorf("the row's routed_to_id is %q, want %s, the resource keyed model-y", rows[0].routedToID, want)
		}
	})

	t.Run("Model C is allowed", func(t *testing.T) {
		st.stub.reset()
		before := st.lastSeq(t)
		what := "the Chat Completions request for model-c with a valid token and no x-auro-data-classes"
		resp := st.gateway.chat(t, sayHello(modelC), st.token(), nil)
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		got := st.stub.requests()
		var paths []string
		for _, req := range got {
			paths = append(paths, req.path)
		}
		if !slices.Equal(paths, []string{"/v1/messages"}) {
			t.Errorf("for %s the stub received %q, want it once on /v1/messages", what, describe(got))
		}

		rows := st.waitForDecisions(t, before)
		if len(rows) != 1 {
			t.Fatalf("within 5 s decisions.decision gained %d rows for %s, want one: %+v", len(rows), what, rows)
		}
		if rows[0].result != "allow" {
			t.Errorf("the row's result is %q, want allow", rows[0].result)
		}
		if want := resourceID(t, st.db, modelC); rows[0].resourceID != want {
			t.Errorf("the row's resource_id is %q, want %s, the resource keyed model-c", rows[0].resourceID, want)
		}
		if rows[0].routedToID != "" {
			t.Errorf("the row's routed_to_id is %s, want null", rows[0].routedToID)
		}
	})

	t.Run("a target by name", func(t *testing.T) {
		for _, name := range []string{"target-model-x", "target-model-c"} {
			st.stub.reset()
			what := "a request for " + name + " with a valid token"
			st.wantRefusal(t, what, st.gateway.chat(t, sayHello(name), st.token(), nil), "unknown_resource")
			st.stub.wantNone(t, what)
		}
	})
}

// wantTheRoutes wants llm.virtualModels to be exactly the registered keys, each with
// one conditional target per registered key, three in all, every target with a when
// on extauthz.route that sends that key to target-<key> under llm.models, and every
// model under llm.models internal.
func wantTheRoutes(t *testing.T, file string, doc map[string]any) {
	t.Helper()
	declared := map[string]bool{}
	targets := list(dig(doc, "llm", "models"))
	if len(targets) == 0 {
		t.Errorf("%s has no llm.models", file)
	}
	for _, m := range targets {
		name := text(dig(m, "name"))
		declared[name] = true
		if visibility := dig(m, "visibility"); visibility != "internal" {
			t.Errorf("%s's model %s has visibility %v, want internal", file, name, visibility)
		}
	}

	var names []string
	for _, vm := range list(dig(doc, "llm", "virtualModels")) {
		name := text(dig(vm, "name"))
		names = append(names, name)
		conditional := list(dig(vm, "routing", "conditional", "targets"))
		if len(conditional) != len(registeredKeys) {
			t.Errorf("%s's virtual model %s has %d conditional targets, want one per registered key, %d",
				file, name, len(conditional), len(registeredKeys))
		}
		var routes []string
		for i, target := range conditional {
			when := text(dig(target, "when"))
			key, ok := routeKey(when)
			if !ok {
				t.Errorf("%s's virtual model %s has target %d with when %q, want extauthz.route == \"<registry key>\"",
					file, name, i, when)
				continue
			}
			routes = append(routes, key)
			model := text(dig(target, "model"))
			if model != "target-"+key {
				t.Errorf("%s's virtual model %s sends route %s to %q, want target-%s", file, name, key, model, key)
			}
			if !declared[model] {
				t.Errorf("%s's virtual model %s sends route %s to %q, which isn't under llm.models", file, name, key, model)
			}
		}
		slices.Sort(routes)
		if !slices.Equal(routes, registeredKeys) {
			t.Errorf("%s's virtual model %s routes on %q, want one conditional target per registered key, %q",
				file, name, routes, registeredKeys)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, registeredKeys) {
		t.Errorf("%s's llm.virtualModels are %q, want exactly %q", file, names, registeredKeys)
	}
}

// routeWhen is a target's when that matches extauthz.route against one key, in
// either kind of quotes, with any spacing.
var routeWhen = regexp.MustCompile(`^\s*extauthz\.route\s*==\s*(?:"([^"]+)"|'([^']+)')\s*$`)

// routeKey is the registry key a target's when matches extauthz.route against.
func routeKey(when string) (string, bool) {
	m := routeWhen.FindStringSubmatch(when)
	if m == nil {
		return "", false
	}
	if m[1] != "" {
		return m[1], true
	}
	return m[2], true
}
