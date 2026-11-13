package policy

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// Resolve maps a valid Request's identities, resource, tool and labels to keys.
// It returns a deny Decision instead when an identity, tool or label is unknown,
// or registered under another type than the request names, except the actor on
// the gateway, where an identity claimed and registered as an agent or a vendor
// agent resolves as its registered type.
// It sets HasActorGroups from Request.Actor.HasGroupClaims, whatever the mapping
// yields. It reads only the snapshot, never the database (ADR-023).
func (s *Snapshot) Resolve(r Request) (Call, *Decision) {
	c := Call{EntryPoint: r.EntryPoint, Action: r.Action, Purpose: r.Purpose, HasActorGroups: r.Actor.HasGroupClaims}

	actor, ok := s.principal(r.Actor, r.EntryPoint == EntryPointGateway)
	if !ok {
		return Call{}, s.denied(ReasonUnknownPrincipal, fmt.Sprintf("The acting %s isn't registered", r.Actor.Type))
	}
	c.Actor = actor
	if r.OnBehalfOf != nil {
		person, ok := s.principal(*r.OnBehalfOf, false)
		if !ok {
			return Call{}, s.denied(ReasonUnknownPrincipal, fmt.Sprintf("The %s acted for isn't registered", r.OnBehalfOf.Type))
		}
		c.OnBehalfOf = &person
	}
	if r.Actor.HasGroupClaims {
		c.ActorGroups = []string{}
		for _, claim := range r.Actor.GroupClaims {
			for _, g := range s.claims[identity{r.Actor.Issuer, claim}] {
				if !slices.Contains(c.ActorGroups, g) {
					c.ActorGroups = append(c.ActorGroups, g)
				}
			}
		}
	}

	switch {
	case r.Resource == nil:
		return Call{}, s.denied(ReasonUnknownResource, "No resource was named")
	case r.Resource.Key != "":
		c.Resource = Ref{Type: string(r.Resource.Type), Key: r.Resource.Key}
	default:
		key, ok := s.tools[r.Resource.Tool]
		if !ok {
			return Call{}, s.denied(ReasonUnknownResource, fmt.Sprintf("Unknown tool: %s %s", r.Resource.Tool.Connector, r.Resource.Tool.Name))
		}
		c.Resource = Ref{Type: string(ResourceTool), Key: key}
	}

	c.DataClasses = slices.Clone(r.DataClasses)
	for _, l := range r.Labels {
		dc, ok := s.labels[l]
		if !ok {
			return Call{}, s.denied(ReasonUnknownLabel, "Unknown label")
		}
		if !slices.Contains(c.DataClasses, dc) {
			c.DataClasses = append(c.DataClasses, dc)
		}
	}
	return c, nil
}

// principal maps p's issuer and subject to the registered principal they name,
// refusing one registered under another type than p claims, with one exception
// for gatewayActor: the gateway's adapters can't tell an agent from a vendor
// agent by its token, so they claim agent for every caller, and there an
// identity claimed as either and registered as either resolves as registered.
func (s *Snapshot) principal(p Principal, gatewayActor bool) (Ref, bool) {
	ref, ok := s.identities[identity{p.Issuer, p.Subject}]
	switch {
	case !ok:
		return Ref{}, false
	case ref.Type == string(p.Type):
		return ref, true
	default:
		return ref, gatewayActor && agentType(string(p.Type)) && agentType(ref.Type)
	}
}

func agentType(t string) bool {
	return t == string(PrincipalAgent) || t == string(PrincipalVendorAgent)
}

// denied is a deny Resolve decided, naming no rule, minted as Evaluate mints one.
func (s *Snapshot) denied(code, reason string) *Decision {
	d := deny(code, reason)
	d.ID, d.ApplyID = uuid.Must(uuid.NewV7()), s.applyID
	return &d
}
