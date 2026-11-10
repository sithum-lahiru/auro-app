package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/google/uuid"
)

// ErrInvalid is wrapped by every error Validate returns.
var ErrInvalid = errors.New("policy: request breaks the contract")

// The limits in design.md's table. Lengths are in bytes.
const (
	maxIdentity     = 512
	maxGroupClaims  = 256
	maxGroupClaim   = 256
	maxToolName     = 256
	maxLabels       = 64
	maxLabelPart    = 256
	maxToken        = 512
	maxRefs         = 16
	maxRefValue     = 256
	maxFindingsJSON = 4 << 10
	maxTraceID      = 128
)

var (
	keyPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
	purposePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	refKeyPattern  = purposePattern
)

// shape is the one kind and identification each way in has.
type shape struct {
	kind           Kind
	identification Identification
}

var shapes = map[EntryPoint]shape{
	EntryPointGateway: {KindDecision, IdentificationSigned},
	EntryPointHook:    {KindDecision, IdentificationAsserted},
	EntryPointConnect: {KindObservation, IdentificationObserved},
}

// invalid is Validate's error. It names the field and the rule, never the value.
func invalid(field, rule string) error {
	return fmt.Errorf("%w: %s %s", ErrInvalid, field, rule)
}

// Validate checks r against the contract. It does no I/O, and its error names
// the field and the rule, never the value.
func (r Request) Validate() error {
	s, ok := shapes[r.EntryPoint]
	if !ok {
		return invalid("entry_point", "isn't a way in")
	}
	if r.Kind != s.kind || r.Identification != s.identification {
		return invalid("kind and identification", "aren't the ones this entry point has")
	}
	if err := validPrincipal("actor", r.Actor); err != nil {
		return err
	}
	if r.Actor.HasGroupClaims || len(r.Actor.GroupClaims) > 0 {
		if err := validGroupClaims(r); err != nil {
			return err
		}
	}
	if r.OnBehalfOf != nil {
		if err := validPrincipal("on_behalf_of", *r.OnBehalfOf); err != nil {
			return err
		}
		if r.OnBehalfOf.Type != PrincipalPerson {
			return invalid("on_behalf_of", "isn't a person")
		}
		if r.Actor.Type == PrincipalPerson {
			return invalid("on_behalf_of", "is set for an actor who is a person")
		}
		if r.OnBehalfOf.HasGroupClaims || len(r.OnBehalfOf.GroupClaims) > 0 {
			return invalid("on_behalf_of.group_claims", "are set")
		}
	}
	if !r.Action.valid() {
		return invalid("action", "isn't an action")
	}
	if err := validResource(r); err != nil {
		return err
	}
	if err := validDataClasses(r.DataClasses); err != nil {
		return err
	}
	if err := validLabels(r.Labels); err != nil {
		return err
	}
	if r.Purpose != "" && !purposePattern.MatchString(r.Purpose) {
		return invalid("purpose", "isn't a purpose key")
	}
	if r.ApprovalToken != "" {
		if r.EntryPoint != EntryPointGateway {
			return invalid("approval_token", "is set outside the gateway")
		}
		if len(r.ApprovalToken) > maxToken {
			return invalid("approval_token", "is too long")
		}
	}
	if err := validRefs(r.Refs); err != nil {
		return err
	}
	if len(r.Findings) > 0 {
		b, err := json.Marshal(r.Findings)
		if err != nil {
			return invalid("findings", "aren't JSON")
		}
		if len(b) > maxFindingsJSON {
			return invalid("findings", "are over 4 KiB as JSON")
		}
	}
	if len(r.TraceID) > maxTraceID {
		return invalid("trace_id", "is too long")
	}
	if r.Kind != KindObservation {
		if r.InteractionID != uuid.Nil {
			return invalid("interaction_id", "is set on a decision")
		}
		if r.SupersedesID != uuid.Nil {
			return invalid("supersedes_id", "is set on a decision")
		}
	}
	return nil
}

// ValidatePreview checks r as Validate does, then refuses an approval token
// and any entry point but the gateway, as Preview requires. Its errors wrap
// ErrInvalid too.
func (r Request) ValidatePreview() error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.EntryPoint != EntryPointGateway {
		return invalid("entry_point", "isn't the gateway, the only way in a preview has")
	}
	if r.ApprovalToken != "" {
		return invalid("approval_token", "is set on a preview")
	}
	return nil
}

func validPrincipal(field string, p Principal) error {
	if !p.Type.valid() {
		return invalid(field+".type", "isn't a principal type")
	}
	if p.Issuer == "" || len(p.Issuer) > maxIdentity {
		return invalid(field+".issuer", "is empty or too long")
	}
	if p.Subject == "" || len(p.Subject) > maxIdentity {
		return invalid(field+".subject", "is empty or too long")
	}
	return nil
}

// validGroupClaims checks the actor's group claims. Only a signed person's
// token carries them, and a value without HasGroupClaims would be read as no
// claim at all.
func validGroupClaims(r Request) error {
	a := r.Actor
	if r.Identification != IdentificationSigned || a.Type != PrincipalPerson {
		return invalid("actor.group_claims", "are set on an actor who isn't a signed person")
	}
	if !a.HasGroupClaims {
		return invalid("actor.group_claims", "have values without HasGroupClaims")
	}
	if len(a.GroupClaims) > maxGroupClaims {
		return invalid("actor.group_claims", "has too many values")
	}
	for _, v := range a.GroupClaims {
		if v == "" || len(v) > maxGroupClaim {
			return invalid("actor.group_claims", "has a value that is empty or too long")
		}
	}
	return nil
}

func validResource(r Request) error {
	if r.Resource == nil {
		if r.Kind == KindObservation {
			return nil
		}
		return invalid("resource", "is missing on a decision")
	}
	res := r.Resource
	if !res.Type.valid() {
		return invalid("resource.type", "isn't a resource type")
	}
	hasKey, hasTool := res.Key != "", res.Tool != (Tool{})
	if hasKey == hasTool {
		return invalid("resource", "doesn't have exactly one of key and tool")
	}
	if hasKey && !keyPattern.MatchString(res.Key) {
		return invalid("resource.key", "isn't a registry key")
	}
	if hasTool {
		if res.Type != ResourceTool {
			return invalid("resource.tool", "is set on a resource that isn't a tool")
		}
		if res.Tool.Connector == "" || len(res.Tool.Connector) > maxToolName {
			return invalid("resource.tool.connector", "is empty or too long")
		}
		if res.Tool.Name == "" || len(res.Tool.Name) > maxToolName {
			return invalid("resource.tool.name", "is empty or too long")
		}
	}
	return nil
}

func validDataClasses(classes []DataClass) error {
	var seen uint64
	for _, c := range classes {
		i := c.index()
		if i < 0 {
			return invalid("data_classes", "has a value that isn't a data class")
		}
		bit := uint64(1) << i
		if seen&bit != 0 {
			return invalid("data_classes", "repeats a data class")
		}
		seen |= bit
	}
	return nil
}

func validLabels(labels []Label) error {
	if len(labels) > maxLabels {
		return invalid("labels", "has too many values")
	}
	for _, l := range labels {
		for _, part := range [...]string{l.Vendor, l.Account, l.ID} {
			if part == "" || len(part) > maxLabelPart {
				return invalid("labels", "has a part that is empty or too long")
			}
		}
	}
	return nil
}

func validRefs(refs map[string]string) error {
	if len(refs) > maxRefs {
		return invalid("refs", "has too many keys")
	}
	for k, v := range refs {
		if !refKeyPattern.MatchString(k) {
			return invalid("refs", "has a key that isn't a ref key")
		}
		if len(v) > maxRefValue {
			return invalid("refs", "has a value that is too long")
		}
	}
	return nil
}

func (t PrincipalType) valid() bool {
	return t == PrincipalPerson || t == PrincipalApp || t == PrincipalAgent || t == PrincipalVendorAgent
}

func (t ResourceType) valid() bool {
	return t == ResourceModel || t == ResourceDataSource || t == ResourceTool || t == ResourceSystem
}

func (a Action) valid() bool {
	return a == ActionInvoke || a == ActionRead || a == ActionWrite || a == ActionCall || a == ActionExport
}

// index is c's place in the vocabulary, or -1 when c isn't a data class.
func (c DataClass) index() int {
	switch c {
	case DataClassPHI:
		return 0
	case DataClassPII:
		return 1
	case DataClassPCI:
		return 2
	case DataClassInternal:
		return 3
	case DataClassPublic:
		return 4
	}
	return -1
}
