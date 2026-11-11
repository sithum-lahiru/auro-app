//go:build acceptance

package llmroutes

import (
	"bytes"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Requirement: The laptop's config is the shipped config with local targets.
func TestTheLaptopsConfigIsTheShippedConfigWithLocalTargets(t *testing.T) {
	t.Run("the two files agree", func(t *testing.T) {
		shipped := parseYAML(t, shippedConfig)
		laptop := parseYAML(t, laptopConfig)

		// Each laptop provider's kind, by name, read before the comparison takes
		// llm.providers away. The requirement's "the one local provider" is one.
		declared := providers(laptop)
		if len(declared) != 1 {
			t.Errorf("%s declares %d providers, want the one local provider", laptopConfig, len(declared))
		}
		kinds := map[string]any{}
		for _, p := range declared {
			kinds[text(dig(p, "name"))] = dig(p, "provider")
		}
		for _, m := range models(laptop) {
			ref := text(dig(m, "provider", "reference"))
			if kinds[ref] != "ollama" {
				t.Errorf("%s's %v references provider %q, whose provider is %v, want ollama",
					laptopConfig, dig(m, "name"), ref, kinds[ref])
			}
		}

		if policies, ok := laptop["frontendPolicies"].(map[string]any); ok {
			delete(policies, "tracing")
			if len(policies) == 0 {
				delete(laptop, "frontendPolicies")
			}
		}
		for _, doc := range []map[string]any{shipped, laptop} {
			llm, ok := doc["llm"].(map[string]any)
			if !ok {
				continue
			}
			delete(llm, "providers")
			for _, entry := range list(llm["models"]) {
				if m, ok := entry.(map[string]any); ok {
					delete(m, "provider")
					delete(m, "params")
				}
			}
		}
		if !reflect.DeepEqual(shipped, laptop) {
			t.Errorf("without the laptop's tracing, llm.providers and each model's provider and params, the files differ.\n%s:\n%s\n%s:\n%s",
				shippedConfig, asYAML(shipped), laptopConfig, asYAML(laptop))
		}
	})

	t.Run("the shipped file names no laptop host", func(t *testing.T) {
		data := readRepoFile(t, shippedConfig)
		for _, host := range []string{"ollama", "otel-collector"} {
			if bytes.Contains(data, []byte(host)) {
				t.Errorf("%s names %s", shippedConfig, host)
			}
		}
	})
}

// asYAML is v written as YAML, for failure messages.
func asYAML(v any) string {
	data, err := yaml.Marshal(v)
	if err != nil {
		return err.Error()
	}
	return string(data)
}
