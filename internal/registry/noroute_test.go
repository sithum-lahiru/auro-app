package registry_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
)

// A second client on Auro's defaults alone, with no route of its own: the
// registry is the seed's, so the models' approvals come from it, and the rules
// are packs/ with one permit to invoke any model (cedar-evaluator, AURO-146).
func TestAClientWithNoRoute(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)

	// model-k is hosted in Canada and not approved for personal information;
	// model-u is approved for it and hosted in the US.
	src := mustReadRuleset(t, d, `
		INSERT INTO registry.resource (id, type, key, display_name, source, status, data_classes, residency, coverage,
		                               attributes, created_at, updated_at)
		VALUES ('a1460000-0000-4000-8000-000000000001', 'model', 'model-k', 'Model K', 'seeded', 'active', '{}', 'CA', '{}', '{}', now(), now()),
		       ('a1460000-0000-4000-8000-000000000002', 'model', 'model-u', 'Model U', 'seeded', 'active', '{}', 'US', '{}', '{}', now(), now());
		INSERT INTO registry.model_approval (id, resource_id, status, allowed_data_classes, effective_from)
		VALUES ('a1460000-0000-4000-8000-000000000011', 'a1460000-0000-4000-8000-000000000001', 'approved', '{internal,public}', now()),
		       ('a1460000-0000-4000-8000-000000000012', 'a1460000-0000-4000-8000-000000000002', 'approved', '{internal,public,pii}', now())`)

	defaults, _, err := repo.Load(os.DirFS(filepath.Join("..", "..", "packs")))
	if err != nil {
		t.Fatal(err)
	}
	src.Policies = append(defaults.PolicyRows(), policy.PolicyRow{Key: "client-models", Version: "0.1.0", Origin: "custom"})
	src.Rules = append(defaults.RuleRows(), policy.RuleRow{Key: "intake-agent-uses-models", Policy: "client-models", Version: "0.1.0",
		Source: `@id("intake-agent-uses-models")
@rule("The intake agent may call any model.")
permit (principal == agent::"intake-agent", action == Action::"invoke", resource is model);`})
	src.Scopes = defaults.ScopeRows()
	s, err := policy.Build(src)
	if err != nil {
		t.Fatal(err)
	}

	invoke := func(model string) policy.Decision {
		return s.Evaluate(policy.Call{EntryPoint: policy.EntryPointGateway, Actor: policy.Ref{Type: "agent", Key: "intake-agent"},
			Action: policy.Action("invoke"), Resource: policy.Ref{Type: "model", Key: model}, DataClasses: []policy.DataClass{"pii"}})
	}

	t.Run("a client with no route", func(t *testing.T) {
		got := invoke("model-k")
		if got.Result != policy.ResultDeny || got.ReasonCode != policy.ReasonForbidden ||
			got.Winning.Rule != "model-approval" || got.Winning.Policy != "approved-models" || len(got.Matched) != 1 {
			t.Errorf("got %s %s by %s in %s, matched %+v; want deny, forbidden, by model-approval in approved-models alone",
				got.Result, got.ReasonCode, got.Winning.Rule, got.Winning.Policy, got.Matched)
		}
		if !strings.HasPrefix(got.Reason, "Blocked by model-approval in approved-models: ") {
			t.Errorf("reason = %q", got.Reason)
		}
	})

	t.Run("a client with no route sends personal information abroad", func(t *testing.T) {
		got := invoke("model-u")
		if got.Result != policy.ResultDeny || got.ReasonCode != policy.ReasonForbidden ||
			got.Winning.Rule != "pii-stays-in-canada" || got.Winning.Policy != "approved-models" {
			t.Errorf("got %s %s by %s in %s; want deny, forbidden, by pii-stays-in-canada in approved-models",
				got.Result, got.ReasonCode, got.Winning.Rule, got.Winning.Policy)
		}
	})
}
