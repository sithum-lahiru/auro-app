//go:build acceptance

package authorizerserver

import (
	"testing"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
)

// The values of the spec's requests that no log line may hold. All are
// fictional.
const (
	scene2ActorSubject  = "agent-subject-0005"
	scene2PersonSubject = "person-subject-0002"
	scene2Correlation   = "correlation-0001"
	scene2Domain        = "example.com"
	approvalToken       = "tok-0001"
)

func principal(typ authorizerpb.PrincipalType, issuer, subject string) *authorizerpb.Principal {
	return &authorizerpb.Principal{Type: typ, Issuer: issuer, Subject: subject}
}

// keyed is a resource named by its registry key.
func keyed(typ authorizerpb.ResourceType, key string) *authorizerpb.Resource {
	return &authorizerpb.Resource{Type: typ, Ref: &authorizerpb.Resource_Key{Key: key}}
}

// findings is the scene 2 request's findings: one key that holds a list of one
// recipient domain.
func findings(t *testing.T, key, domain string) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(map[string]any{key: []any{domain}})
	if err != nil {
		t.Fatalf("build the findings: %v", err)
	}
	return s
}

// scene2 is the spec's scene 2 request, through the hook's way in. Each call
// returns a new one, so a scenario can change one field of its own.
func scene2(t *testing.T) *authorizerpb.DecideRequest {
	t.Helper()
	return &authorizerpb.DecideRequest{
		EntryPoint:     authorizerpb.EntryPoint_ENTRY_POINT_HOOK,
		Kind:           authorizerpb.Kind_KIND_DECISION,
		Identification: authorizerpb.Identification_IDENTIFICATION_ASSERTED,
		Actor:          principal(authorizerpb.PrincipalType_PRINCIPAL_TYPE_VENDOR_AGENT, agentIssuer, scene2ActorSubject),
		OnBehalfOf:     principal(authorizerpb.PrincipalType_PRINCIPAL_TYPE_PERSON, peopleIssuer, scene2PersonSubject),
		Action:         authorizerpb.Action_ACTION_EXPORT,
		Resource:       keyed(authorizerpb.ResourceType_RESOURCE_TYPE_DATA_SOURCE, "applicant-files"),
		DataClasses:    []authorizerpb.DataClass{authorizerpb.DataClass_DATA_CLASS_PII},
		Refs:           map[string]string{"correlation_id": scene2Correlation},
		Findings:       findings(t, "recipient_domains", scene2Domain),
	}
}

// scene1 is the spec's scene 1 request, through Connect's way in.
func scene1() *authorizerpb.DecideRequest {
	return &authorizerpb.DecideRequest{
		EntryPoint:     authorizerpb.EntryPoint_ENTRY_POINT_CONNECT,
		Kind:           authorizerpb.Kind_KIND_OBSERVATION,
		Identification: authorizerpb.Identification_IDENTIFICATION_OBSERVED,
		Actor:          principal(authorizerpb.PrincipalType_PRINCIPAL_TYPE_VENDOR_AGENT, agentIssuer, "agent-subject-0006"),
		OnBehalfOf:     principal(authorizerpb.PrincipalType_PRINCIPAL_TYPE_PERSON, peopleIssuer, "person-subject-0001"),
		Action:         authorizerpb.Action_ACTION_READ,
		Resource:       keyed(authorizerpb.ResourceType_RESOURCE_TYPE_DATA_SOURCE, "applicant-files"),
		DataClasses:    []authorizerpb.DataClass{authorizerpb.DataClass_DATA_CLASS_PII},
	}
}
