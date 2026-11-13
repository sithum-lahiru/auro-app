package registry_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cedar-policy/cedar-go"
	xast "github.com/cedar-policy/cedar-go/x/exp/ast"
	"github.com/jackc/pgx/v5"
	"go.yaml.in/yaml/v3"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// seedRule is one registry.rule as its pack file and the seed both say it.
type seedRule struct {
	Policy, PolicyOrigin string // registry.policy's key and origin
	Position             int
	Key, Origin          string
	Action, Effect       string // the scope's one action, or ""
	Description          string
	Condition            string
}

// packFiles are the packs as files, in policy key order, relative to the
// repository root.
var packFiles = []struct{ policy, origin, file string }{
	{"approved-models", "auro_default", "packs/approved-models/approved-models.cedar"},
	{"northwind-access", "custom", "demo/northwind/northwind-access.cedar"},
	{"privacy-act-starter", "auro_default", "packs/privacy-act-starter/privacy-act-starter.cedar"},
}

// packRules reads each pack file as the seed should copy it: one rule per
// policy, its condition the policy's text from its first annotation to the next
// policy, less the comment lines before that one.
func packRules(t *testing.T) []seedRule {
	t.Helper()
	var rules []seedRule
	for _, f := range packFiles {
		src, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(f.file)))
		if err != nil {
			t.Fatal(err)
		}
		list, err := cedar.NewPolicyListFromBytes(f.file, src)
		if err != nil {
			t.Fatalf("%s: %v", f.file, err)
		}
		for i, p := range list {
			end := len(src)
			if i+1 < len(list) {
				end = list[i+1].Position().Offset
			}
			lines := strings.Split(strings.TrimSpace(string(src[p.Position().Offset:end])), "\n")
			for strings.HasPrefix(lines[len(lines)-1], "//") || strings.TrimSpace(lines[len(lines)-1]) == "" {
				lines = lines[:len(lines)-1]
			}
			a := p.Annotations()
			effect := "deny"
			switch {
			case p.Effect() == cedar.Permit:
				effect = "allow"
			case a["outcome"] == "pending":
				effect = "require_approval"
			case a["outcome"] == "route":
				effect = "route"
			}
			action := ""
			if scope, ok := (*xast.Policy)(p.AST()).Action.(xast.ScopeTypeEq); ok {
				action = string(scope.Entity.ID)
			}
			rules = append(rules, seedRule{
				Policy: f.policy, PolicyOrigin: f.origin, Position: i + 1, Key: string(a["id"]), Origin: f.origin,
				Action: action, Effect: effect, Description: string(a["rule"]), Condition: strings.Join(lines, "\n"),
			})
		}
	}
	return rules
}

// northwindCase is a PolicyCase from demo/northwind/cases.yaml.
type northwindCase struct {
	Name        string   `yaml:"name"`
	EntryPoint  string   `yaml:"entry_point"`
	Principal   string   `yaml:"principal"`
	OnBehalfOf  string   `yaml:"on_behalf_of"`
	Action      string   `yaml:"action"`
	Resource    string   `yaml:"resource"`
	Purpose     string   `yaml:"purpose"`
	DataClasses []string `yaml:"data_classes"`
	Approved    bool     `yaml:"approved"`
	Expect      string   `yaml:"expect"`
	Rule        string   `yaml:"rule"`
	ReasonCode  string   `yaml:"reason_code"`
	RoutedTo    string   `yaml:"routed_to"`
}

// call builds a case's Call as -cases will: names as they are, no lookup.
func (c northwindCase) call(t *testing.T) policy.Call {
	t.Helper()
	ref := func(name string) policy.Ref {
		typ, key, ok := strings.Cut(name, ":")
		if !ok {
			t.Fatalf("%q: %q isn't type:key", c.Name, name)
		}
		return policy.Ref{Type: typ, Key: key}
	}
	call := policy.Call{
		EntryPoint: policy.EntryPoint(c.EntryPoint), Actor: ref(c.Principal), Action: policy.Action(c.Action),
		Resource: ref(c.Resource), Purpose: c.Purpose, Approved: c.Approved,
	}
	if call.EntryPoint == "" {
		call.EntryPoint = policy.EntryPointGateway
	}
	if c.OnBehalfOf != "" {
		person := ref(c.OnBehalfOf)
		call.OnBehalfOf = &person
	}
	for _, dc := range c.DataClasses {
		call.DataClasses = append(call.DataClasses, policy.DataClass(dc))
	}
	return call
}

func TestNorthwind(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)

	t.Run("the packs match the seed", func(t *testing.T) {
		rows, err := d.Pool.Query(t.Context(), `
			SELECT coalesce(p.key, ''), coalesce(p.origin, ''), coalesce(pr.position, 0), r.key, r.origin,
			       coalesce(r.action::text, ''), coalesce(r.effect::text, ''), coalesce(r.description, ''),
			       coalesce(r.condition, '')
			FROM registry.rule r
			LEFT JOIN registry.policy_rule pr ON pr.rule_id = r.id
			LEFT JOIN registry.policy p ON p.id = pr.policy_id
			ORDER BY 1, 3, 4`)
		if err != nil {
			t.Fatal(err)
		}
		seed, err := pgx.CollectRows(rows, pgx.RowToStructByPos[seedRule])
		if err != nil {
			t.Fatal(err)
		}
		packs := packRules(t)
		for i := range max(len(seed), len(packs)) {
			var s, p seedRule
			if i < len(seed) {
				s = seed[i]
			}
			if i < len(packs) {
				p = packs[i]
			}
			if s != p {
				t.Errorf("rule %d differs:\n seed %+v\n pack %+v", i+1, s, p)
			}
		}
	})

	t.Run("Northwind's cases", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join("..", "..", "demo", "northwind", "cases.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var file struct {
			Cases []northwindCase `yaml:"cases"`
		}
		if err := yaml.Unmarshal(data, &file); err != nil || len(file.Cases) == 0 {
			t.Fatalf("cases.yaml: %v, %d cases", err, len(file.Cases))
		}
		s, err := policy.Build(mustReadRuleset(t, d))
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Warnings()) != 0 {
			t.Errorf("warnings = %q, want none from the seed", s.Warnings())
		}

		// Every case names its reason code, so each compares whole.
		type outcome struct{ Result, ReasonCode, Rule, RoutedTo string }
		for _, c := range file.Cases {
			if c.ReasonCode == "" {
				t.Errorf("%q names no reason_code", c.Name)
			}
			dec := s.Evaluate(c.call(t))
			got := outcome{string(dec.Result), dec.ReasonCode, dec.Winning.Rule, ""}
			if dec.RoutedTo != "" {
				got.RoutedTo = "model:" + dec.RoutedTo
			}
			if want := (outcome{c.Expect, c.ReasonCode, c.Rule, c.RoutedTo}); got != want {
				t.Errorf("%q: Evaluate = %+v, want %+v\nreason: %s", c.Name, got, want, dec.Reason)
			}
		}
	})
}
