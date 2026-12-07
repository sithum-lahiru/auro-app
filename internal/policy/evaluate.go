package policy

import (
	"fmt"
	"slices"

	"github.com/cedar-policy/cedar-go"
	"github.com/cedar-policy/cedar-go/types"
	"github.com/google/uuid"
)

// Call is a request whose names are resolved to registry keys. Cases build one
// directly; Resolve builds one from a Request.
type Call struct {
	EntryPoint     EntryPoint
	Actor          Ref
	ActorGroups    []string // group keys mapped from a signed token's claims, read when HasActorGroups
	HasActorGroups bool     // as AURO-89's Principal.HasGroupClaims: true means ActorGroups replaces group_member, even when empty
	OnBehalfOf     *Ref
	Action         Action
	Resource       Ref
	DataClasses    []DataClass // the caller's, plus each mapped label's
	Purpose        string
	Approved       bool // true only after D-001 has checked and consumed the request's token
}

// Known reports whether ref names a registered principal, group or resource of
// that type: declared or seeded, and active. agent:applicant-helper is unknown,
// because applicant-helper is a vendor_agent.
func (s *Snapshot) Known(ref Ref) bool { return s.known[ref] }

// Evaluate first checks Actor, OnBehalfOf and Resource with Known, and denies an
// unknown one as ReasonUnknownPrincipal or ReasonUnknownResource, naming no rule.
// Every path reaches this check, Decide, -cases and AURO-107's Preview alike,
// so none can skip it. It then sets context.delegated to OnBehalfOf != nil and runs the
// passes of AURO-89 decision 2 for each principal, with the stricter answer
// winning. It never fails: any Cedar error is a deny with
// ReasonEvaluationError. It mints Decision.ID as a UUIDv7.
func (s *Snapshot) Evaluate(c Call) Decision {
	d := s.evaluate(c)
	d.ID, d.ApplyID = uuid.Must(uuid.NewV7()), s.applyID
	return d
}

// side is one principal's answer to the deciding set and the gates.
type side struct {
	result           Result
	code             string
	permits, forbids []Match // the policies Cedar reports as deciding
	gates            []Match
}

func (s *Snapshot) evaluate(c Call) Decision {
	principals := []Ref{c.Actor}
	if c.OnBehalfOf != nil {
		principals = append(principals, *c.OnBehalfOf)
	}
	for i, p := range principals {
		if !isPrincipal(p.Type) || !s.Known(p) {
			who := "acting " + p.Type
			if i == 1 {
				who = p.Type + " acted for"
			}
			return deny(ReasonUnknownPrincipal, fmt.Sprintf("The %s isn't registered", who))
		}
	}
	if !isResource(c.Resource.Type) || !s.Known(c.Resource) {
		return deny(ReasonUnknownResource, fmt.Sprintf("Unknown %s: %s", c.Resource.Type, c.Resource.Key))
	}
	ents := s.entityGetter(c)

	// 1. Routes, as each principal, from the policies in scope on the requested
	// resource. A route is never followed twice.
	var routes []Match
	targets := map[string]bool{}
	for i, p := range principals {
		keys := s.inScope(ents, c, p, c.Resource)
		_, ids, ok := s.authorize(s.setsFor(keys)[routeSet], ents, c, p, c.Resource)
		if !ok {
			return evaluationError()
		}
		for _, id := range ids {
			routes = append(routes, s.matches(id, EffectRoute, i == 1, keys)...)
			targets[s.rules[id].routeTo] = true
		}
	}
	resource, routedTo := c.Resource, ""
	switch {
	case len(targets) > 1:
		// Name the first route and the first after it that sends elsewhere, so
		// the two named always disagree.
		other := routes[0]
		for _, r := range routes {
			if s.rules[r.Rule].routeTo != s.rules[routes[0].Rule].routeTo {
				other = r
				break
			}
		}
		d := deny(ReasonRouteConflict, fmt.Sprintf("Route rules %s and %s disagree", routes[0].Rule, other.Rule))
		d.Matched = routes
		return d
	case len(targets) == 1 && c.EntryPoint != EntryPointGateway:
		d := s.ruleDecision(ResultDeny, ReasonForbidden, "Blocked by", routes[0])
		d.Matched = routes
		return d
	case len(targets) == 1:
		routedTo = s.rules[routes[0].Rule].routeTo
		resource = Ref{Type: string(ResourceModel), Key: routedTo}
	}

	// 2 and 3. The deciding set, then the gates, as each principal, from the
	// policies in scope on the resource after any route.
	sides := make([]side, len(principals))
	keys := make([][]string, len(principals))
	for i, p := range principals {
		keys[i] = s.inScope(ents, c, p, resource)
		decision, ids, ok := s.authorize(s.setsFor(keys[i])[decidingSet], ents, c, p, resource)
		if !ok {
			return movedError(routedTo)
		}
		sd := &sides[i]
		for _, id := range ids {
			if decision == cedar.Allow {
				sd.permits = append(sd.permits, s.matches(id, EffectAllow, i == 1, keys[i])...)
			} else {
				sd.forbids = append(sd.forbids, s.matches(id, EffectDeny, i == 1, keys[i])...)
			}
		}
		switch {
		case decision == cedar.Allow:
			sd.result, sd.code = ResultAllow, ReasonAllowed
		case len(ids) > 0:
			sd.result, sd.code = ResultDeny, ReasonForbidden
		default:
			sd.result, sd.code = ResultDeny, ReasonNoPermit
		}
	}
	if sides[0].result == ResultAllow && sides[len(sides)-1].result == ResultAllow {
		for i, p := range principals {
			_, ids, ok := s.authorize(s.setsFor(keys[i])[gateSet], ents, c, p, resource)
			if !ok {
				return movedError(routedTo)
			}
			for _, id := range ids {
				sides[i].gates = append(sides[i].gates, s.matches(id, EffectRequireApproval, i == 1, keys[i])...)
			}
			if len(ids) > 0 {
				sides[i].result, sides[i].code = ResultPending, ReasonApprovalRequired
			}
		}
	}

	// The stricter side wins, the actor's on a tie.
	win := sides[0]
	if strictness(sides[len(sides)-1].result) > strictness(win.result) {
		win = sides[len(sides)-1]
	}
	var permits, forbids, gates []Match
	for _, sd := range sides {
		permits, forbids, gates = append(permits, sd.permits...), append(forbids, sd.forbids...), append(gates, sd.gates...)
	}
	var d Decision
	switch win.code {
	case ReasonNoPermit:
		d = deny(ReasonNoPermit, "No rule allows this")
	case ReasonForbidden:
		d = s.ruleDecision(ResultDeny, ReasonForbidden, "Blocked by", win.forbids[0])
		d.Matched = append(forbids, routes...)
	case ReasonApprovalRequired:
		if c.EntryPoint == EntryPointGateway {
			d = s.ruleDecision(ResultPending, ReasonApprovalRequired, "Waiting for approval under", win.gates[0])
		} else {
			d = s.ruleDecision(ResultDeny, ReasonApprovalRequired, "Blocked by", win.gates[0])
		}
		d.Matched = append(append(gates, permits...), routes...)
	case ReasonAllowed:
		if routedTo != "" {
			d = s.ruleDecision(ResultAllow, ReasonRouted, "Routed by", routes[0])
			d.Matched = append(routes, permits...)
		} else {
			d = s.ruleDecision(ResultAllow, ReasonAllowed, "Allowed by", win.permits[0])
			d.Matched = permits
		}
	}
	d.RoutedTo = routedTo
	return d
}

// authorize asks Cedar about one set, as principal on resource. ok is false when
// any policy errored; ids are the policies Cedar reports as deciding, by key.
func (s *Snapshot) authorize(set *cedar.PolicySet, ents types.EntityGetter, c Call, principal, resource Ref) (cedar.Decision, []string, bool) {
	dataClasses := make([]types.Value, len(c.DataClasses))
	for i, dc := range c.DataClasses {
		dataClasses[i] = types.NewEntityUID(dataClassType, types.String(dc))
	}
	decision, diag := cedar.Authorize(set, ents, cedar.Request{
		Principal: uid(principal),
		Action:    types.NewEntityUID("Action", types.String(c.Action)),
		Resource:  uid(resource),
		Context: types.NewRecord(types.RecordMap{
			"identification": types.String(""), // a Call carries none
			"purpose":        types.String(c.Purpose),
			"data_classes":   types.NewSet(dataClasses...),
			"approved":       types.Boolean(c.Approved),
			"delegated":      types.Boolean(c.OnBehalfOf != nil),
		}),
	})
	ids := make([]string, len(diag.Reasons))
	for i, r := range diag.Reasons {
		ids[i] = string(r.PolicyID)
	}
	slices.Sort(ids)
	return decision, ids, len(diag.Errors) == 0
}

// entityGetter is the snapshot's entities, with the actor's groups replaced by
// ActorGroups when the call carries a signed token's claims (AURO-89's mapping
// table). Only registered groups count, and only a person is in a group.
func (s *Snapshot) entityGetter(c Call) types.EntityGetter {
	if !c.HasActorGroups || c.Actor.Type != string(PrincipalPerson) {
		return s.entities
	}
	actor := s.entities[uid(c.Actor)]
	var groups []types.EntityUID
	for _, g := range c.ActorGroups {
		if ref := (Ref{Type: "group", Key: g}); s.Known(ref) {
			groups = append(groups, uid(ref))
		}
	}
	actor.Parents = types.NewEntityUIDSet(groups...)
	return withActor{s.entities, actor}
}

type withActor struct {
	types.EntityMap
	actor types.Entity
}

func (w withActor) Get(id types.EntityUID) (types.Entity, bool) {
	if id == w.actor.UID {
		return w.actor, true
	}
	return w.EntityMap.Get(id)
}

// matches is one Match for each in-scope policy holding rule id, a client's
// own policies first, then by key, so a decision names the first.
func (s *Snapshot) matches(id string, effect Effect, onBehalfOf bool, inScope []string) []Match {
	var ms []Match
	for _, p := range s.rules[id].policies {
		if slices.Contains(inScope, p) {
			ms = append(ms, Match{Rule: id, Policy: p, Effect: effect, OnBehalfOf: onBehalfOf})
		}
	}
	return ms
}

// ruleDecision is a decision won by m, its reason naming the rule, its policy and
// its @rule sentence.
func (s *Snapshot) ruleDecision(result Result, code, verb string, m Match) Decision {
	return Decision{
		Result: result, ReasonCode: code, Winning: m, Matched: []Match{m},
		Reason: fmt.Sprintf("%s %s in %s: %s", verb, m.Rule, m.Policy, s.rules[m.Rule].sentence),
	}
}

func deny(code, reason string) Decision {
	return Decision{Result: ResultDeny, ReasonCode: code, Reason: reason}
}

func evaluationError() Decision {
	return deny(ReasonEvaluationError, "A rule couldn't be evaluated")
}

// movedError is evaluationError after a route may have moved the call: the
// record still names where it went (AURO-89's routed_to).
func movedError(routedTo string) Decision {
	d := evaluationError()
	d.RoutedTo = routedTo
	return d
}

func strictness(r Result) int {
	return map[Result]int{ResultAllow: 0, ResultPending: 1, ResultDeny: 2}[r]
}

func uid(r Ref) types.EntityUID {
	return types.NewEntityUID(types.EntityType(r.Type), types.String(r.Key))
}

func isPrincipal(t string) bool {
	return slices.Contains([]PrincipalType{PrincipalPerson, PrincipalApp, PrincipalAgent, PrincipalVendorAgent}, PrincipalType(t))
}

func isResource(t string) bool {
	return slices.Contains([]ResourceType{ResourceModel, ResourceDataSource, ResourceTool, ResourceSystem}, ResourceType(t))
}
