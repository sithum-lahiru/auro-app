//go:build acceptance

package testpolicyapply

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The policies the seed holds, by key: Auro's two defaults, which the CLI
// carries, and Northwind's own.
const (
	northwindPolicy = "northwind-access"
	starterPolicy   = "privacy-act-starter"
	modelsPolicy    = "approved-models"
)

// auroDefaults are the defaults a client's defaults.yaml can pin.
var auroDefaults = []string{starterPolicy, modelsPolicy}

// The rules of northwind-access the scenarios name, and the one a scenario adds.
const (
	leakRule    = "case-files-stay-in-the-agency" // a forbid
	financeRule = "finance-reads"                 // a permit for the finance-leads group
	staffRule   = "staff-use-models"              // a permit that names no registry row
	sundayRule  = "staff-read-payroll-on-sundays"

	// sundayPurpose is a purpose no Northwind case states, so no case meets
	// sundayRule's condition.
	sundayPurpose = "sunday_payroll_review"
)

func rulePath(key string) string   { return "rules/" + key + ".cedar" }
func policyPath(key string) string { return "policies/" + key + ".yaml" }

// northwindSource is demo/northwind/policy/ in the repository. Tests never
// write to it.
func northwindSource(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(root(t), filepath.FromSlash(northwindPolicyPath))
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("%s is not a folder (%v), want Northwind's policy repo", northwindPolicyPath, err)
	}
	return dir
}

// northwindRepo is a copy of demo/northwind/policy/ in a temp folder.
func northwindRepo(t *testing.T) string {
	t.Helper()
	src := northwindSource(t)
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copy %s: %v", northwindPolicyPath, err)
	}
	return dst
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func write(t *testing.T, dir, rel, text string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("make the folder of %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func remove(t *testing.T, dir, rel string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("delete %s: %v", rel, err)
	}
}

// The Cedar clauses the tests add to a rule. The first two change a rule's text
// and nothing it decides. The third reads an attribute no entity in the Cedar
// schema declares. The last holds for no Northwind case.
const (
	clauseTrue        = `when { true }`
	clauseNotFalse    = `unless { false }`
	clauseNoAttribute = `when { principal.no_such_attribute == "northwind" }`
	clauseSunday      = `when { context.purpose == "` + sundayPurpose + `" }`
)

// withClause is a rule file's Cedar with one more condition before the
// semicolon that ends its policy. A policy takes any number of conditions, so
// the rule keeps its annotations, its effect, its scope and its own conditions.
// The semicolon ends the file's last line of code: whole-line comments and
// blank lines may follow it, and a comment may follow it on its own line. All
// of them stay where they are.
func withClause(t *testing.T, text, clause string) string {
	t.Helper()
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if trimmed := strings.TrimSpace(lines[i]); trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		code := lines[i][:codeEnd(lines[i])]
		end := strings.LastIndex(code, ";")
		if end < 0 || strings.TrimSpace(code[end+1:]) != "" {
			break
		}
		lines[i] = lines[i][:end] + " " + clause + lines[i][end:]
		return strings.Join(lines, "\n")
	}
	t.Fatalf("setup: the rule file's last line of code doesn't end with its policy's semicolon:\n%s", text)
	return ""
}

// codeEnd is where a line's code ends: at the first // outside a string, or at
// the line's end.
func codeEnd(line string) int {
	inString := false
	for i := 0; i < len(line); i++ {
		switch {
		case inString && line[i] == '\\':
			i++
		case line[i] == '"':
			inString = !inString
		case !inString && strings.HasPrefix(line[i:], "//"):
			return i
		}
	}
	return len(line)
}

// ruleSource is a rule file's source as AURO-74 defines it, which is what
// registry.rule.condition holds: the file from its first annotation to the end,
// less whole-line comments. A comment after code on the same line stays.
func ruleSource(text string) string {
	lines := strings.Split(text, "\n")
	start := 0
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "@") {
			start = i
			break
		}
	}
	kept := make([]string, 0, len(lines)-start)
	for _, line := range lines[start:] {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// addClause adds a condition to the rule file in dir, and returns the file's
// new text.
func addClause(t *testing.T, dir, key, clause string) string {
	t.Helper()
	text := withClause(t, read(t, dir, rulePath(key)), clause)
	write(t, dir, rulePath(key), text)
	return text
}

// squash is text without its whitespace, for comparing Cedar however it is
// spaced.
func squash(text string) string {
	return strings.Join(strings.Fields(text), "")
}

var forbidEffect = regexp.MustCompile(`(?m)^(\s*)forbid(\s*\()`)

// forbidToPermit changes the rule file's forbid to permit, and fails the test
// unless the file holds exactly one.
func forbidToPermit(t *testing.T, dir, key string) {
	t.Helper()
	text := read(t, dir, rulePath(key))
	if n := len(forbidEffect.FindAllStringIndex(text, -1)); n != 1 {
		t.Fatalf("setup: %s holds %d lines starting a forbid, want 1:\n%s", rulePath(key), n, text)
	}
	write(t, dir, rulePath(key), forbidEffect.ReplaceAllString(text, "${1}permit${2}"))
}

// addSundayRule adds rules/staff-read-payroll-on-sundays.cedar to dir and to
// northwind-access's rules. It is Northwind's own forbid under the new key, so
// it follows whatever a rule file must, with one more condition: a purpose no
// Northwind case states.
func addSundayRule(t *testing.T, dir string) {
	t.Helper()
	text := strings.ReplaceAll(read(t, dir, rulePath(leakRule)), leakRule, sundayRule)
	if !forbidEffect.MatchString(text) {
		t.Fatalf("setup: %s is not a forbid:\n%s", rulePath(leakRule), text)
	}
	write(t, dir, rulePath(sundayRule), withClause(t, text, clauseSunday))
	addRuleToPolicy(t, dir, northwindPolicy, sundayRule)
}

// The policy files and defaults.yaml are AURO-74's formats, which this plan
// doesn't hold. So the tests change them as YAML trees, and lean only on what
// the plan says of them: a policy file lists its rules' keys, northwind-access
// holds finance-reads, a scope gives each kind a list of values, and
// defaults.yaml names each default it pins.

func loadYAML(t *testing.T, dir, rel string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(read(t, dir, rel)), &doc); err != nil {
		t.Fatalf("%s is not YAML: %v", rel, err)
	}
	return &doc
}

func saveYAML(t *testing.T, dir, rel string, doc *yaml.Node) {
	t.Helper()
	data, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("encode %s: %v", rel, err)
	}
	write(t, dir, rel, string(data))
}

// top is the mapping a YAML file holds.
func top(t *testing.T, doc *yaml.Node, rel string) *yaml.Node {
	t.Helper()
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		t.Fatalf("setup: %s is not one YAML mapping", rel)
	}
	return doc.Content[0]
}

func scalar(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Kind == yaml.ScalarNode && m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func deleteMapKey(m *yaml.Node, key string) {
	kept := make([]*yaml.Node, 0, len(m.Content))
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Kind == yaml.ScalarNode && m.Content[i].Value == key {
			continue
		}
		kept = append(kept, m.Content[i], m.Content[i+1])
	}
	m.Content = kept
}

// seqHolding is the first sequence under n with value among its items.
func seqHolding(n *yaml.Node, value string) *yaml.Node {
	if n.Kind == yaml.SequenceNode {
		for _, item := range n.Content {
			if item.Kind == yaml.ScalarNode && item.Value == value {
				return n
			}
		}
	}
	for _, child := range n.Content {
		if found := seqHolding(child, value); found != nil {
			return found
		}
	}
	return nil
}

// dropItems removes value from every sequence under n, and returns how many
// items it removed.
func dropItems(n *yaml.Node, value string) int {
	removed := 0
	if n.Kind == yaml.SequenceNode {
		kept := make([]*yaml.Node, 0, len(n.Content))
		for _, item := range n.Content {
			if item.Kind == yaml.ScalarNode && item.Value == value {
				removed++
				continue
			}
			kept = append(kept, item)
		}
		n.Content = kept
	}
	for _, child := range n.Content {
		removed += dropItems(child, value)
	}
	return removed
}

// replaceScalars gives every scalar under n that is exactly from the value to.
func replaceScalars(n *yaml.Node, from, to string) {
	if n.Kind == yaml.ScalarNode && n.Value == from {
		n.Value = to
	}
	for _, child := range n.Content {
		replaceScalars(child, from, to)
	}
}

// policyRules is the list of rule keys in a policy file: the sequence that
// holds member, a rule the plan says the policy holds.
func policyRules(t *testing.T, doc *yaml.Node, rel, member string) *yaml.Node {
	t.Helper()
	rules := seqHolding(doc, member)
	if rules == nil {
		t.Fatalf("setup: %s has no list holding %s, want its rules as a list of keys", rel, member)
	}
	return rules
}

// addRuleToPolicy adds key to the end of the policy's rules, in dir.
func addRuleToPolicy(t *testing.T, dir, policy, key string) {
	t.Helper()
	rel := policyPath(policy)
	doc := loadYAML(t, dir, rel)
	rules := policyRules(t, doc, rel, financeRule)
	rules.Content = append(rules.Content, scalar(key))
	saveYAML(t, dir, rel, doc)
}

// removeRuleFromPolicy takes key out of the policy's rules, in dir.
func removeRuleFromPolicy(t *testing.T, dir, policy, key string) {
	t.Helper()
	rel := policyPath(policy)
	doc := loadYAML(t, dir, rel)
	if n := dropItems(doc, key); n != 1 {
		t.Fatalf("setup: %s lists %s %d times, want once", rel, key, n)
	}
	saveYAML(t, dir, rel, doc)
}

// scopeKinds are registry.policy_scope's target kinds, which a policy file's
// scope is keyed by.
var scopeKinds = []string{"group", "principal", "resource", "data_class", "principal_type"}

// scoped is one kind of a policy's scope and its values, such as group:
// [finance-leads].
type scoped struct {
	kind   string
	values []string
}

var (
	scopeOnce sync.Once
	scopeName string
)

// scopeKey is the key a policy file gives its scope under. It is read from a
// policy file in packs/ or Northwind's repo that has a scope: the first key
// whose value is a mapping keyed only by scope kinds. When none has one, it is
// "scope", the plan's word for it.
func scopeKey(t *testing.T) string {
	t.Helper()
	repo := root(t)
	scopeOnce.Do(func() {
		scopeName = "scope"
		for _, dir := range []string{"packs", northwindPolicyPath} {
			_ = filepath.WalkDir(filepath.Join(repo, filepath.FromSlash(dir)), func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || (filepath.Ext(path) != ".yaml" && filepath.Ext(path) != ".yml") {
					return nil
				}
				data, err := os.ReadFile(path)
				if err != nil {
					return nil
				}
				var doc yaml.Node
				if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
					return nil
				}
				m := doc.Content[0]
				for i := 0; i+1 < len(m.Content); i += 2 {
					if isScope(m.Content[i+1]) {
						scopeName = m.Content[i].Value
						return fs.SkipAll
					}
				}
				return nil
			})
		}
	})
	return scopeName
}

// isScope reports whether v is a mapping with at least one key, each a scope
// kind.
func isScope(v *yaml.Node) bool {
	if v.Kind != yaml.MappingNode || len(v.Content) == 0 {
		return false
	}
	for i := 0; i+1 < len(v.Content); i += 2 {
		kind := v.Content[i].Value
		known := false
		for _, k := range scopeKinds {
			known = known || k == kind
		}
		if !known {
			return false
		}
	}
	return true
}

// setScope replaces a policy mapping's scope, and leaves it with none when
// scope is empty.
func setScope(t *testing.T, policy *yaml.Node, scope []scoped) {
	t.Helper()
	key := scopeKey(t)
	deleteMapKey(policy, key)
	if len(scope) == 0 {
		return
	}
	value := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, s := range scope {
		list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
		for _, v := range s.values {
			list.Content = append(list.Content, scalar(v))
		}
		value.Content = append(value.Content, scalar(s.kind), list)
	}
	policy.Content = append(policy.Content, scalar(key), value)
}

// scopePolicy rewrites the policy's file in dir with that scope.
func scopePolicy(t *testing.T, dir, policy string, scope ...scoped) {
	t.Helper()
	rel := policyPath(policy)
	doc := loadYAML(t, dir, rel)
	setScope(t, top(t, doc, rel), scope)
	saveYAML(t, dir, rel, doc)
}

// newPolicy writes policies/<key>.yaml to dst. It is northwind-access's file
// from src under the new key, so it carries whatever a custom policy's file
// must, with its rules and its scope replaced.
func newPolicy(t *testing.T, src, dst, key string, rules []string, scope ...scoped) {
	t.Helper()
	rel := policyPath(northwindPolicy)
	doc := loadYAML(t, src, rel)
	list := policyRules(t, doc, rel, financeRule)
	list.Content = nil
	for _, rule := range rules {
		list.Content = append(list.Content, scalar(rule))
	}
	replaceScalars(doc, northwindPolicy, key)
	policy := top(t, doc, rel)
	if name := mapValue(policy, "name"); name != nil && name.Kind == yaml.ScalarNode {
		name.Value = "Northwind " + key
	}
	setScope(t, policy, scope)
	saveYAML(t, dst, policyPath(key), doc)
}

// dropPin removes what names a default from a defaults.yaml tree: a mapping
// entry keyed by it, a list item that is it, and a list item that is a mapping
// with it as a value. It returns how many it removed.
func dropPin(n *yaml.Node, key string) int {
	removed := 0
	switch n.Kind {
	case yaml.MappingNode:
		kept := make([]*yaml.Node, 0, len(n.Content))
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Kind == yaml.ScalarNode && n.Content[i].Value == key {
				removed++
				continue
			}
			kept = append(kept, n.Content[i], n.Content[i+1])
		}
		n.Content = kept
	case yaml.SequenceNode:
		kept := make([]*yaml.Node, 0, len(n.Content))
		for _, item := range n.Content {
			if pins(item, key) {
				removed++
				continue
			}
			kept = append(kept, item)
		}
		n.Content = kept
	}
	for _, child := range n.Content {
		removed += dropPin(child, key)
	}
	return removed
}

// pins reports whether a list item names key: as itself, or as a mapping with
// key as one of its values.
func pins(item *yaml.Node, key string) bool {
	if item.Kind == yaml.ScalarNode {
		return item.Value == key
	}
	if item.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(item.Content); i += 2 {
		if v := item.Content[i+1]; v.Kind == yaml.ScalarNode && v.Value == key {
			return true
		}
	}
	return false
}

// holdsScalar reports whether a value or a key under n contains part. Comments
// don't count.
func holdsScalar(n *yaml.Node, part string) bool {
	if n.Kind == yaml.ScalarNode && strings.Contains(n.Value, part) {
		return true
	}
	for _, child := range n.Content {
		if holdsScalar(child, part) {
			return true
		}
	}
	return false
}

// unpin writes dst's defaults.yaml as src's without its pins of those defaults.
// It fails the test when src doesn't pin one of them, or names it in a way
// dropPin can't remove.
func unpin(t *testing.T, src, dst string, defaults ...string) {
	t.Helper()
	const rel = "defaults.yaml"
	doc := loadYAML(t, src, rel)
	for _, key := range defaults {
		if dropPin(doc, key) == 0 {
			t.Fatalf("setup: Northwind's %s doesn't pin %s as a key or a list item", rel, key)
		}
		if holdsScalar(doc, key) {
			t.Fatalf("setup: Northwind's %s still names %s after its pin was removed", rel, key)
		}
	}
	saveYAML(t, dst, rel, doc)
}

// checkout is a Git repository whose root is a policy repo.
type checkout struct {
	dir  string
	home string
}

// newCheckout makes dir a Git repository on the branch main, with nothing
// committed.
func newCheckout(t *testing.T, dir string) *checkout {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("the apply scenarios need git: %v", err)
	}
	c := &checkout{dir: dir, home: t.TempDir()}
	c.git(t, "init", "-q")
	c.git(t, "symbolic-ref", "HEAD", "refs/heads/main")
	return c
}

// northwindCheckout is Northwind's policy repo committed unchanged, and that
// commit.
func northwindCheckout(t *testing.T) (*checkout, string) {
	t.Helper()
	c := newCheckout(t, northwindRepo(t))
	return c, c.commit(t, "Northwind's policy repo")
}

func (c *checkout) git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = c.dir
	cmd.Env = append(processEnv(c.home, ""),
		"GIT_AUTHOR_NAME=Northwind Acceptance", "GIT_AUTHOR_EMAIL=acceptance@northwind.test",
		"GIT_COMMITTER_NAME=Northwind Acceptance", "GIT_COMMITTER_EMAIL=acceptance@northwind.test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit commits the whole working tree, and returns the commit's full id.
func (c *checkout) commit(t *testing.T, message string) string {
	t.Helper()
	c.git(t, "add", "-A")
	c.git(t, "commit", "-q", "-m", message)
	return c.git(t, "rev-parse", "HEAD")
}
