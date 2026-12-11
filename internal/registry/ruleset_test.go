package registry_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// seedApply is the seed's one applied apply.
var seedApply = uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")

// seedTools are the case system's three tools (AURO-107), in the order the
// ruleset reads them: by connector, then tool name.
var seedTools = []policy.ToolRow{
	{Tool: policy.Tool{Connector: "case-system", Name: "search_cases"}, Key: "case-system.search-cases"},
	{Tool: policy.Tool{Connector: "case-system", Name: "send_case_file"}, Key: "case-system.send-case-file"},
	{Tool: policy.Tool{Connector: "case-system", Name: "update_case"}, Key: "case-system.update-case"},
}

// readRuleset runs setup as the owner, then Ruleset as auro_authorizer at iso and
// access, set after setup's writes, in one transaction that rolls back to the seed.
func readRuleset(t *testing.T, d *dbtest.DB, iso pgx.TxIsoLevel, access pgx.TxAccessMode, setup ...string) (policy.Source, error) {
	t.Helper()
	return readAs(t, d, registry.Ruleset, iso, access, setup...)
}

// readAs is readRuleset with the read to run, Ruleset or Entities.
func readAs(t *testing.T, d *dbtest.DB, read func(context.Context, pgx.Tx) (policy.Source, error), iso pgx.TxIsoLevel, access pgx.TxAccessMode, setup ...string) (policy.Source, error) {
	t.Helper()
	ctx := t.Context()
	tx, err := d.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: iso})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, sql := range setup {
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatalf("setup failed: %v\n%s", err, sql)
		}
	}
	if _, err := tx.Exec(ctx, "SET TRANSACTION "+string(access)); err != nil {
		t.Fatalf("set the access mode: %v", err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE auro_authorizer"); err != nil {
		t.Fatalf("set role: %v", err)
	}
	return read(ctx, tx)
}

func mustReadRuleset(t *testing.T, d *dbtest.DB, setup ...string) policy.Source {
	t.Helper()
	src, err := readRuleset(t, d, pgx.RepeatableRead, pgx.ReadOnly, setup...)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func principalKeys(src policy.Source) []string {
	var keys []string
	for _, p := range src.Principals {
		keys = append(keys, string(p.Type)+":"+p.Key)
	}
	return keys
}

func resource(t *testing.T, src policy.Source, key string) (policy.ResourceRow, bool) {
	t.Helper()
	for _, r := range src.Resources {
		if r.Key == key {
			return r, true
		}
	}
	return policy.ResourceRow{}, false
}

func TestRuleset(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)

	t.Run("the seed's ruleset", func(t *testing.T) {
		src := mustReadRuleset(t, d)

		if src.ApplyID != seedApply {
			t.Errorf("ApplyID = %s, want the seed's apply %s", src.ApplyID, seedApply)
		}
		wantPrincipals := []string{
			"vendor_agent:applicant-helper", "person:arjun.mehta", "agent:intake-agent", "person:jordan.blake",
			"person:lena.ortiz", "vendor_agent:m365-copilot", "person:maya.chen", "person:priya.nair",
			"person:sam.okafor",
		}
		if got := principalKeys(src); !slices.Equal(got, wantPrincipals) {
			t.Errorf("principals = %q, want %q, in key order", got, wantPrincipals)
		}
		for _, p := range src.Principals {
			if p.Key == "intake-agent" && (p.Owner == nil || *p.Owner != policy.Ref{Type: "person", Key: "maya.chen"}) {
				t.Errorf("intake-agent's owner = %v, want person:maya.chen", p.Owner)
			}
			if p.Key == "m365-copilot" && p.Owner != nil {
				t.Errorf("m365-copilot's owner = %v, want none", p.Owner)
			}
		}
		// The seed's six people, not a count: other tickets' seeds add the
		// agents' and Copilot's identities (AURO-8, AURO-76).
		const issuer = "http://127.0.0.1:8081/realms/auro"
		for subject, person := range map[string]string{
			"a0000000-0000-4000-8000-000000000001": "maya.chen",
			"a0000000-0000-4000-8000-000000000002": "jordan.blake",
			"a0000000-0000-4000-8000-000000000003": "priya.nair",
			"a0000000-0000-4000-8000-000000000004": "sam.okafor",
			"a0000000-0000-4000-8000-000000000005": "lena.ortiz",
			"a0000000-0000-4000-8000-000000000006": "arjun.mehta",
		} {
			want := policy.IdentityRow{Issuer: issuer, Subject: subject, Principal: policy.Ref{Type: "person", Key: person}}
			if !slices.Contains(src.Identities, want) {
				t.Errorf("identities = %v, want %v", src.Identities, want)
			}
		}
		if want := []string{"administrators", "auditors", "finance-leads"}; !slices.Equal(src.Groups, want) {
			t.Errorf("groups = %q, want %q", src.Groups, want)
		}
		if !slices.Contains(src.Members, policy.MemberRow{Group: "finance-leads", Principal: policy.Ref{Type: "person", Key: "jordan.blake"}}) {
			t.Errorf("members = %v, want jordan.blake in finance-leads", src.Members)
		}
		if !slices.ContainsFunc(src.ClaimMaps, func(m policy.ClaimMapRow) bool {
			return m.ClaimValue == "approver" && m.Group == "finance-leads"
		}) {
			t.Errorf("claim maps = %v, want approver mapped to finance-leads", src.ClaimMaps)
		}

		modelX, ok := resource(t, src, "model-x")
		switch {
		case !ok:
			t.Fatal("no model-x")
		case modelX.Approval != "approved":
			t.Errorf("model-x's approval = %q, want approved", modelX.Approval)
		case !slices.Equal(modelX.AllowedDataClasses, []policy.DataClass{"internal", "public"}):
			t.Errorf("model-x's allowed data classes = %q, want [internal public]", modelX.AllowedDataClasses)
		case modelX.Residency == nil || *modelX.Residency != "US":
			t.Errorf("model-x's residency = %v, want US", modelX.Residency)
		}
		files, _ := resource(t, src, "applicant-files")
		if !slices.Equal(files.DataClasses, []policy.DataClass{"pii"}) || files.System != "case-system" ||
			!slices.Equal(files.Purposes, []string{"application_assessment"}) || !files.HasCoverage {
			t.Errorf("applicant-files = %+v, want [pii] in case-system, held for application_assessment, with coverage", files)
		}
		if !slices.Equal(src.Tools, seedTools) {
			t.Errorf("tools = %v, want the case system's three %v", src.Tools, seedTools)
		}
		if len(src.Labels) != 3 {
			t.Errorf("%d label mappings, want the seed's 3", len(src.Labels))
		}
		var rules []string
		for _, r := range src.Rules {
			rules = append(rules, r.Policy+" "+r.Key)
			if r.Source == "" {
				t.Errorf("rule %s has no condition", r.Key)
			}
		}
		wantRules := []string{
			"approved-models model-approval", "approved-models pii-stays-in-canada",
			"northwind-access intake-agent-uses-models", "northwind-access intake-agent-writes-cases",
			"northwind-access staff-use-models", "northwind-access finance-reads",
			"northwind-access vendor-agents-read-for-a-person", "northwind-access staff-read-public-and-internal",
			"northwind-access intake-agent-uses-case-tools", "northwind-access applicant-helper-uses-case-tools",
			"northwind-access people-call-case-tools-through-an-agent", "northwind-access case-files-stay-in-the-agency",
			"northwind-access case-writes-need-approval", "northwind-access case-updates-need-approval",
			"northwind-access pii-to-approved-model",
			"privacy-act-starter vendor-agents-act-for-a-person", "privacy-act-starter no-pii-export-by-vendor-agents",
			"privacy-act-starter no-pii-reads-by-vendor-agents", "privacy-act-starter reads-only-for-a-held-purpose",
		}
		if !slices.Equal(rules, wantRules) {
			t.Errorf("rules = %q, want %q, by policy key and position", rules, wantRules)
		}
	})

	t.Run("rows that aren't registered stay out", func(t *testing.T) {
		src := mustReadRuleset(t, d,
			`INSERT INTO registry.principal (id, type, source, status, created_at, updated_at)
			 VALUES ('0b5e0000-0000-4000-8000-000000000001', 'person', 'observed', 'active', now(), now())`,
			`INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
			 VALUES ('0b5e0000-0000-4000-8000-000000000002', '0b5e0000-0000-4000-8000-000000000001',
			         'http://127.0.0.1:8081/realms/auro', 'observed-subject', 'oidc', 'observed', now())`,
			`UPDATE registry.principal SET status = 'retired', retired_at = now() WHERE key = 'priya.nair'`,
			`UPDATE registry.resource SET status = 'retired', retired_at = now() WHERE key = 'model-y'`,
			`UPDATE registry."group" SET status = 'retired', retired_at = now() WHERE key = 'auditors'`,
			`INSERT INTO registry."group" (id, key, source, status, created_at, updated_at)
			 VALUES ('0b5e0000-0000-4000-8000-000000000005', 'observed-group', 'observed', 'active', now(), now())`,
			`UPDATE registry.rule SET status = 'retired', retired_at = now() WHERE key = 'model-approval'`,
			// Two more tools beside the seed's: one registered, one retired.
			`INSERT INTO registry.resource (id, type, key, display_name, source, status, retired_at, created_at, updated_at) VALUES
			   ('0b5e0000-0000-4000-8000-000000000003', 'tool', 'case-lookup', 'Case lookup', 'declared', 'active', NULL, now(), now()),
			   ('0b5e0000-0000-4000-8000-000000000004', 'tool', 'old-lookup', 'Old lookup', 'declared', 'retired', now(), now(), now())`,
			`INSERT INTO registry.tool (resource_id, connector, tool_name) VALUES
			   ('0b5e0000-0000-4000-8000-000000000003', 'case-mcp', 'lookup'), ('0b5e0000-0000-4000-8000-000000000004', 'case-mcp', 'old')`,
		)
		want := append([]policy.ToolRow{{Tool: policy.Tool{Connector: "case-mcp", Name: "lookup"}, Key: "case-lookup"}}, seedTools...)
		if !slices.Equal(src.Tools, want) {
			t.Errorf("tools = %v, want only the registered %v", src.Tools, want)
		}
		if slices.ContainsFunc(src.ClaimMaps, func(m policy.ClaimMapRow) bool { return m.Group == "auditors" }) {
			t.Errorf("claim maps = %v, want none to retired auditors", src.ClaimMaps)
		}
		if keys := principalKeys(src); slices.Contains(keys, "person:priya.nair") || len(keys) != 8 {
			t.Errorf("principals = %q, want the seed's without priya.nair or the observed person", keys)
		}
		for _, i := range src.Identities {
			if i.Subject == "observed-subject" || i.Principal.Key == "priya.nair" {
				t.Errorf("identity %+v is in the ruleset, want only registered principals'", i)
			}
		}
		if _, ok := resource(t, src, "model-y"); ok {
			t.Error("retired model-y is in the ruleset")
		}
		if slices.Contains(src.Groups, "auditors") || slices.Contains(src.Groups, "observed-group") {
			t.Errorf("groups = %q, want neither retired auditors nor observed-group", src.Groups)
		}
		if slices.ContainsFunc(src.Members, func(m policy.MemberRow) bool { return m.Group == "auditors" }) {
			t.Errorf("members = %v, want none of retired auditors", src.Members)
		}
		if slices.ContainsFunc(src.Rules, func(r policy.RuleRow) bool { return r.Key == "model-approval" }) {
			t.Error("retired model-approval is in the ruleset")
		}
	})

	t.Run("retired principals drop out as owners and members", func(t *testing.T) {
		src := mustReadRuleset(t, d,
			`UPDATE registry.principal SET status = 'retired', retired_at = now() WHERE key IN ('maya.chen', 'jordan.blake')`)
		i := slices.IndexFunc(src.Principals, func(p policy.PrincipalRow) bool { return p.Key == "intake-agent" })
		if i < 0 || src.Principals[i].Owner != nil {
			t.Errorf("principals = %v, want intake-agent with no owner once maya.chen is retired", src.Principals)
		}
		if slices.ContainsFunc(src.Members, func(m policy.MemberRow) bool { return m.Principal.Key == "jordan.blake" }) {
			t.Errorf("members = %v, want retired jordan.blake in no group", src.Members)
		}
	})

	t.Run("purposes only where the schema has them", func(t *testing.T) {
		src := mustReadRuleset(t, d, `UPDATE registry.principal SET attributes = '{"purposes": "x"}' WHERE key = 'maya.chen'`)
		if i := slices.IndexFunc(src.Principals, func(p policy.PrincipalRow) bool { return p.Key == "maya.chen" }); i < 0 || src.Principals[i].Purposes != nil {
			t.Errorf("principals = %v, want maya.chen with no purposes, since a person holds none", src.Principals)
		}
	})

	// Purposes the rule never reads are kept as a flag, so Build warns rather
	// than refuses, naming the system and only counting the person.
	t.Run("purposes ignored on a person and a system", func(t *testing.T) {
		src := mustReadRuleset(t, d,
			`UPDATE registry.principal SET attributes = '{"purposes": "x"}' WHERE key = 'maya.chen'`,
			`UPDATE registry.resource SET attributes = '{"purposes": ["application_assessment"]}' WHERE key = 'case-system'`,
			`UPDATE registry.resource SET attributes = '{"purposes": []}' WHERE key = 'model-x'`)
		s, err := policy.Build(src)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"policy.purposes_ignored: 1 person rows", "policy.purposes_ignored: resource system:case-system"}
		if got := s.Warnings(); !slices.Equal(got, want) {
			t.Errorf("warnings = %q, want %q", got, want)
		}
	})

	t.Run("nothing applied", func(t *testing.T) {
		_, err := readRuleset(t, d, pgx.RepeatableRead, pgx.ReadOnly, `UPDATE registry.apply SET status = 'failed'`)
		if !errors.Is(err, registry.ErrNoApply) || !errors.Is(err, pgx.ErrNoRows) || errors.Is(err, policy.ErrRefused) {
			t.Errorf("err = %v, want one wrapping ErrNoApply and pgx.ErrNoRows, not a refusal", err)
		}
	})

	t.Run("a policy that isn't applied loads no rules", func(t *testing.T) {
		src := mustReadRuleset(t, d,
			`UPDATE registry.policy SET status = 'not_applied' WHERE key = 'privacy-act-starter'`)
		if len(src.Rules) != 15 || slices.ContainsFunc(src.Rules, func(r policy.RuleRow) bool { return r.Policy == "privacy-act-starter" }) {
			t.Errorf("rules = %v, want the other two policies' 15, none from a not_applied policy", src.Rules)
		}
	})

	// Each active policy is listed, one with no rules included, so the
	// snapshot log names it.
	t.Run("the policies", func(t *testing.T) {
		src := mustReadRuleset(t, d,
			`INSERT INTO registry.policy (id, key, origin, version, status, content_hash, created_at, updated_at) VALUES (gen_random_uuid(), 'northwind-empty', 'custom', '0.2.0', 'active', 'test', now(), now())`,
			`UPDATE registry.policy SET status = 'not_applied' WHERE key = 'approved-models'`)
		want := []policy.PolicyRow{
			{Key: "northwind-access", Version: "0.2.0", Origin: "custom"},
			{Key: "northwind-empty", Version: "0.2.0", Origin: "custom"},
			{Key: "privacy-act-starter", Version: "0.2.0", Origin: "auro_default"},
		}
		if !slices.Equal(src.Policies, want) {
			t.Errorf("policies = %+v, want %+v", src.Policies, want)
		}
	})

	t.Run("each rule carries its policy's version", func(t *testing.T) {
		src := mustReadRuleset(t, d, `UPDATE registry.policy SET version = '0.3.0' WHERE key = 'approved-models'`)
		for _, r := range src.Rules {
			want := "0.2.0"
			if r.Policy == "approved-models" {
				want = "0.3.0"
			}
			if r.Version != want {
				t.Errorf("rule %s in %s has version %q, want %q", r.Key, r.Policy, r.Version, want)
			}
		}
	})

	// Each kind comes back as Build reads it, and a row naming nothing, a
	// retired row, or the wrong column filled stays visible for Build to refuse.
	t.Run("the scopes", func(t *testing.T) {
		const scope = `INSERT INTO registry.policy_scope (id, policy_id, target_kind, target_id, target_value)
			SELECT gen_random_uuid(), id, $$%s$$, %s, %s FROM registry.policy WHERE key = $$northwind-access$$`
		src := mustReadRuleset(t, d,
			fmt.Sprintf(scope, "group", `(SELECT id FROM registry."group" WHERE key = 'auditors')`, "NULL"),
			fmt.Sprintf(scope, "principal", `(SELECT id FROM registry.principal WHERE key = 'intake-agent')`, "NULL"),
			fmt.Sprintf(scope, "resource", `(SELECT id FROM registry.resource WHERE key = 'model-y')`, "NULL"),
			fmt.Sprintf(scope, "resource", `(SELECT id FROM registry.resource WHERE key = 'case-system')`, "NULL"),
			fmt.Sprintf(scope, "resource", `(SELECT id FROM registry.resource WHERE key = 'model-x')`, "'model-x'"),
			fmt.Sprintf(scope, "data_class", "NULL", "'pii'"),
			fmt.Sprintf(scope, "group", "gen_random_uuid()", "NULL"),
			fmt.Sprintf(scope, "principal_type", `(SELECT id FROM registry."group" WHERE key = 'auditors')`, "'agent'"),
			`UPDATE registry.resource SET status = 'retired', retired_at = now() WHERE key = 'case-system'`,
			// A policy that isn't applied brings no scope.
			`UPDATE registry.policy SET status = 'not_applied' WHERE key = 'approved-models'`,
			fmt.Sprintf(strings.Replace(scope, "northwind-access", "approved-models", 1), "data_class", "NULL", "'public'"),
		)
		var got []string
		for _, r := range src.Scopes {
			got = append(got, r.Policy+" "+r.Kind+" "+r.Value)
		}
		want := []string{
			"northwind-access data_class pii", "northwind-access group ", "northwind-access group auditors",
			"northwind-access principal agent:intake-agent", "northwind-access principal_type ",
			"northwind-access resource ", "northwind-access resource model:model-y", "northwind-access resource system:case-system",
			"privacy-act-starter principal_type agent", "privacy-act-starter principal_type vendor_agent",
		}
		if !slices.Equal(got, want) {
			t.Errorf("scopes = %q, want %q", got, want)
		}
	})

	t.Run("what Build refuses stays visible", func(t *testing.T) {
		src := mustReadRuleset(t, d,
			`UPDATE registry.resource SET coverage = NULL WHERE key = 'applicant-files'`,
			`UPDATE registry.resource SET status = 'retired', retired_at = now() WHERE key = 'case-system'`,
			`UPDATE registry.resource SET residency = NULL, coverage = '{}' WHERE key = 'model-x'`,
			`UPDATE registry.rule SET condition = NULL WHERE key = 'case-writes-need-approval'`,
		)
		files, _ := resource(t, src, "applicant-files")
		if files.System != "case-system" {
			t.Errorf("applicant-files' system = %q, want case-system, though it's retired", files.System)
		}
		if files.HasCoverage {
			t.Error("applicant-files has coverage, want it null")
		}
		modelX, _ := resource(t, src, "model-x")
		if modelX.Residency != nil || !modelX.HasCoverage {
			t.Errorf("model-x's residency = %v and coverage set = %v, want no residency and an empty coverage", modelX.Residency, modelX.HasCoverage)
		}
		for _, r := range src.Rules {
			if r.Key == "case-writes-need-approval" && r.Source != "" {
				t.Errorf("case-writes-need-approval's source = %q, want empty for a null condition", r.Source)
			}
		}
	})

	t.Run("purposes that aren't a list of strings", func(t *testing.T) {
		for _, tc := range []struct{ name, setup, row string }{
			{"on a principal", `UPDATE registry.principal SET attributes = '{"purposes": "secret-purpose"}' WHERE key = 'intake-agent'`, "principal intake-agent"},
			{"on a resource", `UPDATE registry.resource SET attributes = '{"purposes": ["secret-purpose", 7]}' WHERE key = 'applicant-files'`, "resource applicant-files"},
			{"a null element", `UPDATE registry.resource SET attributes = '{"purposes": ["secret-purpose", null]}' WHERE key = 'applicant-files'`, "resource applicant-files"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := readRuleset(t, d, pgx.RepeatableRead, pgx.ReadOnly, tc.setup)
				if !errors.Is(err, policy.ErrRefused) {
					t.Fatalf("err = %v, want it to wrap policy.ErrRefused", err)
				}
				if !strings.Contains(err.Error(), tc.row) || strings.Contains(err.Error(), "secret-purpose") {
					t.Errorf("err = %q, want it to name %s and not repeat the value", err, tc.row)
				}
			})
		}
	})

	for name, mode := range map[string]pgx.TxOptions{
		"another isolation level":  {IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadOnly},
		"a read-write transaction": {IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadWrite},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readRuleset(t, d, mode.IsoLevel, mode.AccessMode)
			if err == nil || errors.Is(err, policy.ErrRefused) {
				t.Errorf("err = %v, want a refusal of the transaction, not of the ruleset", err)
			}
		})
	}
}

func TestEntities(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)

	readEntities := func(t *testing.T, setup ...string) policy.Source {
		t.Helper()
		src, err := readAs(t, d, registry.Entities, pgx.RepeatableRead, pgx.ReadOnly, setup...)
		if err != nil {
			t.Fatal(err)
		}
		return src
	}

	// test-policy and apply put a repo's policies, rules and scopes beside the
	// entities. With the registry's own, the build is the Authorizer's.
	t.Run("with the registry's own rules, it builds what Ruleset builds", func(t *testing.T) {
		want := mustReadRuleset(t, d)
		got := readEntities(t)
		if got.ApplyID != uuid.Nil || got.Policies != nil || got.Rules != nil || got.Scopes != nil {
			t.Fatalf("Entities = apply %s, %d policies, %d rules and %d scopes, want none of them",
				got.ApplyID, len(got.Policies), len(got.Rules), len(got.Scopes))
		}
		got.ApplyID, got.Policies, got.Rules, got.Scopes = want.ApplyID, want.Policies, want.Rules, want.Scopes
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Entities with Ruleset's policies, rules and scopes differs from Ruleset:\n got %+v\nwant %+v", got, want)
		}

		gs, err := policy.Build(got)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := policy.Build(want)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(gs.Warnings(), ws.Warnings()) {
			t.Errorf("warnings = %q, want Ruleset's %q", gs.Warnings(), ws.Warnings())
		}
		_, cases := northwindCases(t)
		for _, c := range cases {
			g, w := gs.Evaluate(c.call(t)), ws.Evaluate(c.call(t))
			g.ID, w.ID = uuid.Nil, uuid.Nil // each answer gets its own
			if !reflect.DeepEqual(g, w) {
				t.Errorf("%q: Evaluate = %+v, want Ruleset's %+v", c.Name, g, w)
			}
		}
	})

	// A first apply builds before any apply is applied.
	t.Run("a registry with no applied apply", func(t *testing.T) {
		src := readEntities(t, `UPDATE registry.apply SET status = 'failed'`)
		if got := principalKeys(src); len(got) != 9 {
			t.Errorf("principals = %q, want the seed's nine", got)
		}
		if _, ok := resource(t, src, "model-x"); !ok || !slices.Equal(src.Tools, seedTools) {
			t.Errorf("resources = %v and tools = %v, want the seed's", src.Resources, src.Tools)
		}
		if src.ApplyID != uuid.Nil {
			t.Errorf("ApplyID = %s, want none", src.ApplyID)
		}
	})

	for name, mode := range map[string]pgx.TxOptions{
		"another isolation level":  {IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadOnly},
		"a read-write transaction": {IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadWrite},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readAs(t, d, registry.Entities, mode.IsoLevel, mode.AccessMode)
			if err == nil || !strings.Contains(err.Error(), "reading the entities needs a repeatable read") {
				t.Errorf("err = %v, want a refusal of the transaction", err)
			}
		})
	}
}

func TestLatestApply(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)

	latest := func(setup ...string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		err := d.AsRole(t, "auro_authorizer", func(tx pgx.Tx) error {
			var err error
			id, err = registry.LatestApply(t.Context(), tx)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	if got := latest(); got != seedApply {
		t.Errorf("LatestApply = %s, want the seed's %s", got, seedApply)
	}

	// A later apply that failed or is still running isn't the ruleset.
	if _, err := d.Pool.Exec(t.Context(), `
		INSERT INTO registry.apply (id, commit_sha, started_at, status) VALUES
		  ('0b5e0000-0000-4000-8000-0000000000a1', 'failed', now() + interval '1 minute', 'failed'),
		  ('0b5e0000-0000-4000-8000-0000000000a2', 'running', now() + interval '2 minutes', 'running')`); err != nil {
		t.Fatal(err)
	}
	if got := latest(); got != seedApply {
		t.Errorf("LatestApply = %s after a failed and a running apply, want the seed's %s", got, seedApply)
	}

	newer := uuid.MustParse("0b5e0000-0000-4000-8000-0000000000a3")
	if _, err := d.Pool.Exec(t.Context(), `
		INSERT INTO registry.apply (id, commit_sha, started_at, finished_at, status)
		VALUES ($1, 'newer', now() + interval '3 minutes', now() + interval '3 minutes', 'applied')`, newer); err != nil {
		t.Fatal(err)
	}
	if got := latest(); got != newer {
		t.Errorf("LatestApply = %s, want the newer applied apply %s", got, newer)
	}
}
