//go:build acceptance

package notifyrequester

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

// pathNotice is the bot's route for notices, on its private listener, beside
// AURO-28's /api/notify for cards (design.md, "The bot: POST
// /api/notify-requester").
const pathNotice = "/api/notify-requester"

// stubAnswer is one answer the stub bot gives.
type stubAnswer struct {
	status int
	body   string
}

var (
	// toldAnswer is "Maya is told"'s answer, and the stub's default for a notice.
	toldAnswer = stubAnswer{http.StatusOK, `{"delivered": true, "refs": {"conversation": "c-163"}}`}
	// cardAnswer is the stub's answer to every card.
	cardAnswer = stubAnswer{http.StatusOK, `{"delivered": true, "refs": {"conversation": "c-1"}}`}
	// unreachableAnswer is a CardDelivery for a person the channel can't reach.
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
	json          map[string]any // the body, when it is a JSON object
	at            time.Time      // the fake clock's reading when it arrived
}

// botStub is an httptest stand-in for the Teams bot's private listener. It
// records every request, with the fake clock's reading, answers every card with
// cardAnswer, and answers each approval's notices from that approval's script,
// or toldAnswer without one.
type botStub struct {
	url   string
	token string // the notify token the registry is given, and should send
	clock *fakeClock

	mu      sync.Mutex
	got     []botRequest
	scripts map[string][]stubAnswer // notices' answers, by approvalId
}

func newBotStub(t *testing.T, clock *fakeClock) *botStub {
	t.Helper()
	s := &botStub{token: "northwind-notify-" + randomHex(24), clock: clock, scripts: map[string][]stubAnswer{}}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// script sets how the stub answers an approval's notices from now on: the nth
// notice request for it, counting every one so far, gets the nth answer, and
// every request past the script gets the last one.
func (s *botStub) script(approval uuid.UUID, answers ...stubAnswer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scripts[strings.ToLower(approval.String())] = answers
}

func (s *botStub) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	req := botRequest{
		method:        r.Method,
		path:          r.URL.Path,
		authorization: r.Header.Get("Authorization"),
		contentType:   r.Header.Get("Content-Type"),
		body:          body,
		at:            s.clock.Now(),
	}
	_ = json.Unmarshal(body, &req.json)

	s.mu.Lock()
	s.got = append(s.got, req)
	answer := cardAnswer
	if req.path == pathNotice {
		answer = toldAnswer
		approval := strings.ToLower(str(req.json["approvalId"]))
		if script := s.scripts[approval]; approval != "" && len(script) > 0 {
			n := 0
			for _, earlier := range s.got {
				if earlier.path == pathNotice && strings.EqualFold(str(earlier.json["approvalId"]), approval) {
					n++
				}
			}
			answer = script[min(n, len(script))-1]
		}
	}
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(answer.status)
	_, _ = io.WriteString(w, answer.body)
}

// atPath is every request to path, in order.
func (s *botStub) atPath(path string) []botRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []botRequest
	for _, r := range s.got {
		if r.path == path {
			out = append(out, r)
		}
	}
	return out
}

// noticesFor is every request to the notice route whose body names the
// approval, in order.
func (s *botStub) noticesFor(approval uuid.UUID) []botRequest {
	var out []botRequest
	for _, r := range s.atPath(pathNotice) {
		if strings.EqualFold(str(r.json["approvalId"]), approval.String()) {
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
		fmt.Fprintf(&b, "%d. %s %s at %s approvalId=%v noticeId=%v notificationId=%v\n",
			i+1, r.method, r.path, r.at.Format(time.RFC3339), r.json["approvalId"], r.json["noticeId"], r.json["notificationId"])
	}
	if b.Len() == 0 {
		return "(no requests)"
	}
	return b.String()
}

// notifier is a Notifier on e's database with its own pool for the lock, as a
// replica has, logging to e's capture. Its Sender and its Teller are one
// teamsbot.Client pointed at the stub with the stub's notify token, as
// cmd/registry/config.go sets them.
func (e *env) notifier(t *testing.T, service *approvals.Service, stub *botStub) *approvals.Notifier {
	t.Helper()
	client := teamsbot.New(stub.url, stub.token)
	return &approvals.Notifier{
		Service:   service,
		Pool:      e.newPool(t),
		Every:     3 * time.Second,
		Logger:    e.logger,
		Sender:    client,
		Teller:    client,
		PublicURL: cardPublicURL,
	}
}

// tick runs one tick of the only notifier on e's database, wants it to have held
// the lock, and returns Once's error, which a failed send may or may not be.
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
