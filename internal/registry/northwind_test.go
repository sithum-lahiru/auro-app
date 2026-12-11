package registry_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.yaml.in/yaml/v3"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
)

// seedRule is one registry.rule as its rule and policy files and the seed all say it.
type seedRule struct {
	Policy, PolicyOrigin string // registry.policy's key and origin
	Position             int
	Key, Origin          string
	Action, Effect       string // the scope's one action, or ""
	Description          string
	Condition            string
	Hash                 string // registry.rule.content_hash
}

// packRepo is Auro's repo and Northwind's, loaded as apply would load them.
func packRepo(t *testing.T) repo.Repo {
	t.Helper()
	r, warnings, err := repo.Load(os.DirFS(filepath.Join("..", "..", "packs")),
		os.DirFS(filepath.Join("..", "..", "demo", "northwind", "policy")))
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings %q, want none from the packs", warnings)
	}
	return r
}

// packRules is each policy's rules as the seed should copy them, in policy key
// order and then each policy's order.
func packRules(t *testing.T) []seedRule {
	t.Helper()
	r := packRepo(t)
	var rules []seedRule
	for _, key := range slices.Sorted(maps.Keys(r.Policies)) {
		p := r.Policies[key]
		for i, k := range p.Rules {
			ru := r.Rules[k]
			rules = append(rules, seedRule{
				Policy: p.Key, PolicyOrigin: p.Origin, Position: i + 1, Key: ru.Key, Origin: ru.Origin,
				Action: ru.Action, Effect: ru.Effect, Description: ru.Description, Condition: ru.Source, Hash: ru.Hash,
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
	// Tags and KnownFailure are in the PolicyCase contract too. They're
	// declared so a case file that uses them still decodes.
	Tags         []string `yaml:"tags"`
	KnownFailure string   `yaml:"known_failure"`
}

// northwindCases is demo/northwind/cases.yaml, decoded with unknown fields
// refused.
func northwindCases(t *testing.T) (schemaVersion int, cases []northwindCase) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "demo", "northwind", "cases.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		SchemaVersion int             `yaml:"schema_version"`
		Cases         []northwindCase `yaml:"cases"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		t.Fatalf("cases.yaml doesn't decode as a case file: %v", err)
	}
	return file.SchemaVersion, file.Cases
}

// queryStrings reads one text column from every row.
func queryStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// realmUser is a user in one of config/keycloak's realm files.
type realmUser struct {
	ID         string   `json:"id"`
	Username   string   `json:"username"`
	RealmRoles []string `json:"realmRoles"`
}

// staff are Northwind's six people, in key order (AURO-185).
var staff = []string{"arjun.mehta", "jordan.blake", "lena.ortiz", "maya.chen", "priya.nair", "sam.okafor"}

// realmFiles are the laptop's realm and DAE's, which hold the same users.
var realmFiles = []string{"auro-realm.json", "auro-realm.dae.json"}

// realmUsers reads one realm file's users, in the file's order.
func realmUsers(t *testing.T, file string) []realmUser {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "keycloak", file))
	if err != nil {
		t.Fatal(err)
	}
	var realm struct {
		Users []realmUser `json:"users"`
	}
	if err := json.Unmarshal(data, &realm); err != nil {
		t.Fatalf("%s doesn't decode: %v", file, err)
	}
	return realm.Users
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
			       coalesce(r.condition, ''), r.content_hash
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

	t.Run("the policies and scopes match the seed", func(t *testing.T) {
		type seedPolicy struct {
			Key, Name, Origin, BaseVersion, Version string
			MapsTo                                  []string
			Status                                  string
		}
		rows, err := d.Pool.Query(t.Context(), `
			SELECT key, name, origin, coalesce(base_version, ''), version, maps_to, status
			FROM registry.policy ORDER BY key`)
		if err != nil {
			t.Fatal(err)
		}
		seed, err := pgx.CollectRows(rows, pgx.RowToStructByPos[seedPolicy])
		if err != nil {
			t.Fatal(err)
		}
		r := packRepo(t)
		var packs []seedPolicy
		for _, key := range slices.Sorted(maps.Keys(r.Policies)) {
			p := r.Policies[key]
			packs = append(packs, seedPolicy{p.Key, p.Name, p.Origin, p.BaseVersion, p.Version, append([]string{}, p.MapsTo...), p.Status})
		}
		if !reflect.DeepEqual(seed, packs) {
			t.Errorf("policies differ:\n seed %+v\n pack %+v", seed, packs)
		}

		rows, err = d.Pool.Query(t.Context(), `
			SELECT p.key, s.target_kind::text, s.target_value
			FROM registry.policy_scope s JOIN registry.policy p ON p.id = s.policy_id
			ORDER BY 1, 2, 3`)
		if err != nil {
			t.Fatal(err)
		}
		scopes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[policy.ScopeRow])
		if err != nil {
			t.Fatal(err)
		}
		if want := r.ScopeRows(); !reflect.DeepEqual(scopes, want) {
			t.Errorf("scopes differ:\n seed %+v\n pack %+v", scopes, want)
		}
	})

	t.Run("Northwind's cases", func(t *testing.T) {
		_, cases := northwindCases(t)
		if len(cases) == 0 {
			t.Fatal("cases.yaml has no cases")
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
		for _, c := range cases {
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

	// The cedar-evaluator delta's "Northwind's gateway cases" (AURO-107). Each
	// gateway case is previewed as AURO-25 asks, naming principals by issuer and
	// subject and tools by their connector's names, so a wrong mapping shows.
	t.Run("Preview answers as Evaluate", func(t *testing.T) {
		s, err := policy.Build(mustReadRuleset(t, d))
		if err != nil {
			t.Fatal(err)
		}
		var h policy.Holder
		h.Swap(s)
		p := policy.Previewer{Holder: &h}

		// The seed's first identity for each principal, by type:key. AURO-8's
		// and AURO-76's seeds give the three agents theirs. A principal with
		// none, such as the shadow agent, gets one the seed doesn't hold.
		identities := map[string]policy.Principal{}
		rows, err := d.Pool.Query(t.Context(), `
			SELECT p.type::text, p.key, i.issuer, i.subject
			FROM registry.principal_identity i JOIN registry.principal p ON p.id = i.principal_id
			WHERE i.source = 'seeded' ORDER BY i.id`)
		if err != nil {
			t.Fatal(err)
		}
		var typ, key, issuer, subject string
		if _, err := pgx.ForEachRow(rows, []any{&typ, &key, &issuer, &subject}, func() error {
			if _, ok := identities[typ+":"+key]; !ok {
				identities[typ+":"+key] = policy.Principal{Type: policy.PrincipalType(typ), Issuer: issuer, Subject: subject}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		for _, agent := range []string{"agent:intake-agent", "vendor_agent:applicant-helper", "vendor_agent:m365-copilot"} {
			if _, ok := identities[agent]; !ok {
				t.Fatalf("the seed has no identity for %s", agent)
			}
		}
		principal := func(name string) policy.Principal {
			if id, ok := identities[name]; ok {
				return id
			}
			typ, key, _ := strings.Cut(name, ":")
			return policy.Principal{Type: policy.PrincipalType(typ), Issuer: "https://unregistered.northwind.example", Subject: key}
		}

		tools := map[string]policy.Tool{}
		rows, err = d.Pool.Query(t.Context(), `
			SELECT r.key, t.connector, t.tool_name FROM registry.tool t JOIN registry.resource r ON r.id = t.resource_id`)
		if err != nil {
			t.Fatal(err)
		}
		var connector, name string
		if _, err := pgx.ForEachRow(rows, []any{&key, &connector, &name}, func() error {
			tools["tool:"+key] = policy.Tool{Connector: connector, Name: name}
			return nil
		}); err != nil {
			t.Fatal(err)
		}

		type outcome struct{ Result, ReasonCode, Rule, RoutedTo string }
		previewed := map[string]outcome{} // by principal, on_behalf_of and resource
		mcpCalls := 0
		_, cases := northwindCases(t)
		for _, c := range cases {
			if c.EntryPoint != "" && c.EntryPoint != "gateway" {
				continue
			}
			r := policy.Request{
				EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
				Actor: principal(c.Principal), Action: policy.Action(c.Action), Purpose: c.Purpose,
			}
			if c.OnBehalfOf != "" {
				person := principal(c.OnBehalfOf)
				r.OnBehalfOf = &person
			}
			for _, dc := range c.DataClasses {
				r.DataClasses = append(r.DataClasses, policy.DataClass(dc))
			}
			typ, key, _ := strings.Cut(c.Resource, ":")
			r.Resource = &policy.Resource{Type: policy.ResourceType(typ), Key: key}
			if typ == string(policy.ResourceTool) {
				tool, ok := tools[c.Resource]
				if !ok {
					t.Fatalf("%q: the seed has no registry.tool row for %s", c.Name, c.Resource)
				}
				r.Resource = &policy.Resource{Type: policy.ResourceTool, Tool: tool}
			}

			got, err := p.Preview(t.Context(), r)
			if err != nil {
				t.Errorf("%q: Preview: %v", c.Name, err)
				continue
			}
			call := c.call(t)
			call.Approved = false
			want := s.Evaluate(call)
			g := outcome{string(got.Result), got.ReasonCode, got.Winning.Rule, got.RoutedTo}
			if w := (outcome{string(want.Result), want.ReasonCode, want.Winning.Rule, want.RoutedTo}); g != w {
				t.Errorf("%q: Preview = %+v, want Evaluate's %+v\nreason: %s", c.Name, g, w, got.Reason)
			}
			if got.ID != uuid.Nil || got.ApprovalID != uuid.Nil {
				t.Errorf("%q: ID = %s, ApprovalID = %s, want both zero", c.Name, got.ID, got.ApprovalID)
			}
			if k := c.Principal + "|" + c.OnBehalfOf + "|" + c.Resource; !c.Approved {
				previewed[k] = g
			}
			if typ == string(policy.ResourceTool) {
				mcpCalls++
			}
		}
		if mcpCalls != 12 {
			t.Errorf("previewed %d gateway MCP calls, want the spec's twelve", mcpCalls)
		}

		// What AURO-25 lists: a tool Preview allows, marks pending or denies as
		// forbidden. Copilot's no_permit is hidden, which holds the case tools'
		// grant to the Applicant helper alone.
		for k, want := range map[string]outcome{
			"agent:intake-agent||tool:case-system.update-case":                               {"pending", "approval_required", "case-updates-need-approval", ""},
			"agent:intake-agent||tool:case-system.search-cases":                              {"allow", "allowed", "", ""},
			"vendor_agent:applicant-helper|person:maya.chen|tool:case-system.update-case":    {"pending", "approval_required", "case-updates-need-approval", ""},
			"vendor_agent:applicant-helper|person:maya.chen|tool:case-system.search-cases":   {"allow", "allowed", "", ""},
			"vendor_agent:applicant-helper|person:maya.chen|tool:case-system.send-case-file": {"deny", "forbidden", "case-files-stay-in-the-agency", ""},
			"vendor_agent:m365-copilot|person:maya.chen|tool:case-system.search-cases":       {"deny", "no_permit", "", ""},
		} {
			got, ok := previewed[k]
			if !ok {
				t.Errorf("no gateway case is %s", k)
				continue
			}
			if want.Rule == "" {
				got.Rule = "" // an allow's winning rule is the permit's, which the case file pins
			}
			if got != want {
				t.Errorf("%s: Preview = %+v, want %+v", k, got, want)
			}
		}
	})

	// The decision-contract delta's three scenarios (AURO-107). AURO-89's locked
	// copy lists the seed's keys by hand, without the tools, so these read them
	// from the database.
	t.Run("the file decodes", func(t *testing.T) {
		version, cases := northwindCases(t)
		if version != 1 {
			t.Errorf("schema_version is %d, want 1", version)
		}
		if len(cases) < 8 {
			t.Errorf("%d cases, want at least 8", len(cases))
		}
		enum := func(name string) []string {
			return queryStrings(t, d, `SELECT unnest(enum_range(NULL::vocab.`+name+`))::text`)
		}
		entryPoints, actions, dataClasses, results := enum("entry_point"), enum("action"), enum("data_class"), enum("result")
		seen := map[string]bool{}
		for _, c := range cases {
			if c.Name == "" || seen[c.Name] {
				t.Errorf("the name %q is empty or used twice, want names unique", c.Name)
			}
			seen[c.Name] = true
			if c.EntryPoint != "" && !slices.Contains(entryPoints, c.EntryPoint) {
				t.Errorf("%q has entry_point %q, want one of %q", c.Name, c.EntryPoint, entryPoints)
			}
			if !slices.Contains(actions, c.Action) {
				t.Errorf("%q has action %q, want one of %q", c.Name, c.Action, actions)
			}
			for _, dc := range c.DataClasses {
				if !slices.Contains(dataClasses, dc) {
					t.Errorf("%q has data class %q, want one of %q", c.Name, dc, dataClasses)
				}
			}
			if !slices.Contains(results, c.Expect) {
				t.Errorf("%q expects %q, want one of %q", c.Name, c.Expect, results)
			}
		}
	})

	t.Run("every name is the seed's", func(t *testing.T) {
		keys := queryStrings(t, d, `
			SELECT type::text || ':' || key FROM registry.principal
			WHERE status = 'active' AND source IN ('declared', 'seeded') AND key IS NOT NULL
			UNION ALL
			SELECT type::text || ':' || key FROM registry.resource
			WHERE status = 'active' AND source IN ('declared', 'seeded') AND key IS NOT NULL`)
		for _, tool := range []string{"tool:case-system.update-case", "tool:case-system.search-cases", "tool:case-system.send-case-file"} {
			if !slices.Contains(keys, tool) {
				t.Errorf("the seed's keys %q have no %s", keys, tool)
			}
		}
		_, cases := northwindCases(t)
		checked := 0
		for _, c := range cases {
			if c.ReasonCode == "unknown_principal" || c.ReasonCode == "unknown_resource" {
				continue
			}
			checked++
			for field, value := range map[string]string{
				"principal": c.Principal, "on_behalf_of": c.OnBehalfOf, "resource": c.Resource, "routed_to": c.RoutedTo,
			} {
				if value == "" && (field == "on_behalf_of" || field == "routed_to") {
					continue
				}
				if !slices.Contains(keys, value) {
					t.Errorf("%q's %s is %q, want one of the seed's keys", c.Name, field, value)
				}
			}
		}
		if checked == 0 {
			t.Fatal("every case is about an unknown name, so this checked nothing")
		}
	})

	t.Run("every scene is covered", func(t *testing.T) {
		_, cases := northwindCases(t)
		gateway := func(c northwindCase) bool { return c.EntryPoint == "" || c.EntryPoint == "gateway" }
		scenes := map[string]func(northwindCase) bool{
			"a gateway allow with routed_to: model:model-y": func(c northwindCase) bool {
				return gateway(c) && c.Expect == "allow" && c.RoutedTo == "model:model-y"
			},
			"a gateway pending": func(c northwindCase) bool { return gateway(c) && c.Expect == "pending" },
			"a hook deny":       func(c northwindCase) bool { return c.EntryPoint == "hook" && c.Expect == "deny" },
			"a connect deny":    func(c northwindCase) bool { return c.EntryPoint == "connect" && c.Expect == "deny" },
			"a deny with reason_code: unknown_principal": func(c northwindCase) bool {
				return c.Expect == "deny" && c.ReasonCode == "unknown_principal"
			},
			"a deny with reason_code: unknown_resource": func(c northwindCase) bool {
				return c.Expect == "deny" && c.ReasonCode == "unknown_resource"
			},
		}
		for want, found := range scenes {
			if !slices.ContainsFunc(cases, found) {
				t.Errorf("no case is %s", want)
			}
		}
	})

	// The three staff AURO-185 added, who have no role.
	newStaff := []string{"sam.okafor", "lena.ortiz", "arjun.mehta"}

	t.Run("the seed and the realms name the same people", func(t *testing.T) {
		if got := queryStrings(t, d, `SELECT key FROM registry.principal
			WHERE type = 'person' AND status = 'active' ORDER BY key`); !slices.Equal(got, staff) {
			t.Fatalf("active people = %q, want %q", got, staff)
		}
		// The seed's issuer is the laptop's fallback, because dbtest sets no
		// auro.seed_issuer.
		const issuer = "http://127.0.0.1:8081/realms/auro"
		identities := queryStrings(t, d, `SELECT p.key || ' ' || i.issuer || ' ' || i.subject
			FROM registry.principal p JOIN registry.principal_identity i ON i.principal_id = p.id
			WHERE p.type = 'person' AND i.kind = 'oidc' ORDER BY p.key, i.subject`)
		for _, file := range realmFiles {
			ids := map[string]string{}
			var names []string
			for _, u := range realmUsers(t, file) {
				ids[u.Username] = u.ID
				names = append(names, u.Username)
			}
			slices.Sort(names)
			if !slices.Equal(names, staff) {
				t.Errorf("%s's users = %q, want exactly %q", file, names, staff)
			}
			var want []string
			for _, key := range staff {
				want = append(want, key+" "+issuer+" "+ids[key])
			}
			if !slices.Equal(identities, want) {
				t.Errorf("people's oidc identities = %q, want one each, with %s's user ids %q", identities, file, want)
			}
		}
	})

	t.Run("the new staff approve nothing", func(t *testing.T) {
		if got := queryStrings(t, d, `SELECT p.key || ' in ' || g.key FROM registry.group_member m
			JOIN registry.principal p ON p.id = m.principal_id
			JOIN registry."group" g ON g.id = m.group_id
			WHERE p.key = ANY($1)`, newStaff); len(got) != 0 {
			t.Errorf("group members %q, want none of %q", got, newStaff)
		}
		for _, file := range realmFiles {
			users := realmUsers(t, file)
			for _, key := range newStaff {
				i := slices.IndexFunc(users, func(u realmUser) bool { return u.Username == key })
				switch {
				case i < 0:
					t.Errorf("%s has no user %s", file, key)
				case len(users[i].RealmRoles) != 0:
					t.Errorf("%s gives %s the realm roles %q, want none", file, key, users[i].RealmRoles)
				}
			}
		}
	})
}

// seedOn seeds a new database with auro.seed_now set to clock, an RFC 3339 time.
// Seed opens a new connection, so it reads the database's setting.
func seedOn(t *testing.T, clock string) *dbtest.DB {
	t.Helper()
	d := dbtest.New(t)
	var name string
	if err := d.Pool.QueryRow(t.Context(), `SELECT current_database()::text`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	// ALTER DATABASE takes no parameters, so the clock goes through format().
	var stmt string
	if err := d.Pool.QueryRow(t.Context(), `SELECT format('ALTER DATABASE %I SET auro.seed_now = %L', $1::text, $2::text)`,
		name, clock).Scan(&stmt); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(t.Context(), stmt); err != nil {
		t.Fatal(err)
	}
	d.Seed(t)
	return d
}

// figures are design.md's two counting queries, one line per row, sorted.
// Decisions count as /decisions lists them: a superseded row doesn't count.
func figures(t *testing.T, d *dbtest.DB) []string {
	t.Helper()
	got := append(
		queryStrings(t, d, `SELECT d.entry_point || ' ' || d.result || ' ' || count(*)
			FROM decisions.decision d
			WHERE NOT EXISTS (SELECT FROM decisions.decision s WHERE s.supersedes_id = d.id)
			GROUP BY d.entry_point, d.result`),
		queryStrings(t, d, `SELECT 'approval ' || a.status || ' ' || count(*)
			FROM approvals.approval a GROUP BY a.status`)...)
	slices.Sort(got)
	return got
}

// ottawaDays is each Ottawa date of the decisions older than a day before the
// clock ($1): its weekday, 1 Monday to 7 Sunday, its count and its times.
const ottawaDays = `
	SELECT extract(isodow FROM local)::int AS dow, count(*)::int AS n,
	       string_agg(to_char(local, 'HH24:MI'), ' ' ORDER BY local) AS times, local::date AS day
	FROM (SELECT d.at AT TIME ZONE 'America/Toronto' AS local FROM decisions.decision d
	      WHERE d.at < $1::timestamptz - interval '1 day') rows
	GROUP BY local::date, extract(isodow FROM local)`

// TestNorthwindWeek holds the seeded week's shape (AURO-158): the Applicant
// helper's calls for Maya, Ottawa's working days, and figures that don't move
// with the day of the reset.
func TestNorthwindWeek(t *testing.T) {
	const demoClock, juneClock = "2026-12-01T00:30:00Z", "2027-06-03T09:00:00Z" // 19:30 on a Monday, 05:00 on a Thursday, in Ottawa
	demo, june := seedOn(t, demoClock), seedOn(t, juneClock)

	t.Run("the Applicant helper searches for Maya", func(t *testing.T) {
		var n int
		err := demo.Pool.QueryRow(t.Context(), `
			SELECT count(*) FROM decisions.decision d
			JOIN registry.principal a ON a.id = d.actor_id
			JOIN registry.principal p ON p.id = d.on_behalf_of_id
			JOIN registry.resource r ON r.id = d.resource_id
			JOIN registry.rule w ON w.id = d.winning_rule_id
			WHERE d.at < $1::timestamptz - interval '1 day' AND d.entry_point = 'gateway'
			  AND a.key = 'applicant-helper' AND p.key = 'maya.chen' AND d.action = 'call'
			  AND r.key = 'case-system.search-cases' AND d.result = 'allow'
			  AND w.key = 'applicant-helper-uses-case-tools'`, demoClock).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n < 3 {
			t.Errorf("%d of the Applicant helper's gateway searches for Maya are older than a day, want at least 3", n)
		}
	})

	t.Run("Maya's update is held and approved", func(t *testing.T) {
		got := queryStrings(t, demo, `
			SELECT concat_ws(' ', d.result, w.key, ap.status, j.key, m.key, ap.context ? 'reason',
			                 n.sent_at IS NOT NULL, ap.decided_at > held.at AND ap.decided_at < retry.at)
			FROM decisions.decision d
			JOIN registry.principal a ON a.id = d.actor_id
			JOIN registry.resource r ON r.id = d.resource_id
			JOIN registry.rule w ON w.id = d.winning_rule_id
			JOIN approvals.approval ap ON ap.id = d.approval_id
			JOIN decisions.decision held ON held.id = ap.pending_decision_id
			JOIN decisions.decision retry ON retry.approval_id = ap.id AND retry.result = 'allow'
			LEFT JOIN registry.principal j ON j.id = ap.decided_by_id
			LEFT JOIN registry.principal m ON m.id = ap.on_behalf_of_id
			LEFT JOIN approvals.notification n ON n.approval_id = ap.id AND n.channel = 'teams'
			WHERE a.key = 'applicant-helper' AND r.key = 'case-system.update-case'
			ORDER BY d.seq`)
		want := []string{
			"pending case-updates-need-approval approved jordan.blake maya.chen t t t",
			"allow applicant-helper-uses-case-tools approved jordan.blake maya.chen t t t",
		}
		if !slices.Equal(got, want) {
			t.Errorf("the Applicant helper's case updates are\n %q\nwant\n %q", got, want)
		}
		var tokens int
		err := demo.Pool.QueryRow(t.Context(), `
			SELECT count(*) FROM approvals.token`).Scan(&tokens)
		if err != nil {
			t.Fatal(err)
		}
		if tokens != 0 {
			t.Errorf("the seeded approvals have %d tokens, want none, or one lets a live update through without Jordan", tokens)
		}
	})

	t.Run("a working week in Ottawa", func(t *testing.T) {
		for clock, d := range map[string]*dbtest.DB{demoClock: demo, juneClock: june} {
			outside := queryStrings(t, d, `
				SELECT to_char(local, 'Dy YYYY-MM-DD HH24:MI')
				FROM (SELECT d.at AT TIME ZONE 'America/Toronto' AS local FROM decisions.decision d
				      WHERE d.at < $1::timestamptz - interval '1 day') rows
				WHERE local::time NOT BETWEEN '09:00' AND '17:00' OR extract(isodow FROM local) = 7`, clock)
			if len(outside) > 0 {
				t.Errorf("with the clock at %s, these rows fall outside 09:00 to 17:00 or on a Sunday in Ottawa: %q", clock, outside)
			}
			var shaped bool
			err := d.Pool.QueryRow(t.Context(), `
				WITH days AS (`+ottawaDays+`)
				SELECT coalesce((SELECT max(n) FROM days WHERE dow = 6), 0) < (SELECT min(n) FROM days WHERE dow < 6)
				   AND (SELECT count(DISTINCT n) FROM days) >= 3
				   AND (SELECT count(DISTINCT times) FROM days) = (SELECT count(*) FROM days)`, clock).Scan(&shaped)
			if err != nil {
				t.Fatal(err)
			}
			if !shaped {
				t.Errorf("with the clock at %s, want each Saturday quieter than any weekday, at least three daily counts and no two days at the same times, got %q",
					clock, queryStrings(t, d, `SELECT day || ' (' || dow || ') ' || n || ': ' || times FROM (`+ottawaDays+`) days ORDER BY day`, clock))
			}
		}
	})

	sunday := seedOn(t, "2026-11-29T13:00:00Z") // 08:00 on a Sunday in Ottawa

	t.Run("a reset on a Sunday morning", func(t *testing.T) {
		var oldestInTime, covered bool
		err := sunday.Pool.QueryRow(t.Context(), `
			SELECT min(d.at) <= '2026-11-23T13:00:00Z',
			       (SELECT bool_and(p.period_start <= (min(d.at) AT TIME ZONE 'UTC')::date) FROM evidence.pack p WHERE p.status = 'ready')
			FROM decisions.decision d`).Scan(&oldestInTime, &covered)
		if err != nil {
			t.Fatal(err)
		}
		if !oldestInTime || !covered {
			t.Errorf("the oldest decision is at or before 2026-11-23T13:00:00Z: %t, and the ready pack covers its day: %t; want both", oldestInTime, covered)
		}
	})

	t.Run("the same figures on any weekday", func(t *testing.T) {
		want := []string{
			"approval approved 5", "approval denied 1", "approval pending 1",
			"connect allow 3", "connect deny 4",
			"gateway allow 24", "gateway deny 2", "gateway pending 7",
			"hook allow 5", "hook deny 2",
		}
		for clock, d := range map[string]*dbtest.DB{
			"2026-11-29T13:00:00Z": sunday,
			"2026-11-30T15:00:00Z": seedOn(t, "2026-11-30T15:00:00Z"), // a Monday
			"2026-11-27T15:00:00Z": seedOn(t, "2026-11-27T15:00:00Z"), // a Friday
		} {
			if got := figures(t, d); !slices.Equal(got, want) {
				t.Errorf("with the clock at %s, the figures are\n %q\nwant design.md's\n %q", clock, got, want)
			}
		}
		// The pack prints the same figures, so a change to the week can't leave it stale.
		pdf, err := os.ReadFile(filepath.Join("..", "..", "demo", "northwind", "evidence", "northwind", "policy-evidence-pack-2.pdf"))
		if err != nil {
			t.Fatal(err)
		}
		n := map[string]string{}
		for _, f := range want {
			i := strings.LastIndex(f, " ")
			n[f[:i]] = f[i+1:]
		}
		rows := []string{
			fmt.Sprintf(`\(Auro gateway\) Tj\n.*\(%s\) Tj\n.*\(%s\) Tj\n.*\(%s\) Tj\n`, n["gateway allow"], n["gateway deny"], n["gateway pending"]),
			fmt.Sprintf(`\(Live hook\) Tj\n.*\(%s\) Tj\n.*\(%s\) Tj\n.*\(0\) Tj\n`, n["hook allow"], n["hook deny"]),
			fmt.Sprintf(`\(Activity check\) Tj\n.*\(%s\) Tj\n.*\(%s\) Tj\n.*\(0\) Tj\n`, n["connect allow"], n["connect deny"]),
			fmt.Sprintf(`\(Approvals requested: 7\. Approved: %s\. Denied: %s\. Pending: %s\.\) Tj`,
				n["approval approved"], n["approval denied"], n["approval pending"]),
		}
		for _, row := range rows {
			if !regexp.MustCompile(row).Match(pdf) {
				t.Errorf("the evidence pack doesn't print %s; run demo/northwind/evidence-pack.py with the new figures", row)
			}
		}
	})

	t.Run("the same week on every reset", func(t *testing.T) {
		const rows = `SELECT id::text || ' ' || at::text FROM decisions.decision ORDER BY id`
		if a, b := queryStrings(t, demo, rows), queryStrings(t, seedOn(t, demoClock), rows); !slices.Equal(a, b) {
			t.Errorf("two seeds on one clock differ: %d and %d decisions", len(a), len(b))
		}
	})

	t.Run("Copilot reads for six people", func(t *testing.T) {
		// Each read's last word, as /decisions lists it: the confirmed row, not
		// the provisional one it supersedes.
		reads := queryStrings(t, demo, `
			SELECT concat_ws(' ', p.key, r.key, d.result, d.data_classes::text)
			FROM decisions.decision d
			JOIN registry.principal p ON p.id = d.on_behalf_of_id
			JOIN registry.resource r ON r.id = d.resource_id
			WHERE d.entry_point = 'connect' AND d.at < $1::timestamptz - interval '1 day'
			  AND NOT EXISTS (SELECT FROM decisions.decision s WHERE s.supersedes_id = d.id)
			ORDER BY p.key`, demoClock)
		var people []string
		resources := map[string]bool{}
		var flagged, allowed int
		for _, read := range reads {
			f := strings.Fields(read) // person, resource, result, data classes
			people = append(people, f[0])
			resources[f[1]] = true
			switch {
			case f[2] == "deny" && slices.Contains(strings.Split(strings.Trim(f[3], "{}"), ","), "pii"):
				flagged++
			case f[2] == "allow" && f[3] == "{internal}":
				allowed++
			}
		}
		if !slices.Equal(people, staff) || len(resources) < 3 || flagged != 3 || allowed != 3 {
			t.Errorf("Copilot's reads older than a day are %q; want one for each of %q, on at least 3 resources, 3 denied with pii and 3 allowed with only internal",
				reads, staff)
		}
	})

	t.Run("a residency deny", func(t *testing.T) {
		const reason = "Blocked by pii-stays-in-canada in approved-models: Personal information goes only to models hosted in Canada."
		stored := queryStrings(t, demo, `
			SELECT concat_ws(' | ', d.action, r.key, d.data_classes::text, d.on_behalf_of_id IS NULL, d.routed_to_id IS NULL,
			                 w.key, d.reason)
			FROM decisions.decision d
			JOIN registry.principal a ON a.id = d.actor_id
			JOIN registry.resource r ON r.id = d.resource_id
			LEFT JOIN registry.rule w ON w.id = d.winning_rule_id
			WHERE d.entry_point = 'gateway' AND d.result = 'deny' AND a.key = 'intake-agent'`)
		if want := "invoke | model-e | {pii} | t | t | pii-stays-in-canada | " + reason; len(stored) != 1 || stored[0] != want {
			t.Errorf("the intake agent's gateway denies are %q, want exactly %q", stored, want)
		}

		// The seeded rules decide the same call the same way, so a live call
		// would make the same row.
		s, err := policy.Build(mustReadRuleset(t, demo))
		if err != nil {
			t.Fatal(err)
		}
		dec := s.Evaluate(policy.Call{
			EntryPoint: policy.EntryPointGateway, Actor: policy.Ref{Type: "agent", Key: "intake-agent"},
			Action: "invoke", Resource: policy.Ref{Type: "model", Key: "model-e"}, DataClasses: []policy.DataClass{"pii"},
		})
		if dec.Result != policy.ResultDeny || dec.ReasonCode != policy.ReasonForbidden ||
			dec.Winning.Rule != "pii-stays-in-canada" || dec.Reason != reason {
			t.Errorf("Evaluate = %s %s, winning %q, reason %q; want deny forbidden, winning pii-stays-in-canada, reason %q",
				dec.Result, dec.ReasonCode, dec.Winning.Rule, dec.Reason, reason)
		}
	})
}
