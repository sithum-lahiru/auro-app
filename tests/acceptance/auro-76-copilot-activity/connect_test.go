//go:build acceptance

package copilotactivity

import (
	"net/http"
	"testing"
	"time"
)

// The names the scenarios use. All are fictional Northwind values, and the
// issuer URIs are design.md's "Who is who".
const (
	vendor         = "microsoft"
	tenant         = "northwind-tenant"
	copilotIssuer  = "urn:auro:microsoft:copilot"
	copilotSubject = "microsoft-365-copilot"
	labelPI        = "nw-label-pi"
	labelGeneral   = "nw-label-general"
	applicantFiles = "applicant-files"

	kindLabels = "labels"
	kindExport = "interaction_export"
	kindAudit  = "audit"

	runsPath = "/api/v1/connect-runs"
)

// entraIssuer is a person's issuer in tenant: the string the console's Entra
// issuer uses.
func entraIssuer(tenant string) string {
	return "https://login.microsoftonline.com/" + tenant + "/v2.0"
}

// actor is the contract's ConnectActor.
type actor struct {
	Type    string `json:"type"`
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}

// copilot is Microsoft 365 Copilot, as Connect names it.
var copilot = actor{Type: "vendor_agent", Issuer: copilotIssuer, Subject: copilotSubject}

// person is a Northwind person in tenant, by their Entra object id.
func person(subject string) *actor {
	return &actor{Type: "person", Issuer: entraIssuer(tenant), Subject: subject}
}

// newPerson is a Northwind person whom no row names yet.
func newPerson(name string) *actor {
	return person("nw-oid-" + name + "-" + randomHex(6))
}

// item is the contract's ConnectItem.
type item struct {
	Ref          string `json:"ref"`
	ResourceKey  string `json:"resourceKey,omitempty"`
	LabelAtRead  string `json:"labelAtRead,omitempty"`
	LabelAtCheck string `json:"labelAtCheck,omitempty"`
}

// atCheck is a file in the applicant files site as the export saw it, and atRead
// as the audit saw it. An empty label is no label.
func atCheck(ref, label string) item {
	return item{Ref: ref, ResourceKey: applicantFiles, LabelAtCheck: label}
}

func atRead(ref, label string) item {
	return item{Ref: ref, ResourceKey: applicantFiles, LabelAtRead: label}
}

// interaction is the contract's ConnectInteraction.
type interaction struct {
	ThreadRef  string `json:"threadRef"`
	MessageRef string `json:"messageRef"`
	OccurredAt string `json:"occurredAt"`
	Agent      actor  `json:"agent"`
	Person     *actor `json:"person,omitempty"`
	Items      []item `json:"items"`
	AppClass   string `json:"appClass,omitempty"`
}

// prompt is Copilot reading items for who at when. A nil who is an audit record
// with no person.
func prompt(thread, message string, who *actor, when string, items ...item) interaction {
	if items == nil {
		items = []item{}
	}
	return interaction{ThreadRef: thread, MessageRef: message, OccurredAt: when, Agent: copilot, Person: who, Items: items}
}

// label is the contract's ConnectLabel.
type label struct {
	ExternalID string `json:"externalId"`
	Name       string `json:"name,omitempty"`
}

// run is the contract's ConnectRun.
type run struct {
	ID         string  `json:"id"`
	SourceID   string  `json:"sourceId"`
	Kind       string  `json:"kind"`
	Status     string  `json:"status"`
	Cursor     *string `json:"cursor"`
	StartedAt  string  `json:"startedAt"`
	FinishedAt *string `json:"finishedAt"`
}

// labelResult is the contract's ConnectLabelResult.
type labelResult struct {
	Upserted int `json:"upserted"`
	Retired  int `json:"retired"`
}

// interactionResult is the contract's ConnectInteractionResult.
type interactionResult struct {
	ThreadRef     string `json:"threadRef"`
	MessageRef    string `json:"messageRef"`
	InteractionID string `json:"interactionId"`
	Status        string `json:"status"`
	DecisionID    string `json:"decisionId"`
}

// batchResult is the contract's ConnectInteractionBatchResult.
type batchResult struct {
	Results []interactionResult `json:"results"`
}

// base is when the fictional prompts happen. Scenarios that share a person or a
// window take hours apart.
var base = time.Date(2026, 11, 6, 8, 0, 0, 0, time.UTC)

// at is base plus offset, as the contract's utcDateTime.
func at(offset time.Duration) string {
	return base.Add(offset).Format(time.RFC3339)
}

func bearer(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}}
}

// runCreate is the contract's ConnectRunCreate for Microsoft.
func runCreate(kind, account string) map[string]string {
	return map[string]string{"vendor": vendor, "kind": kind, "accountRef": account}
}

// batchOf is the contract's ConnectInteractionBatch.
func batchOf(interactions ...interaction) map[string]any {
	return map[string]any{"interactions": interactions}
}

// call is one request with Connect's token.
func (s *stack) call(t *testing.T, method, path string, body any) response {
	t.Helper()
	return s.r.do(t, method, path, bearer(s.token), body)
}

func (s *stack) tryOpen(t *testing.T, kind, account string) response {
	t.Helper()
	return s.call(t, http.MethodPost, runsPath, runCreate(kind, account))
}

// open opens a run and wants 201.
func (s *stack) open(t *testing.T, kind, account string) run {
	t.Helper()
	resp := s.tryOpen(t, kind, account)
	if resp.status != http.StatusCreated {
		t.Fatalf("opening a %s run for %s answered %d, want 201:\n%s", kind, account, resp.status, resp.body)
	}
	return decode[run](t, resp)
}

func (s *stack) putLabels(t *testing.T, runID string, labels []label) response {
	t.Helper()
	return s.call(t, http.MethodPut, runsPath+"/"+runID+"/labels", map[string]any{"labels": labels})
}

func (s *stack) putInteractions(t *testing.T, runID string, body any) response {
	t.Helper()
	return s.call(t, http.MethodPut, runsPath+"/"+runID+"/interactions", body)
}

// succeed closes a run as succeeded. An empty cursorAfter is left out.
func (s *stack) succeed(t *testing.T, runID, cursorAfter string, recordsRead int) response {
	t.Helper()
	body := map[string]any{"recordsRead": recordsRead}
	if cursorAfter != "" {
		body["cursorAfter"] = cursorAfter
	}
	return s.call(t, http.MethodPost, runsPath+"/"+runID+"/succeed", body)
}

func (s *stack) fail(t *testing.T, runID, code string) response {
	t.Helper()
	return s.call(t, http.MethodPost, runsPath+"/"+runID+"/fail", map[string]any{"code": code})
}

// finish ends a run the way design.md's Connect does after a write that answered
// status: succeed on 200, fail with authorizer_unavailable on 503, and fail with
// rejected_batch on anything else. The cursor stays where it was.
func (s *stack) finish(t *testing.T, runID string, status, recordsRead int) {
	t.Helper()
	var closed response
	switch status {
	case http.StatusOK:
		closed = s.succeed(t, runID, "", recordsRead)
	case http.StatusServiceUnavailable:
		closed = s.fail(t, runID, "authorizer_unavailable")
	default:
		closed = s.fail(t, runID, "rejected_batch")
	}
	if closed.status != http.StatusOK {
		t.Errorf("closing run %s answered %d, want 200:\n%s", runID, closed.status, closed.body)
	}
}

// labelsRun is one labels run: open, send the catalogue, close. It returns what
// the catalogue answered.
func (s *stack) labelsRun(t *testing.T, account string, labels []label) response {
	t.Helper()
	r := s.open(t, kindLabels, account)
	resp := s.putLabels(t, r.ID, labels)
	s.finish(t, r.ID, resp.status, len(labels))
	return resp
}

// batch is one export or audit run of one batch: open, send, close. It returns
// what the batch answered.
func (s *stack) batch(t *testing.T, kind, account string, interactions ...interaction) response {
	t.Helper()
	return s.batchBody(t, kind, account, batchOf(interactions...), len(interactions))
}

// batchBody is batch with a body of the test's own making.
func (s *stack) batchBody(t *testing.T, kind, account string, body any, recordsRead int) response {
	t.Helper()
	r := s.open(t, kind, account)
	resp := s.putInteractions(t, r.ID, body)
	s.finish(t, r.ID, resp.status, recordsRead)
	return resp
}

// export and audit are batch for the scenarios' own tenant.
func (s *stack) export(t *testing.T, interactions ...interaction) response {
	t.Helper()
	return s.batch(t, kindExport, tenant, interactions...)
}

func (s *stack) audit(t *testing.T, interactions ...interaction) response {
	t.Helper()
	return s.batch(t, kindAudit, tenant, interactions...)
}

// results wants a batch's answer to be 200 with want results, and returns them.
func (s *stack) results(t *testing.T, resp response, want int) []interactionResult {
	t.Helper()
	if resp.status != http.StatusOK {
		t.Fatalf("the interactions batch answered %d, want 200:\n%s\n%s", resp.status, resp.body, s.authz.unseenReport())
	}
	got := decode[batchResult](t, resp).Results
	if len(got) != want {
		t.Fatalf("the batch answered %d results, want %d:\n%s", len(got), want, resp.body)
	}
	return got
}
