package policy_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// gatewayRequest is the spec's gateway request, which other cases change one
// field at a time.
func gatewayRequest() policy.Request {
	return policy.Request{
		EntryPoint:     policy.EntryPointGateway,
		Kind:           policy.KindDecision,
		Identification: policy.IdentificationSigned,
		Actor: policy.Principal{
			Type:    policy.PrincipalAgent,
			Issuer:  "http://127.0.0.1:8081/realms/auro",
			Subject: "b0000000-0000-4000-8000-000000000004",
		},
		Action:      policy.ActionInvoke,
		Resource:    &policy.Resource{Type: policy.ResourceModel, Key: "model-x"},
		DataClasses: []policy.DataClass{policy.DataClassPII},
	}
}

// with is r after change.
func with(r policy.Request, change func(*policy.Request)) policy.Request {
	change(&r)
	return r
}

func TestTokenNeverPrints(t *testing.T) {
	r := with(gatewayRequest(), func(r *policy.Request) { r.ApprovalToken = "tok-0001" })

	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("decide", slog.Any("request", r))
	marshalled, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	for how, out := range map[string]string{
		"%v":                     fmt.Sprintf("%v", r),
		"%+v":                    fmt.Sprintf("%+v", r),
		"%#v":                    fmt.Sprintf("%#v", r),
		"slog.Any, JSON handler": logged.String(),
		"json.Marshal":           string(marshalled),
	} {
		if strings.Contains(out, "tok-0001") {
			t.Errorf("%s shows the token: %s", how, out)
		}
		if !strings.Contains(out, "[redacted]") {
			t.Errorf("%s doesn't say [redacted]: %s", how, out)
		}
	}
}

func TestConstants(t *testing.T) {
	if policy.ApplyChannel != "auro_apply" {
		t.Errorf("ApplyChannel = %q, want auro_apply", policy.ApplyChannel)
	}
	got := []string{
		policy.ReasonAllowed, policy.ReasonRouted, policy.ReasonForbidden, policy.ReasonNoPermit,
		policy.ReasonApprovalRequired, policy.ReasonApprovalInvalid, policy.ReasonUnknownPrincipal,
		policy.ReasonUnknownResource, policy.ReasonUnknownLabel, policy.ReasonRouteConflict,
		policy.ReasonEvaluationError, policy.ReasonInvalidRequest, policy.ReasonUnavailable,
	}
	want := []string{
		"allowed", "routed", "forbidden", "no_permit", "approval_required", "approval_invalid",
		"unknown_principal", "unknown_resource", "unknown_label", "route_conflict", "evaluation_error",
		"invalid_request", "unavailable",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the reason codes are %q, want %q", got, want)
	}
}
