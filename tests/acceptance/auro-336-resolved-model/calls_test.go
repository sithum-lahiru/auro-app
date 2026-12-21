//go:build acceptance

package resolvedmodel

import (
	"maps"
	"net/http"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// Requirement: Each allowed model call records the model that served it.
func TestEachAllowedModelCallRecordsTheModelThatServedIt(t *testing.T) {
	t.Run("the config", func(t *testing.T) {
		blocks := map[string]map[string]any{}
		for _, file := range configFiles {
			t.Run(filepath.Base(file), func(t *testing.T) {
				otlp, ok := dig(parseYAML(t, file), "frontendPolicies", "logging", "otlp").(map[string]any)
				if !ok {
					t.Fatalf("%s has no frontendPolicies.logging.otlp mapping", file)
				}
				blocks[file] = otlp
				wantReportBlock(t, file, otlp)
			})
		}
		shipped, laptop := blocks[shippedConfig], blocks[laptopConfig]
		if shipped != nil && laptop != nil && !reflect.DeepEqual(shipped, laptop) {
			t.Errorf("the two files' frontendPolicies.logging.otlp blocks differ, want the same block:\n%s: %v\n%s: %v",
				shippedConfig, shipped, laptopConfig, laptop)
		}
	})

	st := newStack(t, stackOptions{})

	t.Run("a plain call", func(t *testing.T) {
		st.stub.reset()
		st.stub.answerWith("stub-model-2026-12-01", stubReply)
		what := "the say-hello request for model-x with a valid token"
		resp, decision := st.call(t, what, sayHello("model-x"), st.token(), nil)
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		row := st.mustResponse(t, what, decision.id)
		if row.decisionID != decision.id {
			t.Errorf("the row's decision_id is %s, want %s, the call's decisions.decision row's id", row.decisionID, decision.id)
		}
		if want := resourceID(t, st.db, "model-x"); row.modelID != want {
			t.Errorf("the row's model_id is %s, want %s, the resource keyed model-x", row.modelID, want)
		}
		wantModel(t, "requested_model", row.requested, requestedModelX)
		wantModel(t, "resolved_model", row.resolved, "stub-model-2026-12-01")
	})

	t.Run("a streamed call", func(t *testing.T) {
		st.stub.reset()
		st.stub.answerWith("stub-model-2026-12-01", stubReply)
		what := `the say-hello request for model-x with "stream": true and a valid token`
		resp, decision := st.call(t, what, streamed(sayHello("model-x")), st.token(), nil)
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		events := streamEvents(resp.body)
		if len(events) < 2 || events[len(events)-1] != "[DONE]" {
			t.Errorf("%s answered %d events, want the stream to its end, [DONE]:\n%s", what, len(events), resp.body)
		}
		if !strings.Contains(string(resp.body), stubReply) {
			t.Errorf("%s's stream doesn't carry the stub's reply:\n%s", what, resp.body)
		}
		row := st.mustResponse(t, what, decision.id)
		wantModel(t, "resolved_model", row.resolved, "stub-model-2026-12-01")
	})

	t.Run("a moved call", func(t *testing.T) {
		st.stub.reset()
		st.stub.answerWith("stub-model-2026-12-02", stubReply)
		what := "the Chat Completions request for model-x with a valid token and x-auro-data-classes: pii"
		resp, decision := st.call(t, what, sayHello("model-x"), st.token(), http.Header{"X-Auro-Data-Classes": {"pii"}})
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		row := st.mustResponse(t, what, decision.id)
		if want := resourceID(t, st.db, "model-y"); row.modelID != want {
			t.Errorf("the row's model_id is %s, want %s, the resource keyed model-y", row.modelID, want)
		}
		wantModel(t, "requested_model", row.requested, requestedModelY)
		wantModel(t, "resolved_model", row.resolved, "stub-model-2026-12-02")
	})

	t.Run("a call to Model C", func(t *testing.T) {
		st.stub.reset()
		st.stub.answerWith("stub-claude-2026-12-01", stubReply)
		what := "the say-hello request for model-c with a valid token"
		resp, decision := st.call(t, what, sayHello("model-c"), st.token(), nil)
		if !st.wantStatus(t, what, resp, http.StatusOK) {
			return
		}
		var paths []string
		for _, req := range st.stub.requests() {
			paths = append(paths, req.path)
		}
		if !slices.Equal(paths, []string{"/v1/messages"}) {
			t.Errorf("for %s the stub received %q, want it answered once on /v1/messages", what, paths)
		}
		row := st.mustResponse(t, what, decision.id)
		if want := resourceID(t, st.db, "model-c"); row.modelID != want {
			t.Errorf("the row's model_id is %s, want %s, the resource keyed model-c", row.modelID, want)
		}
		wantModel(t, "requested_model", row.requested, requestedModelC)
		wantModel(t, "resolved_model", row.resolved, "stub-claude-2026-12-01")
	})

	t.Run("the provider names no model", func(t *testing.T) {
		st.stub.reset()
		st.stub.answerWith("", stubReply)
		what := "the say-hello request for model-x with a valid token, answered with no model"
		_, decision := st.call(t, what, sayHello("model-x"), st.token(), nil)
		if decision.result != "allow" {
			t.Fatalf("setup: %s left a %s decision, want allow", what, decision.result)
		}
		row := st.mustResponse(t, what, decision.id)
		if row.resolved != nil {
			t.Errorf("the row's resolved_model is %s, want null", show(row.resolved))
		}
	})

	t.Run("a denied call", func(t *testing.T) {
		st.stub.reset()
		what := "the say-hello request with a valid token whose azp is unknown-agent"
		resp, decision := st.call(t, what, sayHello("model-x"), st.keys.token("unknown-agent"), nil)
		st.wantStatus(t, what, resp, http.StatusForbidden)
		time.Sleep(reportWait)
		if rows := modelResponses(t, st.db, decision.id); len(rows) != 0 {
			t.Errorf("10 seconds after %s, decisions.model_response holds %d rows for its decision %s, want none: %+v",
				what, len(rows), decision.id, rows)
		}
	})
}

// reportAttributes are the attributes the report adds, exactly.
var reportAttributes = []string{attrDecisionID, attrRequestedModel, attrResolvedModel}

// decisionIDFilter is a CEL filter that needs extauthz's decision_id: has() on it,
// or a test of it against null or the empty string.
var decisionIDFilter = regexp.MustCompile(`\bextauthz\.decision_id\b`)

// wantReportBlock wants the otlp block to send to authorizer:9090 over gRPC, only
// for a call whose extauthz metadata holds a decision id, adding exactly the three
// attributes, the decision id's from extauthz.decision_id.
func wantReportBlock(t *testing.T, file string, otlp map[string]any) {
	t.Helper()
	if host := text(otlp["host"]); host != "authorizer:9090" {
		t.Errorf("%s's otlp block sends to host %v, want authorizer:9090", file, otlp["host"])
	}
	if protocol := text(otlp["protocol"]); protocol != "grpc" {
		t.Errorf("%s's otlp block has protocol %v, want grpc", file, otlp["protocol"])
	}
	if filter := text(otlp["filter"]); !decisionIDFilter.MatchString(filter) {
		t.Errorf("%s's otlp block has filter %q, want one that keeps only a call whose extauthz metadata holds a decision id", file, filter)
	}
	add, ok := dig(otlp, "fields", "add").(map[string]any)
	if !ok {
		t.Fatalf("%s's otlp block has no fields.add mapping", file)
	}
	if got := slices.Sorted(maps.Keys(add)); !slices.Equal(got, reportAttributes) {
		t.Errorf("%s's otlp block adds %q, want exactly %q", file, got, reportAttributes)
	}
	if got := strings.TrimSpace(text(add[attrDecisionID])); got != "extauthz.decision_id" {
		t.Errorf("%s's otlp block sets %s to %q, want extauthz.decision_id", file, attrDecisionID, got)
	}
}
