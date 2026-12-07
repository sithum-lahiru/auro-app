package repo_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
)

// fixture reads a testdata repo into a MapFS, so a case can change it.
func fixture(t *testing.T, name string) fstest.MapFS {
	t.Helper()
	root := os.DirFS("testdata/" + name)
	m := fstest.MapFS{}
	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(root, p)
		m[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func load(t *testing.T, auro, client fstest.MapFS) (repo.Repo, []string) {
	t.Helper()
	r, warnings, err := repo.Load(auro, client)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return r, warnings
}

func TestLoad(t *testing.T) {
	r, warnings := load(t, fixture(t, "auro"), fixture(t, "client"))
	if len(warnings) != 0 {
		t.Errorf("warnings %q, want none: other files are ignored", warnings)
	}

	t.Run("each rule's fields", func(t *testing.T) {
		want := map[string]repo.Rule{
			"no-export-by-vendor-agents": {Origin: repo.OriginAuro, Action: "export", Effect: "deny", Description: "A vendor agent may not export.",
				Source: "@id(\"no-export-by-vendor-agents\")\n@rule(\"A vendor agent may not export.\")\nforbid (principal is vendor_agent, action == Action::\"export\", resource is data_source);"},
			"case-writes-need-approval": {Origin: repo.OriginAuro, Action: "write", Effect: "require_approval", Description: "An agent's case write waits for a person's approval."},
			"pii-to-approved-model":     {Origin: repo.OriginAuro, Action: "invoke", Effect: "route", Description: "Personal information goes to an approved model."},
			"staff-use-models":          {Origin: repo.OriginCustom, Action: "invoke", Effect: "allow", Description: "Staff may use models."},
		}
		if len(r.Rules) != len(want) {
			t.Fatalf("%d rules, want %d", len(r.Rules), len(want))
		}
		for key, w := range want {
			got := r.Rules[key]
			if got.Key != key || got.Origin != w.Origin || got.Action != w.Action || got.Effect != w.Effect || got.Description != w.Description {
				t.Errorf("%s: got %+v, want %+v", key, got, w)
			}
			if w.Source != "" && got.Source != w.Source {
				t.Errorf("%s: source %q, want %q, with no comment line", key, got.Source, w.Source)
			}
			if strings.Contains(got.Source, "//") {
				t.Errorf("%s: source keeps a comment: %q", key, got.Source)
			}
			if got.Hash != repo.Hash(got.Source) || len(got.Hash) != 64 {
				t.Errorf("%s: hash %q isn't Hash(Source)", key, got.Hash)
			}
		}
	})

	t.Run("a comment-only edit changes no hash", func(t *testing.T) {
		auro := fixture(t, "auro")
		f := auro["rules/no-export-by-vendor-agents.cedar"]
		f.Data = append([]byte("// One more line of rationale.\n"), f.Data...)
		f.Data = []byte(strings.Replace(string(f.Data), "\nforbid", "\n  // A note inside the rule.\nforbid", 1))
		edited, _ := load(t, auro, fixture(t, "client"))
		if got, want := edited.Rules["no-export-by-vendor-agents"].Hash, r.Rules["no-export-by-vendor-agents"].Hash; got != want {
			t.Errorf("hash %s, want %s", got, want)
		}
	})

	t.Run("each policy", func(t *testing.T) {
		starter := r.Policies["starter"]
		if starter.Origin != repo.OriginAuro || starter.Name != "Starter" || starter.Version != "0.1.0" || starter.BaseVersion != "0.1.0" ||
			!slices.Equal(starter.MapsTo, []string{"Privacy Act"}) || starter.Status != repo.StatusActive ||
			!slices.Equal(starter.Rules, []string{"no-export-by-vendor-agents", "case-writes-need-approval"}) ||
			!slices.Equal(starter.Scope["principal_type"], []string{"agent", "vendor_agent"}) || len(starter.Scope) != 1 {
			t.Errorf("starter: %+v", starter)
		}
		access := r.Policies["client-access"]
		if access.Origin != repo.OriginCustom || access.BaseVersion != "" || access.Status != repo.StatusActive || len(access.Scope) != 0 {
			t.Errorf("client-access: %+v", access)
		}
	})

	t.Run("rows for Build", func(t *testing.T) {
		got := r.RuleRows()
		want := []policy.RuleRow{
			{Key: "staff-use-models", Policy: "client-access"},
			{Key: "no-export-by-vendor-agents", Policy: "client-access"},
			{Key: "pii-to-approved-model", Policy: "models"},
			{Key: "no-export-by-vendor-agents", Policy: "starter"},
			{Key: "case-writes-need-approval", Policy: "starter"},
		}
		if len(got) != len(want) {
			t.Fatalf("rows %+v, want %+v", got, want)
		}
		for i := range want {
			if got[i].Key != want[i].Key || got[i].Policy != want[i].Policy || got[i].Version != "0.1.0" || got[i].Source != r.Rules[want[i].Key].Source {
				t.Errorf("row %d: %+v, want %+v", i, got[i], want[i])
			}
		}
		scopes := r.ScopeRows()
		wantScopes := []policy.ScopeRow{{Policy: "starter", Kind: "principal_type", Value: "agent"}, {Policy: "starter", Kind: "principal_type", Value: "vendor_agent"}}
		if !slices.Equal(scopes, wantScopes) {
			t.Errorf("scopes %+v, want %+v", scopes, wantScopes)
		}
	})
}

func TestLoadAuroAlone(t *testing.T) {
	r, warnings, err := repo.Load(fixture(t, "auro"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range r.Policies {
		if p.Status != repo.StatusActive {
			t.Errorf("%s is %s, want active: Auro's repo alone applies every default", p.Key, p.Status)
		}
	}
	if len(warnings) != 0 {
		t.Errorf("warnings %q", warnings)
	}
}

func TestLoadPins(t *testing.T) {
	t.Run("an unpinned default", func(t *testing.T) {
		client := fixture(t, "client")
		client["defaults.yaml"].Data = []byte("schema_version: 1\ndefaults:\n  starter: 0.1.0\n")
		r, _ := load(t, fixture(t, "auro"), client)
		if s := r.Policies["models"].Status; s != repo.StatusNotApplied {
			t.Errorf("models is %s, want not_applied", s)
		}
		for _, row := range r.RuleRows() {
			if row.Key == "pii-to-approved-model" {
				t.Errorf("RuleRows holds %s from a default no client applies", row.Key)
			}
		}
	})

	t.Run("no defaults.yaml", func(t *testing.T) {
		client := fixture(t, "client")
		delete(client, "defaults.yaml")
		r, warnings := load(t, fixture(t, "auro"), client)
		if r.Policies["starter"].Status != repo.StatusNotApplied || r.Policies["models"].Status != repo.StatusNotApplied {
			t.Errorf("defaults applied with no defaults.yaml: %+v", r.Policies)
		}
		if len(warnings) != 1 || !strings.Contains(warnings[0], "defaults.yaml") {
			t.Errorf("warnings %q, want one naming defaults.yaml", warnings)
		}
	})
}

func TestLoadWarnsOfARuleInNoPolicy(t *testing.T) {
	client := fixture(t, "client")
	client["rules/unused.cedar"] = &fstest.MapFile{Data: []byte("@id(\"unused\")\n@rule(\"Unused.\")\npermit (principal, action, resource);\n")}
	_, warnings := load(t, fixture(t, "auro"), client)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "unused") {
		t.Errorf("warnings %q, want one naming unused", warnings)
	}
}

func TestLoadRefuses(t *testing.T) {
	cases := []struct {
		name   string
		change func(auro, client fstest.MapFS)
		file   string
	}{
		{"a rule file holding two policies", func(_, c fstest.MapFS) {
			f := c["rules/staff-use-models.cedar"]
			f.Data = append(f.Data, []byte("@id(\"staff-use-models\")\n@rule(\"Again.\")\npermit (principal, action, resource);\n")...)
		}, "rules/staff-use-models.cedar"},
		{"a rule file holding none", func(_, c fstest.MapFS) {
			c["rules/staff-use-models.cedar"].Data = []byte("// nothing\n")
		}, "rules/staff-use-models.cedar"},
		{"an @id that isn't the file name", func(_, c fstest.MapFS) {
			c["rules/other.cedar"] = &fstest.MapFile{Data: []byte("@id(\"different\")\n@rule(\"X.\")\npermit (principal, action, resource);\n")}
		}, "rules/other.cedar"},
		{"a rule with no @rule", func(_, c fstest.MapFS) {
			replace(c, "rules/staff-use-models.cedar", "@rule(\"Staff may use models.\")\n", "")
		}, "rules/staff-use-models.cedar"},
		{"a mistyped @outcome", func(a, _ fstest.MapFS) {
			replace(a, "rules/case-writes-need-approval.cedar", `@outcome("pending")`, `@outcome("pendng")`)
		}, "rules/case-writes-need-approval.cedar"},
		{"an @outcome on a permit", func(_, c fstest.MapFS) {
			replace(c, "rules/staff-use-models.cedar", "permit", "@outcome(\"pending\")\npermit")
		}, "rules/staff-use-models.cedar"},
		{"a route with no @route_to", func(a, _ fstest.MapFS) {
			replace(a, "rules/pii-to-approved-model.cedar", "@route_to(\"model-x\")\n", "")
		}, "rules/pii-to-approved-model.cedar"},
		{"an @route_to with no route", func(a, _ fstest.MapFS) {
			replace(a, "rules/case-writes-need-approval.cedar", `@outcome("pending")`, `@outcome("pending")`+"\n@route_to(\"model-x\")")
		}, "rules/case-writes-need-approval.cedar"},
		{"a rule file whose name isn't a key", func(_, c fstest.MapFS) {
			c["rules/My Rule.cedar"] = &fstest.MapFile{Data: []byte("@id(\"My Rule\")\n@rule(\"X.\")\npermit (principal, action, resource);\n")}
		}, "rules/My Rule.cedar"},
		{"a second YAML document", func(_, c fstest.MapFS) {
			f := c["policies/client-access.yaml"]
			f.Data = append(f.Data, []byte("---\nowner: someone\nrules: [no-such-rule]\n")...)
		}, "policies/client-access.yaml"},
		{"a rule that doesn't parse", func(_, c fstest.MapFS) {
			c["rules/staff-use-models.cedar"].Data = []byte("@id(\"staff-use-models\")\npermit (\n")
		}, "rules/staff-use-models.cedar"},
		{"a policy naming a rule no repo holds", func(_, c fstest.MapFS) {
			replace(c, "policies/client-access.yaml", "  - staff-use-models\n", "  - no-such-rule\n")
		}, "policies/client-access.yaml"},
		{"a rule named twice", func(_, c fstest.MapFS) {
			replace(c, "policies/client-access.yaml", "  - staff-use-models\n", "  - staff-use-models\n  - staff-use-models\n")
		}, "policies/client-access.yaml"},
		{"a client rule taking an Auro rule's key", func(_, c fstest.MapFS) {
			c["rules/pii-to-approved-model.cedar"] = &fstest.MapFile{Data: []byte("@id(\"pii-to-approved-model\")\n@rule(\"Mine.\")\npermit (principal, action, resource);\n")}
		}, "rules/pii-to-approved-model.cedar"},
		{"a client policy taking an Auro policy's key", func(_, c fstest.MapFS) {
			c["policies/starter.yaml"] = &fstest.MapFile{Data: []byte("schema_version: 1\nkey: starter\nname: Mine\nversion: 0.1.0\nrules: [staff-use-models]\n")}
		}, "policies/starter.yaml"},
		{"an unknown principal_type", func(a, _ fstest.MapFS) {
			replace(a, "policies/starter.yaml", "[agent, vendor_agent]", "[robot]")
		}, "policies/starter.yaml"},
		{"an unknown field", func(_, c fstest.MapFS) {
			replace(c, "policies/client-access.yaml", "name: Client access\n", "name: Client access\nowner: someone\n")
		}, "policies/client-access.yaml"},
		{"a version that isn't semver", func(_, c fstest.MapFS) {
			replace(c, "policies/client-access.yaml", "version: 0.1.0\n", "version: one\n")
		}, "policies/client-access.yaml"},
		{"a key that isn't the file name", func(_, c fstest.MapFS) {
			replace(c, "policies/client-access.yaml", "key: client-access\n", "key: client-other\n")
		}, "policies/client-access.yaml"},
		{"a pin naming no Auro default", func(_, c fstest.MapFS) {
			replace(c, "defaults.yaml", "  models: 0.1.0\n", "  models: 0.1.0\n  no-such-default: 0.1.0\n")
		}, "defaults.yaml"},
		{"a pin naming a client policy", func(_, c fstest.MapFS) {
			replace(c, "defaults.yaml", "  models: 0.1.0\n", "  models: 0.1.0\n  client-access: 0.1.0\n")
		}, "defaults.yaml"},
		{"a pin at a version packs/ doesn't ship", func(_, c fstest.MapFS) {
			replace(c, "defaults.yaml", "starter: 0.1.0", "starter: 0.2.0")
		}, "defaults.yaml"},
		{"a defaults.yaml that fails its schema", func(_, c fstest.MapFS) {
			replace(c, "defaults.yaml", "schema_version: 1\n", "schema_version: 1\nowner: someone\n")
		}, "defaults.yaml"},
		{"a file over the size limit", func(_, c fstest.MapFS) {
			f := c["rules/staff-use-models.cedar"]
			f.Data = append(f.Data, []byte("//"+strings.Repeat(" ", 1<<20))...)
		}, "rules/staff-use-models.cedar"},
		{"a policy file named .yml", func(_, c fstest.MapFS) {
			c["policies/extra.yml"] = c["policies/client-access.yaml"]
		}, "policies/extra.yml"},
		{"a rule file named .CEDAR", func(_, c fstest.MapFS) {
			c["rules/extra.CEDAR"] = c["rules/staff-use-models.cedar"]
		}, "rules/extra.CEDAR"},
		{"defaults.yaml named defaults.yml", func(_, c fstest.MapFS) {
			c["defaults.yml"] = c["defaults.yaml"]
			delete(c, "defaults.yaml")
		}, "defaults.yml"},
		{"defaults.yaml named Defaults.yaml", func(_, c fstest.MapFS) {
			c["Defaults.yaml"] = c["defaults.yaml"]
			delete(c, "defaults.yaml")
		}, "Defaults.yaml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			auro, client := fixture(t, "auro"), fixture(t, "client")
			tc.change(auro, client)
			r, warnings, err := repo.Load(auro, client)
			if !errors.Is(err, policy.ErrRefused) {
				t.Fatalf("err %v, want one wrapping policy.ErrRefused", err)
			}
			if !strings.Contains(err.Error(), tc.file) {
				t.Errorf("err %q doesn't name %s", err, tc.file)
			}
			if r.Rules != nil || r.Policies != nil || warnings != nil {
				t.Errorf("a refused set returned %+v and %q, want nothing", r, warnings)
			}
		})
	}
}

func replace(m fstest.MapFS, file, old, new string) {
	f := m[file]
	if !strings.Contains(string(f.Data), old) {
		panic(file + " doesn't hold " + old)
	}
	f.Data = []byte(strings.Replace(string(f.Data), old, new, 1))
}

// unlistable is a repo with one folder that can't be listed, as a folder
// without read permission is, on any OS. Its files can still be opened.
type unlistable struct {
	fs.FS
	dir string
}

func (u unlistable) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == u.dir {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrPermission}
	}
	return fs.ReadDir(u.FS, name)
}

func TestLoadRefusesARepoItCantRead(t *testing.T) {
	cases := []struct {
		name         string
		auro, client fs.FS
		want         string
	}{
		{"a root that isn't there", os.DirFS("testdata/no-such-folder"), nil, "packs"},
		{"a mistyped client root", fixture(t, "auro"), os.DirFS("testdata/cleint"), "client repo"},
		{"a policies/ folder that can't be listed", unlistable{fixture(t, "auro"), "policies"}, nil, "policies/"},
		{"a client root that can't be listed, with defaults.yml", fixture(t, "auro"), unlistable{misnamedPins(t), "."}, "client repo can't be listed"},
		{"a root with no rules/, policies/ or defaults.yaml", fixture(t, "auro"), fstest.MapFS{"README.md": {Data: []byte("# notes\n")}}, "client repo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clients := []fs.FS{}
			if tc.client != nil {
				clients = append(clients, tc.client)
			}
			r, _, err := repo.Load(tc.auro, clients...)
			if !errors.Is(err, policy.ErrRefused) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err %v, want a refusal naming %s", err, tc.want)
			}
			if r.Rules != nil || r.Policies != nil {
				t.Errorf("a refused set returned %+v", r)
			}
		})
	}
}

func TestLoadTakesAClientWithOnlyPins(t *testing.T) {
	client := fstest.MapFS{"defaults.yaml": fixture(t, "client")["defaults.yaml"]}
	r, _ := load(t, fixture(t, "auro"), client)
	if len(r.Policies) != 2 || r.Policies["starter"].Status != repo.StatusActive {
		t.Errorf("a client that only pins defaults: %+v", r.Policies)
	}
}

func TestLoadIgnoresLineEndings(t *testing.T) {
	lf, _ := load(t, fixture(t, "auro"), fixture(t, "client"))
	auro := fixture(t, "auro")
	for name, f := range auro {
		f.Data = []byte(strings.ReplaceAll(string(f.Data), "\n", "\r\n"))
		auro[name] = f
	}
	crlf, _ := load(t, auro, fixture(t, "client"))
	for key, rule := range lf.Rules {
		if got := crlf.Rules[key]; got.Source != rule.Source || got.Hash != rule.Hash {
			t.Errorf("%s with CRLF: source %q and hash %s, want %q and %s", key, got.Source, got.Hash, rule.Source, rule.Hash)
		}
	}
}

// ScopeRows leaves out a default no client applies, as RuleRows does, and
// sorts a scope's values whatever order the file gives them in.
func TestScopeRowsHoldOnlyActivePolicies(t *testing.T) {
	client := fixture(t, "client")
	// starter holds the fixtures' one scope, so pin only models.
	client["defaults.yaml"].Data = []byte("schema_version: 1\ndefaults:\n  models: 0.1.0\n")
	replace(client, "policies/client-access.yaml", "rules:\n", "scope:\n  principal_type: [person, agent]\nrules:\n")
	r, _ := load(t, fixture(t, "auro"), client)
	if s := r.Policies["starter"].Status; s != repo.StatusNotApplied {
		t.Fatalf("setup: starter is %s, want not_applied", s)
	}
	want := []policy.ScopeRow{
		{Policy: "client-access", Kind: "principal_type", Value: "agent"},
		{Policy: "client-access", Kind: "principal_type", Value: "person"},
	}
	if got := r.ScopeRows(); !slices.Equal(got, want) {
		t.Errorf("scopes %+v, want %+v", got, want)
	}
}

// misnamedPins is the client fixture with defaults.yaml named defaults.yml.
func misnamedPins(t *testing.T) fstest.MapFS {
	c := fixture(t, "client")
	c["defaults.yml"] = c["defaults.yaml"]
	delete(c, "defaults.yaml")
	return c
}
