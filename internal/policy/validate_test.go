package policy_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// hookRequest is scene 2's export through the Copilot Studio hook.
func hookRequest() policy.Request {
	return policy.Request{
		EntryPoint:     policy.EntryPointHook,
		Kind:           policy.KindDecision,
		Identification: policy.IdentificationAsserted,
		Actor:          policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: "urn:northwind:agents", Subject: "applicant-helper"},
		OnBehalfOf: &policy.Principal{
			Type: policy.PrincipalPerson, Issuer: "urn:northwind:people", Subject: "c0000000-0000-4000-8000-000000000002",
		},
		Action:      policy.ActionExport,
		Resource:    &policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"},
		DataClasses: []policy.DataClass{policy.DataClassPII},
		Refs:        map[string]string{"correlation_id": "correlation-0001", "conversation_id": "conversation-0001"},
		Findings:    map[string]any{"recipient_domains": []any{"example.com"}},
	}
}

// observation is a Connect observation that names nothing Auro knows.
func observation() policy.Request {
	return policy.Request{
		EntryPoint:     policy.EntryPointConnect,
		Kind:           policy.KindObservation,
		Identification: policy.IdentificationObserved,
		Actor:          policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: "urn:northwind:agents", Subject: "m365-copilot"},
		Action:         policy.ActionRead,
		InteractionID:  uuid.MustParse("d0000000-0000-4000-8000-000000000001"),
	}
}

type change = func(*policy.Request)

// asPerson makes the actor a person carrying these group claims.
func asPerson(claims ...string) change {
	return func(r *policy.Request) {
		r.Actor.Type, r.Actor.GroupClaims, r.Actor.HasGroupClaims = policy.PrincipalPerson, claims, true
	}
}

func refs(n int) map[string]string {
	m := make(map[string]string, n)
	for i := range n {
		m[fmt.Sprintf("ref_%d", i)] = "value"
	}
	return m
}

func labels(n int) []policy.Label {
	l := make([]policy.Label, n)
	for i := range l {
		l[i] = policy.Label{Vendor: "microsoft", Account: "northwind-tenant", ID: fmt.Sprintf("label-%d", i)}
	}
	return l
}

func person(subject string) *policy.Principal {
	return &policy.Principal{Type: policy.PrincipalPerson, Issuer: "urn:northwind:people", Subject: subject}
}

var (
	mailSend = policy.Tool{Connector: "mail", Name: "send"}
	later    = uuid.MustParse("d0000000-0000-4000-8000-000000000002")
)

// echoed are the values the refused cases set. No error may contain one.
var echoed = []string{
	"Tenancy Management", "tok-0001", "Correlation-Id", "secret", "Model X", "delete", "mail", "send",
	strings.Repeat("s", 513), strings.Repeat("t", 513), strings.Repeat("v", 257),
}

func TestValidate(t *testing.T) {
	// Fresh requests per case, because a request's pointer fields would otherwise be shared.
	gw, hook, obs := gatewayRequest, hookRequest, observation
	accepts := []struct {
		name string
		r    policy.Request
	}{
		// The spec's scenarios.
		{"a gateway request", gw()},
		{"a hook request", hook()},
		{"an observation that names nothing known", obs()},
		{"group claims on a signed person", with(gw(), asPerson("approver"))},

		// design.md's first table: each way in's shape, and the token on the gateway.
		{"gateway: an approval token", with(gw(), func(r *policy.Request) { r.ApprovalToken = "tok-0001" })},
		{"connect: an observation that names a resource", with(obs(), func(r *policy.Request) {
			r.Resource = &policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"}
		})},

		// design.md's second table, one passing case per row.
		{"actor: issuer and subject at 512", with(gw(), func(r *policy.Request) {
			r.Actor.Issuer, r.Actor.Subject = strings.Repeat("i", 512), strings.Repeat("s", 512)
		})},
		{"actor.group_claims: 256 values of 256", with(gw(), func(r *policy.Request) {
			asPerson(slicesOf(256, strings.Repeat("g", 256))...)(r)
		})},
		{"actor.group_claims: present but empty", with(gw(), asPerson())},
		{"on_behalf_of: a person, for an agent", with(gw(), func(r *policy.Request) { r.OnBehalfOf = person("maya.chen") })},
		{"action: call", with(gw(), func(r *policy.Request) { r.Action = policy.ActionCall })},
		{"resource: a tool by its connector's names", with(gw(), func(r *policy.Request) {
			r.Resource = &policy.Resource{Type: policy.ResourceTool, Tool: mailSend}
		})},
		{"resource: a key of 128", with(gw(), func(r *policy.Request) { r.Resource.Key = "m" + strings.Repeat("-", 127) })},
		{"data_classes: all five", with(gw(), func(r *policy.Request) {
			r.DataClasses = []policy.DataClass{policy.DataClassPHI, policy.DataClassPII, policy.DataClassPCI,
				policy.DataClassInternal, policy.DataClassPublic}
		})},
		{"labels: 64", with(gw(), func(r *policy.Request) { r.Labels = labels(64) })},
		{"purpose: a purpose key", with(gw(), func(r *policy.Request) { r.Purpose = "tenancy_management" })},
		{"approval_token: 512", with(gw(), func(r *policy.Request) { r.ApprovalToken = policy.Token(strings.Repeat("k", 512)) })},
		{"refs: 16, a value at 256", with(gw(), func(r *policy.Request) {
			r.Refs = refs(16)
			r.Refs["ref_0"] = strings.Repeat("v", 256)
		})},
		// {"f":"…"} is 8 bytes around the value.
		{"findings: 4 KiB as JSON", with(gw(), func(r *policy.Request) { r.Findings = map[string]any{"f": strings.Repeat("h", 4096-8)} })},
		{"trace_id: 128", with(gw(), func(r *policy.Request) { r.TraceID = strings.Repeat("0", 128) })},
		{"supersedes_id: on an observation", with(obs(), func(r *policy.Request) { r.SupersedesID = later })},
	}
	for _, c := range accepts {
		t.Run(c.name, func(t *testing.T) {
			if err := c.r.Validate(); err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
		})
	}

	refuses := []struct {
		name string
		r    policy.Request
	}{
		// The spec's scenarios.
		{"a combination no way in has: asserted on the gateway", with(gw(), func(r *policy.Request) {
			r.Identification = policy.IdentificationAsserted
		})},
		{"a combination no way in has: an observation on the gateway", with(gw(), func(r *policy.Request) { r.Kind = policy.KindObservation })},
		{"a combination no way in has: the hook, signed", with(gw(), func(r *policy.Request) { r.EntryPoint = policy.EntryPointHook })},
		{"an actor without a subject", with(gw(), func(r *policy.Request) { r.Actor.Subject = "" })},
		{"acting for someone who isn't a person", with(gw(), func(r *policy.Request) {
			r.OnBehalfOf = &policy.Principal{Type: policy.PrincipalAgent, Issuer: "urn:northwind:agents", Subject: "intake-agent"}
		})},
		{"a person acting for a person", with(gw(), func(r *policy.Request) {
			r.Actor.Type, r.OnBehalfOf = policy.PrincipalPerson, person("maya.chen")
		})},
		{"group claims on an agent", with(gw(), func(r *policy.Request) { r.Actor.GroupClaims, r.Actor.HasGroupClaims = []string{"approver"}, true })},
		{"group claims on the hook", with(hook(), func(r *policy.Request) { r.Actor.GroupClaims, r.Actor.HasGroupClaims = []string{"approver"}, true })},
		{"a decision without a resource", with(gw(), func(r *policy.Request) { r.Resource = nil })},
		{"a resource named two ways", with(gw(), func(r *policy.Request) { r.Resource.Tool = mailSend })},
		{"a tool that isn't a tool", with(gw(), func(r *policy.Request) { r.Resource = &policy.Resource{Type: policy.ResourceModel, Tool: mailSend} })},
		{"a data class that isn't one", with(gw(), func(r *policy.Request) { r.DataClasses = []policy.DataClass{"secret"} })},
		{"a repeated data class", with(gw(), func(r *policy.Request) {
			r.DataClasses = []policy.DataClass{policy.DataClassPII, policy.DataClassPII}
		})},
		{"an approval token outside the gateway", with(hook(), func(r *policy.Request) { r.ApprovalToken = "tok-0001" })},
		{"17 refs", with(gw(), func(r *policy.Request) { r.Refs = refs(17) })},
		{"a ref key that isn't one", with(gw(), func(r *policy.Request) { r.Refs = map[string]string{"Correlation-Id": "correlation-0001"} })},
		{"findings over 4 KiB as JSON", with(gw(), func(r *policy.Request) { r.Findings = map[string]any{"f": strings.Repeat("h", 4096-7)} })},
		{"a purpose that isn't a key", with(gw(), func(r *policy.Request) { r.Purpose = "Tenancy Management" })},
		{"observation ids on a decision", with(gw(), func(r *policy.Request) { r.InteractionID = obs().InteractionID })},

		// design.md's first table: each way in's shape, and the token elsewhere.
		{"entry point: none", with(gw(), func(r *policy.Request) { r.EntryPoint = "" })},
		{"hook: an observation", with(hook(), func(r *policy.Request) { r.Kind = policy.KindObservation })},
		{"connect: a decision", with(obs(), func(r *policy.Request) { r.Kind = policy.KindDecision })},
		{"connect: an approval token", with(obs(), func(r *policy.Request) { r.ApprovalToken = "tok-0001" })},

		// design.md's second table, one failing case per row the spec doesn't cover.
		{"actor: no type", with(gw(), func(r *policy.Request) { r.Actor.Type = "" })},
		{"actor: no issuer", with(gw(), func(r *policy.Request) { r.Actor.Issuer = "" })},
		{"actor: a subject over 512", with(gw(), func(r *policy.Request) { r.Actor.Subject = strings.Repeat("s", 513) })},
		{"actor.group_claims: 257 values", with(gw(), asPerson(slicesOf(257, "g")...))},
		{"actor.group_claims: an empty value", with(gw(), asPerson("approver", ""))},
		{"actor.group_claims: values without HasGroupClaims", with(gw(), func(r *policy.Request) {
			asPerson("approver")(r)
			r.Actor.HasGroupClaims = false
		})},
		{"on_behalf_of: group claims", with(hook(), func(r *policy.Request) {
			r.OnBehalfOf.GroupClaims, r.OnBehalfOf.HasGroupClaims = []string{"approver"}, true
		})},
		{"on_behalf_of: a subject over 512", with(hook(), func(r *policy.Request) { r.OnBehalfOf.Subject = strings.Repeat("t", 513) })},
		{"action: none", with(gw(), func(r *policy.Request) { r.Action = "" })},
		{"action: one that isn't", with(gw(), func(r *policy.Request) { r.Action = "delete" })},
		{"resource: no type", with(gw(), func(r *policy.Request) { r.Resource.Type = "" })},
		{"resource: neither key nor tool", with(gw(), func(r *policy.Request) { r.Resource.Key = "" })},
		{"resource: a key that isn't one", with(gw(), func(r *policy.Request) { r.Resource.Key = "Model X" })},
		{"resource: a key over 128", with(gw(), func(r *policy.Request) { r.Resource.Key = "m" + strings.Repeat("-", 128) })},
		{"resource: a tool with no name", with(gw(), func(r *policy.Request) {
			r.Resource = &policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: "mail"}}
		})},
		{"labels: 65", with(gw(), func(r *policy.Request) { r.Labels = labels(65) })},
		{"labels: an empty id", with(gw(), func(r *policy.Request) { r.Labels = []policy.Label{{Vendor: "microsoft", Account: "northwind-tenant"}} })},
		{"approval_token: over 512", with(gw(), func(r *policy.Request) { r.ApprovalToken = policy.Token(strings.Repeat("k", 513)) })},
		{"refs: a value over 256", with(gw(), func(r *policy.Request) { r.Refs = map[string]string{"correlation_id": strings.Repeat("v", 257)} })},
		{"findings: not JSON", with(gw(), func(r *policy.Request) { r.Findings = map[string]any{"f": make(chan int)} })},
		{"trace_id: over 128", with(gw(), func(r *policy.Request) { r.TraceID = strings.Repeat("0", 129) })},
		{"supersedes_id: on a decision", with(gw(), func(r *policy.Request) { r.SupersedesID = later })},
	}
	for _, c := range refuses {
		t.Run(c.name, func(t *testing.T) {
			err := c.r.Validate()
			if !errors.Is(err, policy.ErrInvalid) {
				t.Fatalf("Validate() = %v, want an error wrapping ErrInvalid", err)
			}
			for _, v := range echoed {
				if strings.Contains(err.Error(), v) {
					t.Errorf("Validate()'s error %q contains a value from the request", err)
				}
			}
		})
	}
}

// The spec's "an error never echoes a value", on its own.
func TestValidateNeverEchoesAValue(t *testing.T) {
	for _, c := range []struct {
		r     policy.Request
		value string
	}{
		{with(gatewayRequest(), func(r *policy.Request) { r.Purpose = "Tenancy Management" }), "Tenancy Management"},
		{with(hookRequest(), func(r *policy.Request) { r.ApprovalToken = "tok-0001" }), "tok-0001"},
	} {
		err := c.r.Validate()
		if err == nil {
			t.Fatalf("Validate() = nil, want an error")
		}
		if strings.Contains(err.Error(), c.value) {
			t.Errorf("Validate()'s error %q contains %q", err, c.value)
		}
	}
}

func TestValidatePreview(t *testing.T) {
	if err := gatewayRequest().ValidatePreview(); err != nil {
		t.Errorf("a gateway request: ValidatePreview() = %v, want nil", err)
	}

	for name, r := range map[string]policy.Request{
		"an approval token":     with(gatewayRequest(), func(r *policy.Request) { r.ApprovalToken = "tok-0001" }),
		"the hook":              hookRequest(),
		"Connect":               observation(),
		"what Validate refuses": with(gatewayRequest(), func(r *policy.Request) { r.Resource = nil }),
	} {
		err := r.ValidatePreview()
		if !errors.Is(err, policy.ErrInvalid) {
			t.Errorf("%s: ValidatePreview() = %v, want an error wrapping ErrInvalid", name, err)
			continue
		}
		if strings.Contains(err.Error(), "tok-0001") {
			t.Errorf("%s: the error %q holds the token", name, err)
		}
	}
}

// slicesOf is n copies of v.
func slicesOf(n int, v string) []string {
	s := make([]string, n)
	for i := range s {
		s[i] = v
	}
	return s
}

// design.md keeps Validate under 2 µs.
func BenchmarkValidate(b *testing.B) {
	for name, r := range map[string]policy.Request{"gateway": gatewayRequest(), "hook with refs and findings": hookRequest()} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if err := r.Validate(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
