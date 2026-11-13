package policy_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// Fictional issuers for the fixture's identities.
const (
	realm  = "https://id.northwind.example/realms/northwind"
	vendor = "https://vendor.example/applicant-helper"
)

var (
	confidential = policy.Label{Vendor: "m365", Account: "northwind-tenant", ID: "label-applicant-confidential"}
	lookup       = policy.Tool{Connector: "case-mcp", Name: "lookup"}
)

// withNames adds what Resolve maps through: identities, claim mappings under
// two issuers, a tool in the case system and a label.
func withNames(src *policy.Source) {
	src.Identities = []policy.IdentityRow{
		{Issuer: realm, Subject: "maya-sub", Principal: maya},
		{Issuer: realm, Subject: "jordan-sub", Principal: jordan},
		{Issuer: realm, Subject: "intake-client", Principal: intake},
		{Issuer: vendor, Subject: "helper-app", Principal: helper},
	}
	src.ClaimMaps = []policy.ClaimMapRow{
		{Issuer: realm, ClaimValue: "approver", Group: "finance-leads"},
		{Issuer: realm, ClaimValue: "auditor", Group: "auditors"},
		{Issuer: "https://other.example", ClaimValue: "approver", Group: "administrators"},
	}
	ca := "CA"
	src.Resources = append(src.Resources, policy.ResourceRow{Type: policy.ResourceTool, Key: "case-lookup", System: "case-system", Residency: &ca, HasCoverage: true})
	src.Tools = []policy.ToolRow{{Tool: lookup, Key: "case-lookup"}}
	src.Labels = []policy.LabelRow{{Label: confidential, DataClass: "pii"}}
}

func realmPerson(subject string) policy.Principal {
	return policy.Principal{Type: policy.PrincipalPerson, Issuer: realm, Subject: subject}
}

func snapshot(t *testing.T, rules ...string) *policy.Snapshot {
	t.Helper()
	src := northwind()
	withNames(&src)
	withRules(&src, rules...)
	s, err := policy.Build(src)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func read(actor policy.Principal, r policy.Resource) policy.Request {
	return policy.Request{EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
		Actor: actor, Action: policy.ActionRead, Resource: &r}
}

func TestResolve(t *testing.T) {
	s := snapshot(t)
	applicantFiles := policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"}

	// A hook request with a purpose, compared whole, so a field Resolve copies
	// rather than looks up can't be dropped or changed unnoticed.
	t.Run("names to keys, every field carried", func(t *testing.T) {
		r := read(policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: vendor, Subject: "helper-app"}, applicantFiles)
		r.EntryPoint, r.Identification, r.Action = policy.EntryPointHook, policy.IdentificationAsserted, policy.ActionExport
		r.OnBehalfOf, r.Purpose, r.DataClasses = &policy.Principal{Type: policy.PrincipalPerson, Issuer: realm, Subject: "jordan-sub"}, "application_assessment", []policy.DataClass{"internal"}
		c, d := s.Resolve(r)
		want := policy.Call{EntryPoint: policy.EntryPointHook, Actor: helper, OnBehalfOf: &jordan, Action: policy.ActionExport,
			Resource: files, DataClasses: []policy.DataClass{"internal"}, Purpose: "application_assessment"}
		if d != nil || !reflect.DeepEqual(c, want) {
			t.Errorf("Resolve = %+v, %+v; want %+v", c, d, want)
		}
	})

	denials := []struct {
		name, code string
		request    func() policy.Request
	}{
		{"an observed principal, with no key", policy.ReasonUnknownPrincipal, func() policy.Request { return read(realmPerson("observed-sub"), applicantFiles) }},
		{"a vendor agent claimed as an agent on the hook", policy.ReasonUnknownPrincipal, func() policy.Request {
			r := read(policy.Principal{Type: policy.PrincipalAgent, Issuer: vendor, Subject: "helper-app"}, applicantFiles)
			r.EntryPoint, r.Identification = policy.EntryPointHook, policy.IdentificationAsserted
			return r
		}},
		{"a person claimed as the gateway's agent", policy.ReasonUnknownPrincipal, func() policy.Request {
			return read(policy.Principal{Type: policy.PrincipalAgent, Issuer: realm, Subject: "maya-sub"}, applicantFiles)
		}},
		{"a vendor agent claimed as a person on the gateway", policy.ReasonUnknownPrincipal, func() policy.Request {
			return read(policy.Principal{Type: policy.PrincipalPerson, Issuer: vendor, Subject: "helper-app"}, applicantFiles)
		}},
		{"a vendor agent named as the one acted for, on the gateway", policy.ReasonUnknownPrincipal, func() policy.Request {
			r := read(policy.Principal{Type: policy.PrincipalAgent, Issuer: realm, Subject: "intake-client"}, applicantFiles)
			r.OnBehalfOf = &policy.Principal{Type: policy.PrincipalAgent, Issuer: vendor, Subject: "helper-app"}
			return r
		}},
		{"a subject under another issuer", policy.ReasonUnknownPrincipal, func() policy.Request {
			return read(policy.Principal{Type: policy.PrincipalPerson, Issuer: vendor, Subject: "maya-sub"}, applicantFiles)
		}},
		{"acting for someone unregistered", policy.ReasonUnknownPrincipal, func() policy.Request {
			r := read(policy.Principal{Type: policy.PrincipalAgent, Issuer: realm, Subject: "intake-client"}, applicantFiles)
			nobody := realmPerson("nobody-sub")
			r.OnBehalfOf = &nobody
			return r
		}},
		{"an unknown tool", policy.ReasonUnknownResource, func() policy.Request {
			return read(realmPerson("maya-sub"), policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: "case-mcp", Name: "delete"}})
		}},
		{"an observation that names no resource", policy.ReasonUnknownResource, func() policy.Request {
			return policy.Request{EntryPoint: policy.EntryPointConnect, Kind: policy.KindObservation, Identification: policy.IdentificationObserved,
				Actor: policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: vendor, Subject: "helper-app"}, Action: policy.ActionRead}
		}},
		{"a label with no mapping", policy.ReasonUnknownLabel, func() policy.Request {
			r := read(realmPerson("maya-sub"), applicantFiles)
			r.Labels = []policy.Label{confidential, {Vendor: "m365", Account: "northwind-tenant", ID: "label-secret-id"}}
			return r
		}},
	}
	for _, tc := range denials {
		t.Run(tc.name, func(t *testing.T) {
			_, d := s.Resolve(tc.request())
			if d == nil || d.Result != policy.ResultDeny || d.ReasonCode != tc.code || d.Winning.Rule != "" {
				t.Fatalf("Resolve = %+v, want a deny with %s, naming no rule", d, tc.code)
			}
			if d.ID.Version() != 7 || d.ApplyID != applyID {
				t.Errorf("id %s, apply %s; want a UUIDv7 and %s", d.ID, d.ApplyID, applyID)
			}
			if strings.Contains(d.Reason, "-sub") || strings.Contains(d.Reason, "label-secret-id") {
				t.Errorf("reason %q repeats a subject or a label id", d.Reason)
			}
		})
	}

	// The gateway's adapters claim agent for every caller, so there an agent's
	// registered type decides, and the Call carries it.
	t.Run("a vendor agent through the gateway", func(t *testing.T) {
		r := read(policy.Principal{Type: policy.PrincipalAgent, Issuer: vendor, Subject: "helper-app"}, applicantFiles)
		r.OnBehalfOf = &policy.Principal{Type: policy.PrincipalPerson, Issuer: realm, Subject: "maya-sub"}
		c, d := s.Resolve(r)
		if d != nil || c.Actor != helper || c.OnBehalfOf == nil || *c.OnBehalfOf != maya {
			t.Errorf("Resolve = %+v for %+v, %+v; want vendor_agent:applicant-helper for Maya", c.Actor, c.OnBehalfOf, d)
		}
	})

	// The other direction: claimed as a vendor agent, registered as an agent.
	t.Run("an agent claimed as a vendor agent through the gateway", func(t *testing.T) {
		c, d := s.Resolve(read(policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: realm, Subject: "intake-client"}, applicantFiles))
		if d != nil || c.Actor != intake {
			t.Errorf("Resolve = %+v, %+v; want agent:intake-agent", c.Actor, d)
		}
	})

	t.Run("group claims", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			claims []string
			want   []string
		}{
			{"map under the actor's issuer, once each", []string{"approver", "approver", "unmapped"}, []string{"finance-leads"}},
			{"an empty list replaces group_member too", []string{}, []string{}},
		} {
			r := read(realmPerson("jordan-sub"), applicantFiles)
			r.Actor.GroupClaims, r.Actor.HasGroupClaims = tc.claims, true
			c, d := s.Resolve(r)
			if d != nil || !c.HasActorGroups || c.ActorGroups == nil || !slices.Equal(c.ActorGroups, tc.want) {
				t.Errorf("%s: groups %q, has %v, %+v; want %q and HasActorGroups", tc.name, c.ActorGroups, c.HasActorGroups, d, tc.want)
			}
		}
	})

	t.Run("a tool by connector and name", func(t *testing.T) {
		c, d := s.Resolve(read(realmPerson("maya-sub"), policy.Resource{Type: policy.ResourceTool, Tool: lookup}))
		if d != nil || c.Resource != ref("tool", "case-lookup") {
			t.Errorf("resource %+v, %+v; want tool:case-lookup", c.Resource, d)
		}
	})

	t.Run("a label adds its class once", func(t *testing.T) {
		r := read(realmPerson("maya-sub"), applicantFiles)
		r.DataClasses, r.Labels = []policy.DataClass{"internal", "pii"}, []policy.Label{confidential}
		c, d := s.Resolve(r)
		if d != nil || !slices.Equal(c.DataClasses, []policy.DataClass{"internal", "pii"}) {
			t.Errorf("data classes %q, %+v; want [internal pii]", c.DataClasses, d)
		}
	})
}

// The spec's unit-test scenarios, through Resolve then Evaluate.
func TestResolveThenEvaluate(t *testing.T) {
	applicantFiles := policy.Resource{Type: policy.ResourceDataSource, Key: "applicant-files"}
	decide := func(s *policy.Snapshot, r policy.Request) policy.Decision {
		c, d := s.Resolve(r)
		if d != nil {
			return *d
		}
		return s.Evaluate(c)
	}

	t.Run("a group claim that maps to finance-leads", func(t *testing.T) {
		s := snapshot(t, financeReads)
		maya := read(realmPerson("maya-sub"), applicantFiles)
		maya.Actor.GroupClaims, maya.Actor.HasGroupClaims = []string{"approver"}, true
		if d := decide(s, maya); d.Result != policy.ResultAllow || d.Winning.Rule != "finance-reads" {
			t.Errorf("maya with the approver claim: %s %s, want allowed by finance-reads", d.Result, d.ReasonCode)
		}
		// jordan.blake is in finance-leads by group_member, which the claims replace.
		for _, claims := range [][]string{{"unmapped"}, {}} {
			jordan := read(realmPerson("jordan-sub"), applicantFiles)
			jordan.Actor.GroupClaims, jordan.Actor.HasGroupClaims = claims, true
			if d := decide(s, jordan); d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonNoPermit {
				t.Errorf("jordan with claims %q: %s %s, want no_permit", claims, d.Result, d.ReasonCode)
			}
		}
	})

	t.Run("a route on the hook denies, through Resolve", func(t *testing.T) {
		s := snapshot(t, invokeModels)
		r := read(policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: vendor, Subject: "helper-app"}, policy.Resource{Type: policy.ResourceModel, Key: "model-x"})
		r.EntryPoint, r.Identification, r.Action, r.DataClasses = policy.EntryPointHook, policy.IdentificationAsserted, policy.ActionInvoke, []policy.DataClass{"pii"}
		r.OnBehalfOf = &policy.Principal{Type: policy.PrincipalPerson, Issuer: realm, Subject: "jordan-sub"}
		if d := decide(s, r); d.Result != policy.ResultDeny || d.Winning.Rule != "pii-to-approved-model" || d.RoutedTo != "" {
			t.Errorf("%s %s, winning %q, routed to %q; want a deny on the route, not routed", d.Result, d.ReasonCode, d.Winning.Rule, d.RoutedTo)
		}
	})

	t.Run("a label evaluated as its class", func(t *testing.T) {
		s := snapshot(t)
		export := read(policy.Principal{Type: policy.PrincipalVendorAgent, Issuer: vendor, Subject: "helper-app"}, applicantFiles)
		export.Action, export.Labels = policy.ActionExport, []policy.Label{confidential}
		if d := decide(s, export); d.ReasonCode != policy.ReasonForbidden || d.Winning.Rule != "no-pii-export-by-vendor-agents" {
			t.Errorf("an export labelled confidential: %s, winning %q; want forbidden by no-pii-export-by-vendor-agents", d.ReasonCode, d.Winning.Rule)
		}
	})
}
