//go:build acceptance

package authorizerbinary

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
)

// Requirement: Every decision is recorded, and nothing else is. This change
// splits the writer's build into resolve and the row (design.md, "Interfaces"),
// so every column these scenarios name is checked again on the binary.
func TestEveryDecisionIsRecordedAndNothingElseIs(t *testing.T) {
	// The running Authorizer, which every scenario here reuses.
	e := newSeededEnv(t)
	a := e.start(t)

	t.Run("the row for scene 2", func(t *testing.T) {
		resp, err := a.decide(t, scene2(t))
		wantCode(t, err, codes.OK)
		row := e.theRow(t, decisionID(t, resp))

		for _, want := range []struct{ column, value string }{
			{"entry_point", "hook"},
			{"kind", "decision"},
			{"identification", "asserted"},
			{"action", "export"},
			{"result", "deny"},
			{"reason_code", "forbidden"},
		} {
			if got := row[want.column]; got != want.value {
				t.Errorf("the row's %s is %v, want %s", want.column, got, want.value)
			}
		}
		for _, want := range []struct {
			column string
			value  any
		}{
			{"data_classes", []any{"pii"}},
			{"refs", map[string]any{"correlation_id": scene2Correlation}},
			{"findings", map[string]any{"recipient_domains": []any{scene2Domain}}},
		} {
			if got := row[want.column]; !reflect.DeepEqual(got, want.value) {
				t.Errorf("the row's %s is %v, want %v", want.column, got, want.value)
			}
		}

		if got := resp.GetApplyId(); !uuidPattern.MatchString(got) {
			t.Errorf("the returned apply_id is %q, want a UUID", got)
		}
		rule := e.idByKey(t, "registry.rule", "no-pii-export-by-vendor-agents")
		for _, want := range []struct{ column, what, id string }{
			{"actor_id", "the principal keyed applicant-helper", e.idByKey(t, "registry.principal", "applicant-helper")},
			{"on_behalf_of_id", "the principal keyed jordan.blake", e.idByKey(t, "registry.principal", "jordan.blake")},
			{"resource_id", "the resource keyed applicant-files", e.idByKey(t, "registry.resource", "applicant-files")},
			{"winning_rule_id", "the rule keyed no-pii-export-by-vendor-agents", rule},
			{"apply_id", "the returned apply_id", resp.GetApplyId()},
		} {
			if got := stringAt(row, want.column); got == "" || !strings.EqualFold(got, want.id) {
				t.Errorf("the row's %s is %v, want %s, %s", want.column, row[want.column], want.what, want.id)
			}
		}
		if stringAt(row, "winning_policy_id") == "" {
			t.Errorf("the row's winning_policy_id is %v, want it set", row["winning_policy_id"])
		}

		matched, _ := row["matched"].([]any)
		found := false
		for _, entry := range matched {
			m, _ := entry.(map[string]any)
			if strings.EqualFold(stringAt(m, "rule_id"), rule) && m["effect"] == "deny" {
				found = true
			}
		}
		if !found {
			t.Errorf("the row's matched is %v, want an entry whose rule_id is %s and whose effect is deny", row["matched"], rule)
		}

		if ms, ok := row["latency_ms"].(float64); !ok || ms < 0 {
			t.Errorf("the row's latency_ms is %v, want zero or more", row["latency_ms"])
		}
		if row["failure"] != false {
			t.Errorf("the row's failure is %v, want false", row["failure"])
		}
		for _, column := range []string{"approval_id", "usage", "prev_hash", "hash"} {
			if row[column] != nil {
				t.Errorf("the row's %s is %v, want null", column, row[column])
			}
		}
	})

	t.Run("an observation's row is there when Decide returns", func(t *testing.T) {
		resp, err := a.decide(t, scene1())
		wantCode(t, err, codes.OK)

		// Read at once, with no wait: Connect's row is written before the answer.
		rows := e.decisionRows(t, decisionID(t, resp))
		if len(rows) != 1 {
			t.Fatalf("the log holds %d rows with the returned decision_id when Decide returns, want 1", len(rows))
		}
		for _, want := range []struct{ column, value string }{
			{"entry_point", "connect"},
			{"kind", "observation"},
			{"identification", "observed"},
			{"result", "deny"},
		} {
			if got := rows[0][want.column]; got != want.value {
				t.Errorf("the row's %s is %v, want %s", want.column, got, want.value)
			}
		}
	})

	t.Run("an actor nobody registered", func(t *testing.T) {
		const subject = "agent-subject-9999"
		known := allStrings(t, e.db, `SELECT id::text FROM registry.principal`)
		req := scene2(t)
		req.Actor.Subject = subject

		resp, err := a.decide(t, req)
		wantCode(t, err, codes.OK)
		if resp.GetResult() != authorizerpb.Result_RESULT_DENY || resp.GetReasonCode() != "unknown_principal" {
			t.Errorf("the answer is %s with reason code %q, want RESULT_DENY with unknown_principal",
				resp.GetResult(), resp.GetReasonCode())
		}
		if resp.GetWinning() != nil {
			t.Errorf("the answer's winning names the rule %q, want no winning", resp.GetWinning().GetRule())
		}

		actor := stringAt(e.theRow(t, decisionID(t, resp)), "actor_id")
		if !uuidPattern.MatchString(actor) {
			t.Fatalf("the row's actor_id is %q, want a principal's id", actor)
		}
		if slices.Contains(known, actor) {
			t.Errorf("the row's actor_id is %s, a principal the registry already held, want a new one", actor)
		}
		principals := jsonRows(t, e.db, `SELECT to_jsonb(p)::text FROM registry.principal p WHERE p.id = $1::uuid`, actor)
		if len(principals) != 1 {
			t.Fatalf("registry.principal holds %d rows with the row's actor_id, want 1", len(principals))
		}
		if p := principals[0]; p["type"] != "vendor_agent" || p["source"] != "observed" || p["key"] != nil {
			t.Errorf("the new principal has type %v, source %v and key %v, want vendor_agent, observed and no key",
				p["type"], p["source"], p["key"])
		}
		identities := jsonRows(t, e.db, `
			SELECT to_jsonb(i)::text FROM registry.principal_identity i
			WHERE i.issuer = $1::text AND i.subject = $2::text`, agentIssuer, subject)
		if len(identities) != 1 {
			t.Fatalf("registry.principal_identity holds %d rows for the unregistered subject under %s, want 1",
				len(identities), agentIssuer)
		}
		if id := identities[0]; !strings.EqualFold(stringAt(id, "principal_id"), actor) || id["source"] != "observed" {
			t.Errorf("the identity belongs to %v with source %v, want the row's actor, %s, and observed",
				id["principal_id"], id["source"], actor)
		}
		afterFirst := e.principalCount(t)

		again, err := a.decide(t, req)
		wantCode(t, err, codes.OK)
		if got := stringAt(e.theRow(t, decisionID(t, again)), "actor_id"); !strings.EqualFold(got, actor) {
			t.Errorf("the second row's actor_id is %q, want the first row's, %s", got, actor)
		}
		if after := e.principalCount(t); after != afterFirst {
			t.Errorf("registry.principal went from %d rows to %d on the second decision, want no further row", afterFirst, after)
		}
	})

	t.Run("a resource nobody registered", func(t *testing.T) {
		req := scene2(t)
		req.Resource = keyed(authorizerpb.ResourceType_RESOURCE_TYPE_DATA_SOURCE, "shadow-db")

		resp, err := a.decide(t, req)
		wantCode(t, err, codes.OK)
		if resp.GetResult() != authorizerpb.Result_RESULT_DENY || resp.GetReasonCode() != "unknown_resource" {
			t.Errorf("the answer is %s with reason code %q, want RESULT_DENY with unknown_resource",
				resp.GetResult(), resp.GetReasonCode())
		}
		if row := e.theRow(t, decisionID(t, resp)); row["resource_id"] != nil {
			t.Errorf("the row's resource_id is %v, want null", row["resource_id"])
		}
	})

	t.Run("a request the log couldn't hold", func(t *testing.T) {
		e.settle(t)
		before := e.decisionCount(t)

		// U+0000 in a ref's value, a finding's value, a finding's key and a tool's
		// name, each on its own scene 2 request.
		inRef := scene2(t)
		inRef.Refs = map[string]string{"correlation_id": "correlation-\x00"}
		inFinding := scene2(t)
		inFinding.Findings = findings(t, "recipient_domains", scene2Domain+"\x00")
		inFindingKey := scene2(t)
		inFindingKey.Findings = findings(t, "recipient_domains\x00", scene2Domain)
		inToolName := scene2(t)
		inToolName.Resource = &authorizerpb.Resource{
			Type: authorizerpb.ResourceType_RESOURCE_TYPE_TOOL,
			Ref:  &authorizerpb.Resource_Tool{Tool: &authorizerpb.Tool{Connector: "case-system", Name: "update_case\x00"}},
		}

		for _, c := range []struct {
			what string
			req  *authorizerpb.DecideRequest
		}{
			{"after correlation- in its ref correlation_id", inRef},
			{"at the end of its finding", inFinding},
			{"at the end of its finding's key", inFindingKey},
			{"at the end of its tool's name", inToolName},
		} {
			_, err := a.decide(t, c.req)
			if got := status.Code(err); got != codes.InvalidArgument {
				t.Errorf("the scene 2 request with a NUL character %s returned %s, want INVALID_ARGUMENT", c.what, got)
			}
		}
		// The scenario's own 5 seconds, which is rowWait.
		e.wantLogUnchanged(t, before)
	})
}
