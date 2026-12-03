//go:build acceptance

package claudegateway

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/models"
)

// demo-environment, the requirement AURO-210 adds. Its "(walkthrough)" scenarios,
// "a call to Claude on UAT" and "personal information on UAT", run on UAT after the
// merge (tasks 3.3 and 3.4), so they aren't here.

// The rule that moves personal information, and where the seed has it move it.
const (
	routeRule   = "pii-to-approved-model"
	routeTarget = "model-y"
)

// uatPlaceholder is the value coolify.uat.env.example keeps for ANTHROPIC_API_KEY
// (design.md, "Deploy").
const uatPlaceholder = "change-me"

// routeTo finds each @route_to annotation in a rule's Cedar text, and the model it
// names.
var routeTo = regexp.MustCompile(`@route_to\s*\(\s*"([^"]*)"\s*\)`)

// namesModelC finds model-c as a name in a rule's Cedar text: on its own, or quoted,
// as model::"model-c" writes it, and not inside a longer key such as model-case.
var namesModelC = regexp.MustCompile(`(?:^|[^A-Za-z0-9._-])model-c(?:[^A-Za-z0-9._-]|$)`)

// Requirement: Model C is Claude, for internal and public data only.
func TestModelCIsClaudeForInternalAndPublicDataOnly(t *testing.T) {
	t.Run("the approved list names it", func(t *testing.T) {
		approved, err := models.Parse(readRepoFile(t, approvedList))
		if err != nil {
			t.Fatalf("Parse refused %s: %v", approvedList, err)
		}
		if len(approved.Models) != 3 {
			t.Errorf("Parse returned %d models from %s, want three", len(approved.Models), approvedList)
		}
		var anthropic []models.Model
		for _, m := range approved.Models {
			if string(m.Provider) == "anthropic" {
				anthropic = append(anthropic, m)
			}
		}
		if len(anthropic) != 1 {
			t.Fatalf("%s has %d models whose provider is anthropic, want one", approvedList, len(anthropic))
		}
		claude := anthropic[0]
		for _, field := range []struct{ name, got, want string }{
			{"version", string(claude.Version), claudeModel},
			{"residency", string(claude.Residency), "US"},
			{"status", string(claude.Status), "approved"},
		} {
			if field.got != field.want {
				t.Errorf("the anthropic model %s has %s %q, want %q", claude.Key, field.name, field.got, field.want)
			}
		}
		var classes []string
		for _, c := range claude.AllowedDataClasses {
			classes = append(classes, string(c))
		}
		slices.Sort(classes)
		if want := []string{"internal", "public"}; !slices.Equal(classes, want) {
			t.Errorf("the anthropic model %s allows %q, want exactly %q", claude.Key, classes, want)
		}
	})

	t.Run("UAT's key stays out of the repo", func(t *testing.T) {
		value, ok := envExample(t, uatEnvExample)["ANTHROPIC_API_KEY"]
		switch {
		case !ok:
			t.Errorf("%s has no ANTHROPIC_API_KEY, want the placeholder %s", uatEnvExample, uatPlaceholder)
		case value != uatPlaceholder:
			// The value isn't printed: if it's a real key, a test log is one more leak.
			t.Errorf("%s's ANTHROPIC_API_KEY is a %d-character value, want the placeholder %s",
				uatEnvExample, len(value), uatPlaceholder)
		}

		for _, f := range secretScan(t) {
			if strings.HasPrefix(f.target, "deploy/compose/") {
				t.Errorf("the secret scan found %s in %s, line %d", f.rule, f.target, f.line)
			}
		}
	})

	binary := buildAuthorizer(t)
	s := seedNorthwind(t)

	t.Run("the seed's row", func(t *testing.T) {
		type resourceRow struct {
			id, typ, displayName, source, status, residency string
		}
		var rows []resourceRow
		dbRows, err := s.db.Pool.Query(t.Context(), `
			SELECT id::text, type::text, coalesce(display_name, ''), source::text, status, coalesce(residency, '')
			FROM registry.resource
			WHERE key = $1`, modelC)
		if err != nil {
			t.Fatalf("read registry.resource: %v", err)
		}
		for dbRows.Next() {
			var r resourceRow
			if err := dbRows.Scan(&r.id, &r.typ, &r.displayName, &r.source, &r.status, &r.residency); err != nil {
				t.Fatalf("read a registry.resource row: %v", err)
			}
			rows = append(rows, r)
		}
		dbRows.Close()
		if err := dbRows.Err(); err != nil {
			t.Fatalf("read registry.resource: %v", err)
		}
		if len(rows) != 1 {
			t.Fatalf("registry.resource holds %d rows keyed model-c, want one", len(rows))
		}
		r := rows[0]
		for _, field := range []struct{ name, got, want string }{
			{"type", r.typ, "model"},
			{"display name", r.displayName, "Model C"},
			{"source", r.source, "seeded"},
			{"status", r.status, "active"},
			{"residency", r.residency, "US"},
		} {
			if field.got != field.want {
				t.Errorf("model-c's registry.resource row has %s %q, want %q", field.name, field.got, field.want)
			}
		}

		model := queryStrings(t, s.db, `
			SELECT provider || ' ' || coalesce(version, '<null>')
			FROM registry.model
			WHERE resource_id = $1`, r.id)
		if want := []string{"anthropic " + claudeModel}; !slices.Equal(model, want) {
			t.Errorf("model-c's registry.model rows, as provider and version, are %q, want %q", model, want)
		}

		approvals := queryStrings(t, s.db, `
			SELECT a.status || ' ' || coalesce(
			         (SELECT string_agg(c::text, ',' ORDER BY c::text) FROM unnest(a.allowed_data_classes) c), '')
			FROM registry.model_approval a
			WHERE a.resource_id = $1 AND a.effective_to IS NULL`, r.id)
		if want := []string{"approved internal,public"}; !slices.Equal(approvals, want) {
			t.Errorf("model-c's registry.model_approval rows with effective_to null, as status and allowed_data_classes, are %q, want %q",
				approvals, want)
		}
	})

	t.Run("no rule names it", func(t *testing.T) {
		rules := queryStrings(t, s.db, `SELECT key FROM registry.rule ORDER BY key`)
		if len(rules) == 0 {
			t.Fatal("the seed holds no rules")
		}
		var routing []string
		for _, key := range rules {
			cedar := queryString(t, s.db, `SELECT coalesce(condition, '') FROM registry.rule WHERE key = $1`, key)
			if namesModelC.MatchString(cedar) {
				t.Errorf("the rule %s's Cedar text holds model-c", key)
			}
			found := routeTo.FindAllStringSubmatch(cedar, -1)
			if len(found) == 0 {
				continue
			}
			routing = append(routing, key)
			var to []string
			for _, m := range found {
				to = append(to, m[1])
			}
			if key == routeRule && !slices.Equal(to, []string{routeTarget}) {
				t.Errorf("the rule %s routes to %q, want only %s", key, to, routeTarget)
			}
		}
		if !slices.Equal(routing, []string{routeRule}) {
			t.Errorf("the rules whose Cedar text holds a @route_to are %q, want only %s", routing, routeRule)
		}
	})

	t.Run("the intake agent calls Model C", func(t *testing.T) {
		c := intakeAgentInvokesModelC("the intake agent calls Model C")
		c.Expect = "allow"
		a := s.decide(t, binary, c)
		if a.result != "RESULT_ALLOW" {
			t.Errorf("the decision is %q, want RESULT_ALLOW\n%s", a.result, a.line)
		}
		if a.routedTo != "" {
			t.Errorf("the decision is routed to %q, want no route\n%s", a.routedTo, a.line)
		}
	})

	t.Run("personal information goes to Model Y", func(t *testing.T) {
		c := intakeAgentInvokesModelC("personal information meant for Model C goes to Model Y")
		c.DataClasses = []string{"pii"}
		c.Expect, c.Rule, c.RoutedTo = "allow", routeRule, "model:"+routeTarget
		a := s.decide(t, binary, c)
		if a.result != "RESULT_ALLOW" {
			t.Errorf("the decision is %q, want RESULT_ALLOW\n%s", a.result, a.line)
		}
		if a.routedTo != routeTarget {
			t.Errorf("the decision is routed to %q, want %s\n%s", a.routedTo, routeTarget, a.line)
		}
		if a.rule != routeRule {
			t.Errorf("the decision's winning rule is %q, want %s\n%s", a.rule, routeRule, a.line)
		}
	})
}

// intakeAgentInvokesModelC is a gateway call by the intake agent, with no person
// acted for, to invoke model-c with no data classes.
func intakeAgentInvokesModelC(name string) policyCase {
	return policyCase{
		Name:       name,
		EntryPoint: "gateway",
		Principal:  "agent:intake-agent",
		Action:     "invoke",
		Resource:   "model:" + modelC,
	}
}
