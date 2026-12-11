package packs_test

import (
	"os"
	"reflect"
	"testing"

	"github.com/cedar-policy/cedar-go"
	"github.com/cedar-policy/cedar-go/types"
	xast "github.com/cedar-policy/cedar-go/x/exp/ast"
	"github.com/cedar-policy/cedar-go/x/exp/schema"
	"github.com/cedar-policy/cedar-go/x/exp/schema/validate"

	"github.com/Type-B-Digital/auro/internal/policy/repo"
	"github.com/Type-B-Digital/auro/packs"
)

// validator parses and resolves packs.Schema, failing the test if either step
// fails.
func validator(t *testing.T) *validate.Validator {
	t.Helper()
	var s schema.Schema
	if err := s.UnmarshalCedar(packs.Schema); err != nil {
		t.Fatalf("parse packs.Schema: %v", err)
	}
	resolved, err := s.Resolve()
	if err != nil {
		t.Fatalf("resolve packs.Schema: %v", err)
	}
	return validate.New(resolved)
}

// policies parses Cedar source into its policies, by @id.
func policies(t *testing.T, src string) map[string]*cedar.Policy {
	t.Helper()
	list, err := cedar.NewPolicyListFromBytes("test.cedar", []byte(src))
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	byID := map[string]*cedar.Policy{}
	for _, p := range list {
		byID[string(p.Annotations()["id"])] = p
	}
	return byID
}

func checkPolicy(v *validate.Validator, id string, p *cedar.Policy) error {
	return v.Policy(id, (*xast.Policy)(p.AST()))
}

// classes is a set of data_class entities.
func classes(ids ...string) types.Set {
	vs := make([]types.Value, len(ids))
	for i, id := range ids {
		vs[i] = types.NewEntityUID("data_class", types.String(id))
	}
	return types.NewSet(vs...)
}

func TestTheSchemaGuardsEveryPack(t *testing.T) {
	t.Run("it loads", func(t *testing.T) {
		validator(t)
	})

	t.Run("the demo's rules validate", func(t *testing.T) {
		v := validator(t)
		src := `
@id("case-writes-need-approval") @rule("Writes to the case system need a Finance lead's approval.") @outcome("pending") @approvers("finance-leads") @expires("1d")
forbid (principal, action == Action::"write", resource == system::"case-system") unless { context.approved };

@id("pii-to-approved-model") @rule("Personal information goes to a model approved for it.") @outcome("route") @route_to("model-y")
forbid (principal, action == Action::"invoke", resource is model)
when { context.data_classes.contains(data_class::"pii") && !resource.allowed_data_classes.contains(data_class::"pii") };

@id("no-pii-export-by-vendor-agents") @rule("A vendor agent may not send personal information outside the agency.")
forbid (principal is vendor_agent, action == Action::"export", resource is data_source)
when { context.data_classes.contains(data_class::"pii") };

@id("finance-reads") @rule("Finance leads may read data sources.")
permit (principal in group::"finance-leads", action == Action::"read", resource is data_source);

@id("agents-need-owners") @rule("Every agent has an accountable owner.")
forbid (principal is agent, action, resource) unless { principal has owner };

@id("vendor-agents-act-for-a-person") @rule("A vendor agent acts only for a person.")
forbid (principal is vendor_agent, action, resource) unless { context.delegated };
`
		ps := policies(t, src)
		if len(ps) != 6 {
			t.Fatalf("parsed %d policies, want 6", len(ps))
		}
		for id, p := range ps {
			if err := checkPolicy(v, id, p); err != nil {
				t.Errorf("%s: %v, want it to validate", id, err)
			}
		}
	})

	t.Run("a rule the schema refuses", func(t *testing.T) {
		v := validator(t)
		ps := policies(t, `
@id("x") permit (principal, action == Action::"invoke", resource is data_source);
@id("y") forbid (principal, action, resource is model) when { resource.hosted_in == "CA" };
@id("z") forbid (principal, action == Action::"export", resource is data_source) when { context.data_classes.contains("pii") };
`)
		if len(ps) != 3 {
			t.Fatalf("parsed %d policies, want 3", len(ps))
		}
		for id, p := range ps {
			if err := checkPolicy(v, id, p); err == nil {
				t.Errorf("%s validates, want it refused", id)
			}
		}
	})

	t.Run("entities with and without their facts", func(t *testing.T) {
		v := validator(t)
		model := types.Entity{
			UID: types.NewEntityUID("model", "model-x"),
			Attributes: types.NewRecord(types.RecordMap{
				"data_classes": classes(), "residency": types.String("US"), "coverage": types.NewSet(),
				"approval": types.String("approved"), "allowed_data_classes": classes("internal", "public"),
			}),
		}
		source := func(attrs types.RecordMap) types.Entity {
			return types.Entity{
				UID:        types.NewEntityUID("data_source", "applicant-files"),
				Parents:    types.NewEntityUIDSet(types.NewEntityUID("system", "case-system")),
				Attributes: types.NewRecord(attrs),
			}
		}
		withFacts := source(types.RecordMap{
			"data_classes": classes("pii"), "residency": types.String("CA"), "coverage": types.NewSet(), "purposes": types.NewSet(),
		})
		if err := v.Entities(types.EntityMap{model.UID: model, withFacts.UID: withFacts}); err != nil {
			t.Errorf("model-x and applicant-files: %v, want them to validate", err)
		}

		for name, bad := range map[string]types.Entity{
			"without data_classes": source(types.RecordMap{
				"residency": types.String("CA"), "coverage": types.NewSet(), "purposes": types.NewSet(),
			}),
			"with data_classes as strings": source(types.RecordMap{
				"data_classes": types.NewSet(types.String("pii")), "residency": types.String("CA"),
				"coverage": types.NewSet(), "purposes": types.NewSet(),
			}),
		} {
			if err := v.Entities(types.EntityMap{bad.UID: bad}); err == nil {
				t.Errorf("applicant-files %s validates, want it refused", name)
			}
		}
	})

	// When a cedar-go upgrade fails this, cedar-go checks enum members itself,
	// and the loader's own member check can go.
	t.Run("cedar-go doesn't check enum members", func(t *testing.T) {
		v := validator(t)
		ps := policies(t, `@id("t") forbid (principal is vendor_agent, action == Action::"export", resource is data_source) when { context.data_classes.contains(data_class::"pi") };`)
		if len(ps) != 1 {
			t.Fatalf("parsed %d policies, want 1", len(ps))
		}
		for id, p := range ps {
			if err := checkPolicy(v, id, p); err != nil {
				t.Errorf("%s: %v, want it to validate, as cedar-go v1.9.0 doesn't check members", id, err)
			}
		}
	})

	t.Run("a request's context", func(t *testing.T) {
		v := validator(t)
		request := func(context types.RecordMap) types.Request {
			return types.Request{
				Principal: types.NewEntityUID("agent", "intake-agent"),
				Action:    types.NewEntityUID("Action", "invoke"),
				Resource:  types.NewEntityUID("model", "model-x"),
				Context:   types.NewRecord(context),
			}
		}
		context := func(dataClasses types.Set) types.RecordMap {
			return types.RecordMap{
				"identification": types.String("signed"), "purpose": types.String(""),
				"approved": types.False, "delegated": types.False, "data_classes": dataClasses,
			}
		}
		if err := v.Request(request(context(classes("pii")))); err != nil {
			t.Errorf("with data classes as entities: %v, want it to validate", err)
		}
		if err := v.Request(request(context(types.NewSet(types.String("pii"))))); err == nil {
			t.Error("with data classes as strings validates, want it refused")
		}
		// Nothing checks this at runtime, so Evaluate must always set it.
		noDelegated := context(classes("pii"))
		delete(noDelegated, "delegated")
		if err := v.Request(request(noDelegated)); err == nil {
			t.Error("without delegated validates, want it refused")
		}
	})
}

func TestRepo(t *testing.T) {
	embedded, warnings, err := repo.Load(packs.Repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings %q, want none from Auro's defaults", warnings)
	}
	disk, _, err := repo.Load(os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(embedded, disk) {
		t.Errorf("packs.Repo loads differently from packs/ on disk:\n embedded %+v\n disk %+v", embedded, disk)
	}
	if len(embedded.Policies) != 2 || len(embedded.Rules) != 6 {
		t.Errorf("%d policies and %d rules, want Auro's 2 and 6", len(embedded.Policies), len(embedded.Rules))
	}
}
