package policy

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/cedar-policy/cedar-go"
	"github.com/cedar-policy/cedar-go/types"
	xast "github.com/cedar-policy/cedar-go/x/exp/ast"
	"github.com/cedar-policy/cedar-go/x/exp/schema"
	"github.com/cedar-policy/cedar-go/x/exp/schema/validate"
	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/packs"
)

// Snapshot is one apply's ruleset, compiled. It is safe for concurrent use:
// nothing changes it once Build returns it.
type Snapshot struct {
	applyID  uuid.UUID
	builtAt  time.Time
	warnings []string
	entities types.EntityMap
	known    map[Ref]bool // every registered principal, group and resource
	// The three sets of AURO-89 decision 2, each policy keyed by its @id.
	routes, deciding, gates *cedar.PolicySet
	rules                   map[string]rule // by @id
	// What Resolve maps a request's names through.
	identities map[identity]Ref      // issuer and subject to a registered principal
	claims     map[identity][]string // issuer and group claim value to group keys
	tools      map[Tool]string       // a connector's tool to its tool key
	labels     map[Label]DataClass   // label_mapping
}

// identity is an issuer and a value under it: a subject, or a group claim value.
type identity struct{ issuer, value string }

// rule is what a decision names about a rule, beside its key, and what an
// approval opens with.
type rule struct {
	policy    string        // its pack, registry.policy.key
	sentence  string        // its @rule
	routeTo   string        // its @route_to, on a route
	approvers string        // its @approvers, on a gate
	expires   time.Duration // its @expires, on a gate
}

func (s *Snapshot) ApplyID() uuid.UUID { return s.applyID }
func (s *Snapshot) BuiltAt() time.Time { return s.builtAt }

// Warnings are problems that don't refuse the ruleset, such as a gate whose
// @approvers group has no members. Each names the policy or row.
func (s *Snapshot) Warnings() []string { return slices.Clone(s.warnings) }

// kernel is packs.Schema, parsed once: its validator, and the data_class enum's
// members, read from the schema so the member check can't drift from it.
var kernel = sync.OnceValues(func() (kernelSchema, error) {
	var s schema.Schema
	if err := s.UnmarshalCedar(packs.Schema); err != nil {
		return kernelSchema{}, fmt.Errorf("policy: parse packs.Schema: %w", err)
	}
	resolved, err := s.Resolve()
	if err != nil {
		return kernelSchema{}, fmt.Errorf("policy: resolve packs.Schema: %w", err)
	}
	members := map[types.EntityUID]bool{}
	for _, v := range resolved.Enums[dataClassType].Values {
		members[v] = true
	}
	return kernelSchema{validate.New(resolved), members}, nil
})

type kernelSchema struct {
	v       *validate.Validator
	members map[types.EntityUID]bool
}

const dataClassType types.EntityType = "data_class"

// Build validates src against packs.Schema and the pack conventions, and compiles
// it. It refuses the whole ruleset on any refusal in AURO-89's list, which
// includes a data source in no system and a data_class outside the schema's
// enum, and on two more, each naming the row: a rule whose condition doesn't
// parse to exactly one policy, and a policy whose @id isn't its row's key
// (ADR-029, ADR-031). Every refusal is listed, each wrapping ErrRefused.
func Build(src Source) (*Snapshot, error) {
	k, err := kernel()
	if err != nil {
		return nil, err
	}
	b := builder{src: src, v: k.v, members: k.members, s: &Snapshot{
		applyID: src.ApplyID, entities: types.EntityMap{}, known: map[Ref]bool{},
		routes: cedar.NewPolicySet(), deciding: cedar.NewPolicySet(), gates: cedar.NewPolicySet(),
		rules: map[string]rule{}, identities: map[identity]Ref{}, claims: map[identity][]string{},
		tools: map[Tool]string{}, labels: map[Label]DataClass{},
	}}
	b.index()
	b.entities()
	b.rules()
	b.names()
	if len(b.refusals) > 0 {
		return nil, errors.Join(b.refusals...)
	}
	b.s.warnings, b.s.builtAt = b.warnings, time.Now()
	return b.s, nil
}

type builder struct {
	src      Source
	v        *validate.Validator
	members  map[types.EntityUID]bool
	s        *Snapshot       // filled as the rows pass their checks
	models   map[string]bool // registered model keys
	systems  map[string]bool // registered system keys
	groups   map[string]int  // registered group keys, with their member counts
	refusals []error
	warnings []string
}

func (b *builder) refuse(format string, args ...any) {
	b.refusals = append(b.refusals, fmt.Errorf("%w: "+format, append([]any{ErrRefused}, args...)...))
}

func (b *builder) warn(format string, args ...any) {
	b.warnings = append(b.warnings, fmt.Sprintf(format, args...))
}

func (b *builder) index() {
	b.models, b.systems, b.groups = map[string]bool{}, map[string]bool{}, map[string]int{}
	for _, r := range b.src.Resources {
		switch r.Type {
		case ResourceModel:
			b.models[r.Key] = true
		case ResourceSystem:
			b.systems[r.Key] = true
		}
	}
	for _, g := range b.src.Groups {
		b.groups[g] = 0
	}
	for _, m := range b.src.Members {
		if _, ok := b.groups[m.Group]; ok && m.Principal.Type == string(PrincipalPerson) {
			b.groups[m.Group]++
		}
	}
}

// entities builds each registered row as its Cedar entity and checks it against
// the schema one at a time, so a refusal names the row. Only a person is in a
// group, and only a data source or tool in a system, as the schema has them:
// any other membership or system is skipped with a warning naming the row.
func (b *builder) entities() {
	groupsOf := map[Ref][]types.EntityUID{}
	for _, m := range b.src.Members {
		if m.Principal.Type != string(PrincipalPerson) {
			b.warn("policy.member_not_person: group %s, principal %s:%s", m.Group, m.Principal.Type, m.Principal.Key)
			continue
		}
		groupsOf[m.Principal] = append(groupsOf[m.Principal], types.NewEntityUID("group", types.String(m.Group)))
	}
	for _, g := range b.src.Groups {
		b.check("group "+g, types.Entity{UID: types.NewEntityUID("group", types.String(g))})
	}
	people := 0 // people whose purposes are ignored, counted so no key is logged
	for _, p := range b.src.Principals {
		switch {
		case p.PurposesIgnored && p.Type == PrincipalPerson:
			people++
		case p.PurposesIgnored:
			b.warn("policy.purposes_ignored: principal %s:%s", p.Type, p.Key)
		}
		attrs := types.RecordMap{}
		if p.Owner != nil {
			attrs["owner"] = types.NewEntityUID(types.EntityType(p.Owner.Type), types.String(p.Owner.Key))
		}
		if p.Type == PrincipalAgent {
			attrs["purposes"] = stringSet(p.Purposes)
		}
		// A person's key comes from their name, so a refusal names the row's type
		// only (ADR-022): it's logged on every rebuild until the row is fixed.
		row := fmt.Sprintf("principal %s:%s", p.Type, p.Key)
		if p.Type == PrincipalPerson {
			row = "a person row"
		}
		b.check(row, types.Entity{
			UID:        types.NewEntityUID(types.EntityType(p.Type), types.String(p.Key)),
			Parents:    types.NewEntityUIDSet(groupsOf[Ref{Type: string(p.Type), Key: p.Key}]...),
			Attributes: types.NewRecord(attrs),
		})
	}
	if people > 0 {
		b.warn("policy.purposes_ignored: %d person rows", people)
	}
	for _, r := range b.src.Resources {
		row := fmt.Sprintf("resource %s:%s", r.Type, r.Key)
		if r.PurposesIgnored {
			b.warn("policy.purposes_ignored: %s", row)
		}
		if r.Residency == nil {
			b.refuse("%s has no residency", row)
			continue
		}
		if !r.HasCoverage {
			b.refuse("%s has no coverage", row)
			continue
		}
		var parents []types.EntityUID
		switch {
		case r.System != "" && r.Type != ResourceDataSource && r.Type != ResourceTool:
			b.warn("policy.system_ignored: %s, system %s", row, r.System)
		case r.System != "" && !b.systems[r.System]:
			b.refuse("%s is in system %s, which isn't registered", row, r.System)
			continue
		case r.System != "":
			parents = append(parents, types.NewEntityUID("system", types.String(r.System)))
		case r.Type == ResourceDataSource:
			b.refuse("%s is in no system", row)
			continue
		}
		attrs := types.RecordMap{
			"data_classes": b.classes(r.DataClasses),
			"residency":    types.String(*r.Residency),
			"coverage":     stringSet(r.Coverage),
		}
		switch r.Type {
		case ResourceDataSource:
			attrs["purposes"] = stringSet(r.Purposes)
		case ResourceModel:
			approval := r.Approval
			if approval == "" {
				approval = "none"
			}
			attrs["approval"] = types.String(approval)
			attrs["allowed_data_classes"] = b.classes(r.AllowedDataClasses)
		}
		b.check(row, types.Entity{
			UID:        types.NewEntityUID(types.EntityType(r.Type), types.String(r.Key)),
			Parents:    types.NewEntityUIDSet(parents...),
			Attributes: types.NewRecord(attrs),
		})
	}
}

// names copies the lookups Resolve reads. registry.Ruleset returns only
// registered rows, so each names something Known.
func (b *builder) names() {
	for _, i := range b.src.Identities {
		b.s.identities[identity{i.Issuer, i.Subject}] = i.Principal
	}
	for _, m := range b.src.ClaimMaps {
		k := identity{m.Issuer, m.ClaimValue}
		b.s.claims[k] = append(b.s.claims[k], m.Group)
	}
	for _, t := range b.src.Tools {
		b.s.tools[t.Tool] = t.Key
	}
	for _, l := range b.src.Labels {
		b.s.labels[l.Label] = l.DataClass
	}
}

// check validates e and, if it passes, adds it to the snapshot as known.
func (b *builder) check(row string, e types.Entity) {
	if err := b.v.Entity(e); err != nil {
		b.refuse("%s fails the schema: %v", row, err)
		return
	}
	b.s.entities[e.UID] = e
	b.s.known[Ref{Type: string(e.UID.Type), Key: string(e.UID.ID)}] = true
}

func (b *builder) classes(dcs []DataClass) types.Set {
	vs := make([]types.Value, len(dcs))
	for i, dc := range dcs {
		vs[i] = types.NewEntityUID(dataClassType, types.String(dc))
	}
	return types.NewSet(vs...)
}

func stringSet(ss []string) types.Set {
	vs := make([]types.Value, len(ss))
	for i, s := range ss {
		vs[i] = types.String(s)
	}
	return types.NewSet(vs...)
}

// rules parses each rule's condition as exactly one policy, and checks it
// against the pack conventions and the schema.
func (b *builder) rules() {
	seen := map[string]bool{}
	for _, r := range b.src.Rules {
		row := fmt.Sprintf("rule %s in policy %s", r.Key, r.Policy)
		if r.Source == "" {
			b.refuse("%s has no condition", row)
			continue
		}
		list, err := cedar.NewPolicyListFromBytes(r.Key, []byte(r.Source))
		if err != nil {
			b.refuse("%s doesn't parse: %v", row, err)
			continue
		}
		if len(list) != 1 {
			b.refuse("%s holds %d policies, want exactly one", row, len(list))
			continue
		}
		p := list[0]
		a := p.Annotations()
		id, ok := a["id"]
		switch {
		case !ok:
			b.refuse("%s has no @id", row)
			continue
		case string(id) != r.Key:
			b.refuse("%s has @id(%q), want its key", row, id)
			continue
		case seen[r.Key]:
			b.refuse("%s repeats @id(%q)", row, id)
			continue
		}
		seen[r.Key] = true
		if _, ok := a["rule"]; !ok {
			b.refuse("%s has no @rule", row)
		}
		approvers, expires := b.outcome(row, p)
		b.dataClasses(row, p)
		if err := b.v.Policy(r.Key, (*xast.Policy)(p.AST())); err != nil {
			b.refuse("%s fails the schema: %v", row, err)
		}
		set := b.s.deciding
		switch a["outcome"] {
		case "route":
			set = b.s.routes
		case "pending":
			set = b.s.gates
		}
		set.Add(cedar.PolicyID(r.Key), p)
		b.s.rules[r.Key] = rule{policy: r.Policy, sentence: string(a["rule"]), routeTo: string(a["route_to"]),
			approvers: approvers, expires: expires}
	}
}

// outcome checks @outcome, @route_to, @approvers and @expires (AURO-89's pack
// conventions), and warns of a gate whose group has no members. On a gate that
// passes, it returns the group and the expiry.
func (b *builder) outcome(row string, p *cedar.Policy) (string, time.Duration) {
	a := p.Annotations()
	outcome, hasOutcome := a["outcome"]
	routeTo, hasRouteTo := a["route_to"]
	approvers, hasApprovers := a["approvers"]
	expires, hasExpires := a["expires"]
	switch {
	case hasOutcome && outcome != "pending" && outcome != "route":
		b.refuse("%s has @outcome(%q), want pending or route", row, outcome)
		return "", 0
	case hasOutcome && p.Effect() == cedar.Permit:
		b.refuse("%s puts @outcome on a permit", row)
		return "", 0
	}
	route := hasOutcome && outcome == "route"
	pending := hasOutcome && outcome == "pending"
	switch {
	case route != hasRouteTo:
		b.refuse("%s needs @outcome(\"route\") and @route_to together", row)
	case route && !invokesModels((*xast.Policy)(p.AST())):
		b.refuse("%s routes outside an invoke-on-model scope", row)
	case route && !b.models[string(routeTo)]:
		b.refuse("%s routes to %s, which isn't a registered model", row, routeTo)
	}
	switch {
	case !pending && (hasApprovers || hasExpires):
		b.refuse("%s carries @approvers or @expires without @outcome(\"pending\")", row)
	case pending && (!hasApprovers || !hasExpires):
		b.refuse("%s is a gate without both @approvers and @expires", row)
	case pending:
		if n, ok := b.groups[string(approvers)]; !ok {
			b.refuse("%s names @approvers(%q), which isn't a registered group", row, approvers)
		} else if n == 0 {
			b.warn("policy.approvers_empty: %s, group %s", row, approvers)
		}
		// A time.Duration holds about 292 years, and a longer one would wrap.
		d, err := types.ParseDuration(string(expires))
		if ms := d.ToMilliseconds(); err != nil || ms <= 0 || ms > math.MaxInt64/int64(time.Millisecond) {
			b.refuse("%s has @expires(%q), want a positive duration of at most 292 years", row, expires)
			return "", 0
		}
		return string(approvers), time.Duration(d.ToMilliseconds()) * time.Millisecond
	}
	return "", 0
}

// invokesModels reports whether a policy's scope is action == Action::"invoke"
// and resource is model.
func invokesModels(p *xast.Policy) bool {
	action, ok := p.Action.(xast.ScopeTypeEq)
	if !ok || action.Entity != types.NewEntityUID("Action", types.String(ActionInvoke)) {
		return false
	}
	resource, ok := p.Resource.(xast.ScopeTypeIs)
	return ok && resource.Type == types.EntityType(ResourceModel)
}

// dataClasses refuses a data_class the schema's enum doesn't hold, since
// cedar-go v1.9.0 doesn't check enum members.
func (b *builder) dataClasses(row string, p *cedar.Policy) {
	for _, c := range (*xast.Policy)(p.AST()).Conditions {
		xast.Inspect(xast.NewNode(c.Body), func(n xast.IsNode) bool {
			if v, ok := n.(xast.NodeValue); ok {
				if uid, ok := v.Value.(types.EntityUID); ok && uid.Type == dataClassType && !b.members[uid] {
					b.refuse("%s names %s, which the schema's data_class enum doesn't hold", row, uid)
				}
			}
			return true
		})
	}
}
