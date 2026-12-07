// Package repo reads policy repos: Auro's defaults at packs/ and a client's
// own, each rules/<key>.cedar, one Cedar policy apiece, and policies/<key>.yaml,
// a policy's rule references, scope and version (ADR-029, AURO-74). A client
// repo's defaults.yaml pins the Auro defaults it applies. Load refuses a bad set
// whole, so apply never writes half of one.
package repo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/cedar-policy/cedar-go"
	xast "github.com/cedar-policy/cedar-go/x/exp/ast"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"

	jsonschemas "github.com/Type-B-Digital/auro/api/jsonschema"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// Origins, as registry.rule.origin and registry.policy.origin hold them.
const (
	OriginAuro   = "auro_default"
	OriginCustom = "custom"
)

// Statuses a loaded policy takes, as registry.policy.status holds them.
const (
	StatusActive     = "active"
	StatusNotApplied = "not_applied"
)

// maxFile is the largest file Load reads. With yaml.v3's alias limits it stops
// expansion bombs.
const maxFile = 1 << 20

// Rule is one rules/<key>.cedar file, with the registry.rule fields apply
// writes.
type Rule struct {
	Key         string // the file name, which equals its @id
	Origin      string // auro_default or custom, from the repo it's in
	Source      string // from its first annotation to the end, less whole-line comments
	Action      string // from `action == Action::"x"`; "" for any other action scope
	Effect      string // permit is allow; forbid is deny, or require_approval or route by @outcome
	Description string // its @rule
	Hash        string // Hash(Source)
}

// Hash is registry.rule.content_hash: the hex sha256 of a rule's Source, as
// seed.sql computes it from the condition. A comment-only edit changes no hash.
func Hash(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}

// Policy is one policies/<key>.yaml file.
type Policy struct {
	Key         string
	Name        string
	Origin      string
	Version     string
	BaseVersion string // the Auro library version it comes from; "" for a policy the client wrote
	MapsTo      []string
	Scope       policy.Scope
	Rules       []string // rule keys, in order
	Status      string   // active or not_applied
}

// Repo is Auro's defaults and any client repos, read together.
type Repo struct {
	Rules    map[string]Rule
	Policies map[string]Policy
}

// Load reads Auro's root (packs.Repo, or a checkout's packs/) and then each
// client root: rules/*.cedar, policies/*.yaml and a client's defaults.yaml,
// ignoring every other file. It refuses the whole set, each refusal wrapping
// policy.ErrRefused and naming the file, on: a policy file that fails
// PolicyFile.json or a defaults.yaml that fails DefaultsFile.json; a file name
// that isn't its key; a rule file that isn't exactly one policy or whose @id
// isn't its name; a key in two roots; a policy that names a rule no root holds;
// a pin naming no Auro default, or a version packs/ doesn't ship. A rule no
// policy holds, and a client root with no defaults.yaml, are warnings.
//
// With no client root every Auro default is active. With one or more, an Auro
// default is active when a client pins it and not_applied otherwise, and every
// client policy is active.
func Load(auro fs.FS, clients ...fs.FS) (Repo, []string, error) {
	l := loader{repo: Repo{Rules: map[string]Rule{}, Policies: map[string]Policy{}}, pinned: map[string]bool{}}
	l.root(auro, "packs", OriginAuro)
	for i, c := range clients {
		name := "client repo"
		if len(clients) > 1 {
			name = fmt.Sprintf("client repo %d", i+1)
		}
		l.root(c, name, OriginCustom)
		l.defaults(c, name)
	}
	l.finish(len(clients) > 0)
	if len(l.refusals) > 0 {
		return Repo{}, nil, errors.Join(l.refusals...)
	}
	return l.repo, l.warnings, nil
}

// RuleRows is the repo's rules as Build reads them: one row per (rule, active
// policy), in policy key order and then each policy's rule order.
func (r Repo) RuleRows() []policy.RuleRow {
	var rows []policy.RuleRow
	for _, key := range slices.Sorted(maps.Keys(r.Policies)) {
		p := r.Policies[key]
		if p.Status != StatusActive {
			continue
		}
		for _, k := range p.Rules {
			rows = append(rows, policy.RuleRow{Key: k, Policy: p.Key, Version: p.Version, Source: r.Rules[k].Source})
		}
	}
	return rows
}

// PolicyRows is the active policies, sorted by key.
func (r Repo) PolicyRows() []policy.PolicyRow {
	var rows []policy.PolicyRow
	for _, key := range slices.Sorted(maps.Keys(r.Policies)) {
		if p := r.Policies[key]; p.Status == StatusActive {
			rows = append(rows, policy.PolicyRow{Key: p.Key, Version: p.Version, Origin: p.Origin})
		}
	}
	return rows
}

// ScopeRows is the active policies' scopes, one row per value, sorted by
// policy, kind and value.
func (r Repo) ScopeRows() []policy.ScopeRow {
	var rows []policy.ScopeRow
	for _, key := range slices.Sorted(maps.Keys(r.Policies)) {
		p := r.Policies[key]
		if p.Status != StatusActive {
			continue
		}
		for _, kind := range slices.Sorted(maps.Keys(p.Scope)) {
			for _, v := range slices.Sorted(slices.Values(p.Scope[kind])) {
				rows = append(rows, policy.ScopeRow{Policy: p.Key, Kind: kind, Value: v})
			}
		}
	}
	return rows
}

type loader struct {
	repo     Repo
	where    map[string]string // a rule or policy key to the file that holds it
	pinned   map[string]bool   // Auro defaults a client pins
	refusals []error
	warnings []string
}

func (l *loader) refuse(format string, args ...any) {
	l.refusals = append(l.refusals, fmt.Errorf("%w: "+format, append([]any{policy.ErrRefused}, args...)...))
}

func (l *loader) warn(format string, args ...any) {
	l.warnings = append(l.warnings, fmt.Sprintf(format, args...))
}

// root reads one repo's rules and policies.
func (l *loader) root(root fs.FS, name, origin string) {
	if l.where == nil {
		l.where = map[string]string{}
	}
	if _, err := fs.Stat(root, "."); err != nil {
		l.refuse("%s can't be read: %v", name, err)
		return
	}
	rules, hasRules := l.list(root, name, "rules", ".cedar")
	policies, hasPolicies := l.list(root, name, "policies", ".yaml")
	_, err := fs.Stat(root, "defaults.yaml")
	hasPins := origin == OriginCustom && err == nil
	if !hasRules && !hasPolicies && !hasPins {
		l.refuse("%s holds no rules/, policies/ or defaults.yaml, so its path is likely wrong", name)
		return
	}
	for _, f := range rules {
		file := name + ": " + f
		b, ok := l.read(root, f, file)
		if !ok {
			continue
		}
		r, err := parseRule(strings.TrimSuffix(path.Base(f), ".cedar"), b)
		if err != nil {
			l.refuse("%s %v", file, err)
			continue
		}
		r.Origin = origin
		if other, ok := l.where["rule "+r.Key]; ok {
			l.refuse("%s holds rule %s, which %s already holds", file, r.Key, other)
			continue
		}
		l.where["rule "+r.Key] = file
		l.repo.Rules[r.Key] = r
	}

	for _, f := range policies {
		file := name + ": " + f
		b, ok := l.read(root, f, file)
		if !ok {
			continue
		}
		p, err := parsePolicy(strings.TrimSuffix(path.Base(f), ".yaml"), b)
		if err != nil {
			l.refuse("%s %v", file, err)
			continue
		}
		p.Origin = origin
		if other, ok := l.where["policy "+p.Key]; ok {
			l.refuse("%s holds policy %s, which %s already holds", file, p.Key, other)
			continue
		}
		l.where["policy "+p.Key] = file
		l.repo.Policies[p.Key] = p
	}
}

// list names a folder's files with the given extension, sorted. A folder that
// isn't there holds none, since a client may share only Auro's rules or only
// pin defaults; any other error refuses the set, because a folder that can't be
// read would otherwise load as an empty one.
func (l *loader) list(root fs.FS, name, dir, ext string) ([]string, bool) {
	entries, err := fs.ReadDir(root, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	if err != nil {
		l.refuse("%s: %s/ can't be read: %v", name, dir, err)
		return nil, true
	}
	var files []string
	for _, e := range entries {
		switch {
		case e.IsDir():
		case strings.HasSuffix(e.Name(), ext):
			files = append(files, dir+"/"+e.Name())
		case nearMiss(e.Name(), ext):
			l.refuse("%s: %s/%s isn't read, because only %s files are; rename it", name, dir, e.Name(), ext)
		}
	}
	return files, true
}

// nearMiss is a file name a person most likely meant to end in ext: the same
// extension in another case, or .yml for .yaml. Load refuses these rather than
// skip them, since a skipped policy or pin file changes what applies.
func nearMiss(file, ext string) bool {
	got := path.Ext(file)
	return strings.EqualFold(got, ext) || (ext == ".yaml" && strings.EqualFold(got, ".yml"))
}

// defaults reads a client root's defaults.yaml. It runs after Auro's root, so
// every Auro default is known.
func (l *loader) defaults(root fs.FS, name string) {
	file := name + ": defaults.yaml"
	if _, err := fs.Stat(root, "defaults.yaml"); errors.Is(err, fs.ErrNotExist) {
		top, err := fs.ReadDir(root, ".")
		if err != nil {
			l.refuse("%s can't be listed: %v", name, err)
			return
		}
		for _, e := range top {
			if !e.IsDir() && strings.EqualFold(strings.TrimSuffix(e.Name(), path.Ext(e.Name())), "defaults") && nearMiss(e.Name(), ".yaml") {
				l.refuse("%s: %s isn't read, because only defaults.yaml is; rename it", name, e.Name())
				return
			}
		}
		l.warn("%s has no defaults.yaml, so it applies no Auro default", name)
		return
	}
	b, ok := l.read(root, "defaults.yaml", file)
	if !ok {
		return
	}
	if err := validate("DefaultsFile.json", b); err != nil {
		l.refuse("%s %v", file, err)
		return
	}
	var d struct {
		Defaults map[string]string `yaml:"defaults"`
	}
	if err := yaml.Unmarshal(b, &d); err != nil {
		l.refuse("%s %v", file, err)
		return
	}
	for _, key := range slices.Sorted(maps.Keys(d.Defaults)) {
		p, ok := l.repo.Policies[key]
		switch {
		case !ok || p.Origin != OriginAuro:
			l.refuse("%s pins %s, which is no Auro default", file, key)
		case d.Defaults[key] != p.Version:
			l.refuse("%s pins %s at %s, but packs/ ships %s", file, key, d.Defaults[key], p.Version)
		default:
			l.pinned[key] = true
		}
	}
}

// finish sets each policy's status and checks the rule references.
func (l *loader) finish(hasClients bool) {
	held := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(l.repo.Policies)) {
		p := l.repo.Policies[key]
		p.Status = StatusActive
		if hasClients && p.Origin == OriginAuro && !l.pinned[key] {
			p.Status = StatusNotApplied
		}
		l.repo.Policies[key] = p
		for _, r := range p.Rules {
			held[r] = true
			if _, ok := l.repo.Rules[r]; !ok {
				l.refuse("%s names rule %s, which no repo holds", l.where["policy "+key], r)
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(l.repo.Rules)) {
		if !held[key] {
			l.warn("rule %s (%s) is in no policy", key, l.where["rule "+key])
		}
	}
}

func (l *loader) read(root fs.FS, name, file string) ([]byte, bool) {
	f, err := root.Open(name)
	if err != nil {
		l.refuse("%s %v", file, err)
		return nil, false
	}
	defer func() { _ = f.Close() }() // read-only, so a close error loses nothing
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(io.LimitReader(f, maxFile+1)); err != nil {
		l.refuse("%s %v", file, err)
		return nil, false
	}
	if buf.Len() > maxFile {
		l.refuse("%s is over %d bytes", file, maxFile)
		return nil, false
	}
	return buf.Bytes(), true
}

// keyPattern is the contract's Key (api/typespec/policy-files.tsp), which a
// policy names a rule by, so a rule file's name has to fit it too.
var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)

// parseRule reads one rule file, named key.
func parseRule(key string, b []byte) (Rule, error) {
	if !keyPattern.MatchString(key) {
		return Rule{}, fmt.Errorf("has a name that isn't a key: %s", keyPattern)
	}
	// A checkout with CRLF line endings holds the same rule, so the same hash.
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	list, err := cedar.NewPolicyListFromBytes(key+".cedar", b)
	if err != nil {
		return Rule{}, fmt.Errorf("doesn't parse: %w", err)
	}
	if len(list) != 1 {
		return Rule{}, fmt.Errorf("holds %d policies, want exactly one", len(list))
	}
	p := list[0]
	a := p.Annotations()
	if id := string(a["id"]); id != key {
		return Rule{}, fmt.Errorf("has @id(%q), want its file name %q", id, key)
	}
	if _, ok := a["rule"]; !ok {
		return Rule{}, errors.New("has no @rule, which is its description")
	}
	// Whole-line comments aren't part of the rule, so editing one changes no
	// hash. A comment after code on the same line stays.
	var lines []string
	for _, line := range strings.Split(string(b[p.Position().Offset:]), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			lines = append(lines, line)
		}
	}
	src := strings.TrimSpace(strings.Join(lines, "\n"))
	r := Rule{Key: key, Source: src, Description: string(a["rule"]), Hash: Hash(src)}
	if action, ok := (*xast.Policy)(p.AST()).Action.(xast.ScopeTypeEq); ok {
		r.Action = string(action.Entity.ID)
	}
	// The outcome sets the registry's effect, so a mistake in it is refused here
	// as Build refuses it, rather than written as a plain deny.
	outcome, hasOutcome := a["outcome"]
	_, hasRoute := a["route_to"]
	switch {
	case hasOutcome && outcome != "pending" && outcome != "route":
		return Rule{}, fmt.Errorf("has @outcome(%q), want pending or route", outcome)
	case hasOutcome && p.Effect() == cedar.Permit:
		return Rule{}, errors.New("puts @outcome on a permit")
	case (outcome == "route") != hasRoute:
		return Rule{}, errors.New(`needs @outcome("route") and @route_to together`)
	}
	switch {
	case p.Effect() == cedar.Permit:
		r.Effect = "allow"
	case a["outcome"] == "pending":
		r.Effect = "require_approval"
	case a["outcome"] == "route":
		r.Effect = "route"
	default:
		r.Effect = "deny"
	}
	return r, nil
}

// policyFile is a PolicyFile, read once the schema has passed it.
type policyFile struct {
	Key         string              `yaml:"key"`
	Name        string              `yaml:"name"`
	Version     string              `yaml:"version"`
	BaseVersion string              `yaml:"base_version"`
	MapsTo      []string            `yaml:"maps_to"`
	Scope       map[string][]string `yaml:"scope"`
	Rules       []string            `yaml:"rules"`
}

// parsePolicy reads one policy file, named key.
func parsePolicy(key string, b []byte) (Policy, error) {
	if err := validate("PolicyFile.json", b); err != nil {
		return Policy{}, err
	}
	var f policyFile
	if err := yaml.Unmarshal(b, &f); err != nil {
		return Policy{}, err
	}
	if f.Key != key {
		return Policy{}, fmt.Errorf("has key %q, want its file name %q", f.Key, key)
	}
	return Policy{Key: f.Key, Name: f.Name, Version: f.Version, BaseVersion: f.BaseVersion,
		MapsTo: f.MapsTo, Scope: policy.Scope(f.Scope), Rules: f.Rules}, nil
}

// validate checks a YAML file against one of the generated schemas.
func validate(schema string, b []byte) error {
	all, err := schemas()
	if err != nil {
		return err
	}
	// One document only: yaml.Unmarshal would read the first and skip the rest
	// unchecked, here and in the reads that follow this check.
	var v, extra any
	dec := yaml.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("isn't YAML: %w", err)
	}
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("holds more than one YAML document")
	}
	j, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("has no JSON form: %w", err)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(j))
	if err != nil {
		return err
	}
	if err := all[schema].Validate(inst); err != nil {
		return fmt.Errorf("fails %s: %w", schema, err)
	}
	return nil
}

// schemas compiles the generated schemas once. Each sits at a made-up URL so
// its relative $id and $refs resolve among them; nothing is fetched.
var schemas = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	const base = "https://schemas.auro.invalid/"
	c := jsonschema.NewCompiler()
	files, _ := fs.Glob(jsonschemas.FS, "*.json") // the pattern is fixed
	for _, f := range files {
		b, err := fs.ReadFile(jsonschemas.FS, f)
		if err != nil {
			return nil, err
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
		if err == nil {
			err = c.AddResource(base+f, doc)
		}
		if err != nil {
			return nil, fmt.Errorf("schema %s: %w", f, err)
		}
	}
	out := map[string]*jsonschema.Schema{}
	for _, name := range []string{"PolicyFile.json", "DefaultsFile.json"} {
		s, err := c.Compile(base + name)
		if err != nil {
			return nil, fmt.Errorf("schema %s: %w", name, err)
		}
		out[name] = s
	}
	return out, nil
})
