//go:build acceptance

package approvalsservice

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/teamsbot"
)

// stubAnswer is one answer the stub bot gives to POST /api/notify.
type stubAnswer struct {
	status int
	body   string
}

var (
	// deliveredAnswer is "one card"'s answer, and the stub's default.
	deliveredAnswer = stubAnswer{http.StatusOK, `{"delivered": true, "refs": {"conversation": "c-1"}}`}
	// unreachableAnswer is a CardDelivery for an approver the channel can't reach.
	unreachableAnswer = stubAnswer{http.StatusOK, `{"delivered": false, "refs": {}}`}
	// failedAnswer is a failed send.
	failedAnswer = stubAnswer{http.StatusInternalServerError, `{"error": "the Northwind bot is down"}`}
)

// botRequest is one request the stub received, as it arrived.
type botRequest struct {
	method        string
	path          string
	authorization string
	contentType   string
	body          []byte
	card          map[string]any // the body, when it is a JSON object
}

// botStub is an httptest stand-in for the Teams bot's /api/notify (design.md,
// "The bot's endpoint"). It records every request, and answers each approval's
// requests from that approval's script, or deliveredAnswer without one.
type botStub struct {
	url   string
	token string // the notify token the registry is given, and should send

	mu      sync.Mutex
	got     []botRequest
	scripts map[string][]stubAnswer // by approvalId
}

func newBotStub(t *testing.T) *botStub {
	t.Helper()
	s := &botStub{token: "northwind-notify-" + randomHex(24), scripts: map[string][]stubAnswer{}}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// script sets how the stub answers an approval's cards: the nth request for it
// gets the nth answer, and every request past the script gets the last one.
func (s *botStub) script(approval uuid.UUID, answers ...stubAnswer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scripts[approval.String()] = answers
}

func (s *botStub) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	req := botRequest{
		method:        r.Method,
		path:          r.URL.Path,
		authorization: r.Header.Get("Authorization"),
		contentType:   r.Header.Get("Content-Type"),
		body:          body,
	}
	_ = json.Unmarshal(body, &req.card)

	s.mu.Lock()
	s.got = append(s.got, req)
	answer := deliveredAnswer
	approval := strings.ToLower(str(req.card["approvalId"]))
	if script := s.scripts[approval]; approval != "" && len(script) > 0 {
		n := 0
		for _, earlier := range s.got {
			if strings.EqualFold(str(earlier.card["approvalId"]), approval) {
				n++
			}
		}
		answer = script[min(n, len(script))-1]
	}
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(answer.status)
	_, _ = io.WriteString(w, answer.body)
}

// requestsFor is every request whose card names the approval, in order.
func (s *botStub) requestsFor(approval uuid.UUID) []botRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []botRequest
	for _, r := range s.got {
		if strings.EqualFold(str(r.card["approvalId"]), approval.String()) {
			out = append(out, r)
		}
	}
	return out
}

// describe lists what the stub received, by path and ids, for failure messages.
func (s *botStub) describe() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	for i, r := range s.got {
		fmt.Fprintf(&b, "%d. %s %s approvalId=%v notificationId=%v\n",
			i+1, r.method, r.path, r.card["approvalId"], r.card["notificationId"])
	}
	if b.Len() == 0 {
		return "(no requests)"
	}
	return b.String()
}

// notifier is a Notifier on e's database with its own pool for the lock, as a
// replica has, logging to e's capture. With a stub, its Sender is a
// teamsbot.Client pointed at the stub with the stub's notify token; with nil,
// it has no Sender.
func (e *env) notifier(t *testing.T, service *approvals.Service, stub *botStub) *approvals.Notifier {
	t.Helper()
	n := &approvals.Notifier{
		Service: service,
		Pool:    e.newPool(t),
		Every:   3 * time.Second,
		Logger:  e.logger,
	}
	if stub != nil {
		n.Sender = teamsbot.New(stub.url, stub.token)
	}
	return n
}

// tick runs one tick of the only notifier on e's database, wants it to have
// held the lock, and returns Once's error, which a failed send may or may not
// be.
func (e *env) tick(t *testing.T, n *approvals.Notifier) error {
	t.Helper()
	held, err := n.Once(t.Context())
	if !held {
		t.Fatalf("Once reports that the only notifier on this database did not hold the lock (error: %v)\nlog:\n%s",
			err, e.log.tail())
	}
	return err
}

// mustTick is tick, failing the test on an error.
func (e *env) mustTick(t *testing.T, n *approvals.Notifier) {
	t.Helper()
	if err := e.tick(t, n); err != nil {
		t.Fatalf("a tick failed: %v\nlog:\n%s", err, e.log.tail())
	}
}
