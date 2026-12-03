//go:build acceptance

package claudegateway

import (
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// model-gateway, as AURO-210 restates it. "the same request, four backends" and
// "Anthropic's request and reply are translated" keep AURO-7's text and locked
// tests, and "a listing is refused" keeps AURO-8's, so they aren't here.

// Requirement: A registered name reaches whichever backend the config names.
func TestARegisteredNameReachesWhicheverBackendTheConfigNames(t *testing.T) {
	t.Run("the shipped routes", func(t *testing.T) {
		st := newStack(t)
		calls := []struct{ model, target string }{
			{"model-x", modelXTarget},
			{"model-y", modelYTarget},
			{modelC, modelCTarget},
		}
		var want []string
		for _, call := range calls {
			what := "the Chat Completions body for " + call.model + " with a valid token"
			st.wantStatus(t, what, st.gateway.chat(t, sayHello(call.model), st.token(), nil), http.StatusOK)
			want = append(want, call.target)
		}

		got := st.stub.requests()
		if routes := describe(got); !slices.Equal(routes, want) {
			t.Errorf("the stub received, in order:\n %q\nwant:\n %q", routes, want)
		}
		var messages int
		for _, req := range got {
			if req.path != "/v1/messages" {
				continue
			}
			messages++
			// The value isn't printed: a key in a test log is a key leaked.
			if req.header.Get("X-Api-Key") != anthropicKey {
				t.Errorf("the stub received %s with an x-api-key that isn't the test's Anthropic key (%d characters)",
					req.route(), len(req.header.Get("X-Api-Key")))
			}
		}
		if messages == 0 {
			t.Errorf("the stub received nothing on /v1/messages, so model-c never reached Anthropic with the test's key")
		}
	})
}

// Requirement: Only registered names answer.
func TestOnlyRegisteredNamesAnswer(t *testing.T) {
	t.Run("the models are listed", func(t *testing.T) {
		for _, file := range configFiles {
			t.Run(filepath.Base(file), func(t *testing.T) {
				doc := parseYAML(t, file)

				var names []string
				for _, vm := range list(dig(doc, "llm", "virtualModels")) {
					names = append(names, text(dig(vm, "name")))
				}
				slices.Sort(names)
				if !slices.Equal(names, registeredKeys) {
					t.Errorf("%s's llm.virtualModels are named %q, want exactly %q", file, names, registeredKeys)
				}

				targets := list(dig(doc, "llm", "models"))
				if len(targets) == 0 {
					t.Errorf("%s has no llm.models", file)
				}
				for _, m := range targets {
					name := text(dig(m, "name"))
					if visibility := dig(m, "visibility"); visibility != "internal" {
						t.Errorf("%s's model %q has visibility %v, want internal", file, name, visibility)
					}
					key, ok := strings.CutPrefix(name, "target-")
					if !ok || !slices.Contains(registeredKeys, key) {
						t.Errorf("%s's model %q isn't named target- followed by one of %q", file, name, registeredKeys)
					}
				}
			})
		}
	})

	t.Run("an unknown model", func(t *testing.T) {
		st := newStack(t)
		// The second is model-x's own model at OpenAI, and the third Model C's own
		// model at Anthropic. Neither is a registered name.
		for _, name := range []string{"not-a-model", "gpt-4o-2024-11-20", claudeModel} {
			what := "a Chat Completions request whose model is " + name + ", with a valid token"
			st.wantRefusal(t, what, st.gateway.chat(t, sayHello(name), st.token(), nil), "unknown_resource")
		}
		st.stub.wantNone(t, "the three requests")
	})
}
