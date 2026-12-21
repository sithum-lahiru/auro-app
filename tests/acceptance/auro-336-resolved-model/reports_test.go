//go:build acceptance

package resolvedmodel

import (
	"net/http"
	"strings"
	"testing"
)

// Requirement: A report never holds up or fails a call.
func TestAReportNeverHoldsUpOrFailsACall(t *testing.T) {
	t.Run("the Authorizer can't take reports", func(t *testing.T) {
		// Port 1 on the Authorizer's own address: the host is up, and nothing listens
		// there, so the export's connection is refused.
		st := newStack(t, stackOptions{reports: reportsTo("authorizer:1")})
		st.stub.reset()
		what := "the say-hello request for model-x with a valid token, with the reports' target refusing connections"
		resp := st.gateway.chat(t, sayHello("model-x"), st.token(), nil)
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		if got := text(dig(decodeJSON(resp.body), "choices", 0, "message", "content")); got != stubReply {
			t.Errorf("%s answered choices[0].message.content %q, want the stub upstream's completion, %q:\n%s",
				what, got, stubReply, resp.body)
		}
	})
}

// Requirement: Only a report of an allowed gateway call is kept.
func TestOnlyAReportOfAnAllowedGatewayCallIsKept(t *testing.T) {
	st := newStack(t, stackOptions{reports: withoutReports, publishAuthorizer: true})
	logs := newLogsClient(t, st.authorizer.published(t, authorizerPort+"/tcp"))

	t.Run("a report naming no decision", func(t *testing.T) {
		before := modelResponseCount(t, st.db)
		got := logs.mustExport(t, "naming a random UUID", record{
			attrDecisionID:     newUUID(),
			attrRequestedModel: requestedModelX,
			attrResolvedModel:  "stub-model-a",
		})
		if got.rejected != 1 {
			t.Errorf("the export answered rejected_log_records %d, want 1", got.rejected)
		}
		if after := modelResponseCount(t, st.db); after != before {
			t.Errorf("decisions.model_response went from %d rows to %d, want no new row", before, after)
		}
	})

	t.Run("a report naming a denied decision", func(t *testing.T) {
		denied := st.deniedDecision(t)
		before := modelResponseCount(t, st.db)
		got := logs.mustExport(t, "naming a denied gateway decision", record{
			attrDecisionID:     denied,
			attrRequestedModel: requestedModelX,
			attrResolvedModel:  "stub-model-a",
		})
		if got.rejected != 1 {
			t.Errorf("the export answered rejected_log_records %d, want 1", got.rejected)
		}
		if after := modelResponseCount(t, st.db); after != before {
			t.Errorf("decisions.model_response went from %d rows to %d, want no new row", before, after)
		}
	})

	t.Run("a report sent twice", func(t *testing.T) {
		allowed := st.allowedDecision(t)
		logs.mustExport(t, "naming an allowed gateway decision, resolved as stub-model-a", record{
			attrDecisionID:     allowed,
			attrRequestedModel: requestedModelX,
			attrResolvedModel:  "stub-model-a",
		})
		second := logs.mustExport(t, "naming the same decision, resolved as stub-model-b", record{
			attrDecisionID:     allowed,
			attrRequestedModel: requestedModelX,
			attrResolvedModel:  "stub-model-b",
		})
		rows := modelResponses(t, st.db, allowed)
		if len(rows) != 1 {
			t.Fatalf("decisions.model_response holds %d rows for decision %s, want exactly one", len(rows), allowed)
		}
		wantModel(t, "resolved_model", rows[0].resolved, "stub-model-a")
		if second.rejected != 1 {
			t.Errorf("the second export answered rejected_log_records %d, want 1", second.rejected)
		}
	})

	t.Run("a model id too long", func(t *testing.T) {
		allowed := st.allowedDecision(t)
		got := logs.mustExport(t, "naming an allowed gateway decision with a 257-character resolved model", record{
			attrDecisionID:     allowed,
			attrRequestedModel: requestedModelX,
			attrResolvedModel:  strings.Repeat("m", 257),
		})
		if got.rejected != 1 {
			t.Errorf("the export answered rejected_log_records %d, want 1", got.rejected)
		}
		if rows := modelResponses(t, st.db, allowed); len(rows) != 0 {
			t.Errorf("decisions.model_response holds %d rows for decision %s, want none", len(rows), allowed)
		}
	})
}
