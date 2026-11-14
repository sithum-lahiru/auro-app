package authorizer_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/policy"
)

func TestARequestTheLogCouldNotHold(t *testing.T) {
	const nul = "\x00"
	person := policy.Principal{Type: policy.PrincipalPerson, Issuer: "urn:test:people", Subject: "person-subject-0001"}
	tool := func(connector, name string) *policy.Resource {
		return &policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: connector, Name: name}}
	}
	label := func(vendor, account, id string) []policy.Label {
		return []policy.Label{{Vendor: vendor, Account: account, ID: id}}
	}
	for name, edit := range map[string]func(*policy.Request){
		"the actor's issuer":   func(r *policy.Request) { r.Actor.Issuer += nul },
		"the actor's subject":  func(r *policy.Request) { r.Actor.Subject += nul },
		"the person's issuer":  func(r *policy.Request) { r.OnBehalfOf.Issuer += nul },
		"the person's subject": func(r *policy.Request) { r.OnBehalfOf.Subject += nul },
		"a group claim": func(r *policy.Request) {
			r.Actor, r.OnBehalfOf = person, nil
			r.Actor.GroupClaims, r.Actor.HasGroupClaims = []string{"housing-officers" + nul}, true
		},
		"a tool's connector": func(r *policy.Request) { r.Resource = tool("case-system"+nul, "update_case") },
		"a tool's name":      func(r *policy.Request) { r.Resource = tool("case-system", "update_case"+nul) },
		"a label's vendor":   func(r *policy.Request) { r.Labels = label("vendor"+nul, "account-0001", "label-0001") },
		"a label's account":  func(r *policy.Request) { r.Labels = label("vendor", "account-0001"+nul, "label-0001") },
		"a label's id":       func(r *policy.Request) { r.Labels = label("vendor", "account-0001", "label-0001"+nul) },
		"a ref's value":      func(r *policy.Request) { r.Refs["correlation_id"] += nul },
		"a finding's key":    func(r *policy.Request) { r.Findings = map[string]any{"recipient_domains" + nul: true} },
		"a finding's string": func(r *policy.Request) { r.Findings = map[string]any{"recipient_domains": []any{"example.com" + nul}} },
		"a finding's string, in a Go slice": func(r *policy.Request) {
			r.Findings = map[string]any{"recipient_domains": []string{"example.com" + nul}}
		},
		"a finding's nested key": func(r *policy.Request) { r.Findings = map[string]any{"fields": map[string]any{"name" + nul: true}} },
		"the trace id":           func(r *policy.Request) { r.TraceID = "4bf92f3577b34da6a3ce929d0e0e4736" + nul },
		"the approval token":     func(r *policy.Request) { r.ApprovalToken += nul },
	} {
		f, r := &fake{ev: allowed()}, withToken()
		edit(&r)
		got := decide(t.Context(), f, r)
		if !errors.Is(got.err, policy.ErrInvalid) || !reflect.DeepEqual(got.d, bare(policy.ReasonInvalidRequest)) {
			t.Errorf("%s: got %+v and %v, want a bare deny and ErrInvalid", name, got.d, got.err)
		}
		if e := got.event("authorizer.refused"); len(f.calls) != 0 || e["level"] != "WARN" || e["error"] != got.err.Error() {
			t.Errorf("%s: called %v and logged %v, want nothing called and the refusal logged", name, f.calls, e)
		}
	}
}

func TestTheLogHoldsNoContent(t *testing.T) {
	labelled := gateway()
	labelled.Labels = []policy.Label{{Vendor: "vendor", Account: "account-0001", ID: "label-0001"}}
	invalid, held := withToken(), withToken()
	invalid.Actor.Issuer = ""
	held.Refs["correlation_id"] += "\x00"
	var log string
	for _, got := range []outcome{
		decide(t.Context(), &fake{ev: allowed()}, withToken()),
		decide(t.Context(), &fake{ev: gated()}, hook()),
		decide(t.Context(), &fake{ev: answer(policy.ResultDeny, policy.ReasonUnknownLabel)}, labelled),
		decide(t.Context(), &fake{ev: allowed(), appendErr: errors.New("agent-subject-0004 tok-0001")}, withToken()),
		decide(t.Context(), &fake{}, invalid),
		decide(t.Context(), &fake{}, held),
	} {
		log += got.log
		want := []any{map[string]any{"vendor": "vendor", "account": "account-0001", "id": "label-0001"}}
		if e := got.event("authorizer.unknown_label"); e != nil && (e["level"] != "WARN" || !reflect.DeepEqual(e["labels"], want)) {
			t.Errorf("authorizer.unknown_label is %v, want a warning with the label's vendor, account and id", e)
		}
	}
	for _, msg := range []string{"authorizer.decided", "authorizer.unknown_label", "authorizer.unavailable", "authorizer.refused"} {
		if !strings.Contains(log, msg) {
			t.Errorf("the log holds no %s", msg)
		}
	}
	for _, content := range []string{"agent-subject-0004", "person-subject-0001", "correlation-0001", "example.com", "tok-0001"} {
		if strings.Contains(log, content) {
			t.Errorf("the log holds %s", content)
		}
	}
}
