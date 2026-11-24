//go:build acceptance

package consolecontract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Requirement: The new shapes are JSON Schemas too.
func TestTheNewShapesAreJSONSchemasToo(t *testing.T) {
	t.Run("the JSON Schema files", func(t *testing.T) {
		dir := filepath.Join(root(t), "api", "jsonschema")
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("list api/jsonschema/: %v", err)
		}
		listed := map[string]bool{}
		for _, entry := range entries {
			if !entry.IsDir() {
				listed[entry.Name()] = true
			}
		}

		for _, file := range []string{
			"PolicySummary.json",
			"PolicySummaryPage.json",
			"PolicyDetail.json",
			"PolicyRule.json",
			"ApplyRef.json",
			"PolicyStatus.json",
			"PolicyOrigin.json",
			"Summary.json",
			"DecisionCounts.json",
			"AiInUse.json",
			"PolicyCounts.json",
			"Deployment.json",
		} {
			if !listed[file] {
				t.Errorf("api/jsonschema/ holds no %s", file)
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				t.Errorf("read api/jsonschema/%s: %v", file, err)
				continue
			}
			var schema map[string]any
			if err := json.Unmarshal(data, &schema); err != nil {
				t.Errorf("api/jsonschema/%s is not a JSON object: %v", file, err)
			}
		}
	})
}
