//go:build acceptance

package llmroutes

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// variable is a value that is one ${NAME} and nothing else.
var variable = regexp.MustCompile(`^\$\{[A-Za-z_][A-Za-z0-9_]*\}$`)

// Requirement: Every hosted provider names its credential.
func TestEveryHostedProviderNamesItsCredential(t *testing.T) {
	t.Run("each keyed provider names its key", func(t *testing.T) {
		for _, file := range configFiles {
			for _, p := range providers(parseYAML(t, file)) {
				if kind := dig(p, "provider"); kind != "anthropic" && kind != "openAI" {
					continue
				}
				if key := dig(p, "params", "apiKey"); !variable.MatchString(text(key)) {
					t.Errorf("%s's provider %v sets params.apiKey %v, want a ${...} variable", file, dig(p, "name"), key)
				}
			}
		}

		shipped := parseYAML(t, shippedConfig)
		for _, entry := range append(providers(shipped), models(shipped)...) {
			for _, field := range []string{"baseUrl", "hostOverride", "pathOverride"} {
				if value := dig(entry, "params", field); value != nil {
					t.Errorf("%s's %v sets params.%s %v, want none", shippedConfig, dig(entry, "name"), field, value)
				}
			}
		}

		laptop := parseYAML(t, laptopConfig)
		for _, p := range providers(laptop) {
			ollama := dig(p, "provider") == "ollama"
			if sets := dig(p, "params", "baseUrl") != nil; sets != ollama {
				t.Errorf("%s's provider %v: sets params.baseUrl is %v, want %v, because only the Ollama provider sets it",
					laptopConfig, dig(p, "name"), sets, ollama)
			}
		}
		for _, m := range models(laptop) {
			if value := dig(m, "params", "baseUrl"); value != nil {
				t.Errorf("%s's %v sets params.baseUrl %v, want none, because only the Ollama provider sets it",
					laptopConfig, dig(m, "name"), value)
			}
		}
	})

	t.Run("the configured key goes upstream, and the caller's doesn't", func(t *testing.T) {
		s := newStub(t)
		caller := http.Header{"Authorization": {"Bearer " + callerToken}}
		var got []upstreamRequest
		for _, to := range []backend{toOpenAI, toAnthropic} {
			g := stubbedGateway(t, s, &to)
			what := "model-x on " + to.provider
			g.wantStatus(t, what, g.chat(t, sayHello("model-x"), caller), http.StatusOK)
			got = append(got, s.take(t, what))
		}

		openAI, anthropic := got[0], got[1]
		if auth := openAI.header.Get("Authorization"); auth != "Bearer "+openAIKey {
			t.Errorf("OpenAI's request carried Authorization %q, want the test's OpenAI key as a bearer token", auth)
		}
		if key := anthropic.header.Get("X-Api-Key"); key != anthropicKey {
			t.Errorf("Anthropic's request carried x-api-key %q, want the test's Anthropic key", key)
		}
		if auth := anthropic.header.Values("Authorization"); len(auth) != 0 {
			t.Errorf("Anthropic's request carried Authorization %q, want none", auth)
		}
		for i, req := range got {
			for name, values := range req.header {
				for _, value := range values {
					if strings.Contains(value, callerToken) {
						t.Errorf("request %d to the stub carried the caller's token in %s", i+1, name)
					}
				}
			}
		}
	})

	t.Run("a missing laptop value", func(t *testing.T) {
		for _, name := range laptopValueNames {
			run := compose(t, []string{name + "="},
				"--env-file", laptopEnvExample, "-f", laptopCompose, "config", "-q")
			if !run.failed {
				t.Errorf("want a non-zero exit with %s empty", name)
				continue
			}
			if !strings.Contains(run.stderr, name) {
				t.Errorf("want the error to name %s, got:\n%s", name, run.stderr)
			}
		}
	})
}
