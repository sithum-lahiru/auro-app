//go:build acceptance

package updatecard

import (
	"context"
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
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/teamsbot"
)

// The bot's routes on its private listener: AURO-28's cards, AURO-163's notices,
// and this change's updates (design.md, "The bot: POST /api/update-card").
const (
	pathCard   = "/api/notify"
	pathNotice = "/api/notify-requester"
	pathUpdate = "/api/update-card"
)

// stubRefs are the refs the stub answers a delivered card and an update with.
const stubRefs = `{"conversation": "c-193", "activity": "a-193"}`

// stubAnswer is one answer the stub bot gives.
type stubAnswer struct {
	status int
	body   string
}

var (
	// deliveredAnswer is the stub's default for each card and each update.
	deliveredAnswer = stubAnswer{http.StatusOK, `{"delivered": true, "refs": ` + stubRefs + `}`}
	// toldAnswer is the stub's default for a notice. Scene 4 acts for nobody, so
	// none of its approvals has one.
	toldAnswer = stubAnswer{http.StatusOK, `{"delivered": true, "refs": {"conversation": "c-193"}}`}
	// unreachableAnswer is a CardDelivery for a card the channel couldn't send, or
	// for an update that couldn't change its card.
	unreachableAnswer = stubAnswer{http.StatusOK, `{"delivered": false, "refs": {}}`}
	// failedAnswer is a failed send.
	failedAnswer = stubAnswer{http.StatusInternalServerError, `{"error": "the Northwind bot is down"}`}
	// noRouteAnswer is what the stub answers on any other path.
	noRouteAnswer = stubAnswer{http.StatusNotFound, `{"error": "no such route on the Northwind bot"}`}
)

// defaultAnswers are the stub's answers on each route, without a script.
var defaultAnswers = map[string]stubAnswer{
	pathCard:   deliveredAnswer,
	pathNotice: toldAnswer,
	pathUpdate: deliveredAnswer,
}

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
// records every request, with the fake clock's reading, and answers each
// approval's requests on a route from that approval's script for the route, or
// with the route's default.
type botStub struct {
	url   string
	token string // the notify token the registry is given, and should send
	clock *fakeClock

	mu      sync.Mutex
	got     []botRequest
	scripts map[string]map[string][]stubAnswer // by path, then approvalId
}

func newBotStub(t *testing.T, clock *fakeClock) *botStub {
	t.Helper()
	s := &botStub{
		token:   "northwind-notify-" + randomHex(24),
		clock:   clock,
		scripts: map[string]map[string][]stubAnswer{},
	}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// script sets how the stub answers an approval's requests on path from now on:
// the nth request for it there, counting every one so far, gets the nth answer,
// and every request past the script gets the last one.
func (s *botStub) script(path string, approval uuid.UUID, answers ...stubAnswer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scripts[path] == nil {
		s.scripts[path] = map[string][]stubAnswer{}
	}
	s.scripts[path][strings.ToLower(approval.String())] = answers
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
	answer, known := defaultAnswers[req.path]
	approval := strings.ToLower(str(req.json["approvalId"]))
	if script := s.scripts[req.path][approval]; known && approval != "" && len(script) > 0 {
		n := 0
		for _, earlier := range s.got {
			if earlier.path == req.path && strings.EqualFold(str(earlier.json["approvalId"]), approval) {
				n++
			}
		}
		answer = script[min(n, len(script))-1]
	}
	s.mu.Unlock()
	if !known {
		answer = noRouteAnswer
	}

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

// forApproval is every request to path whose body names the approval, in order.
func (s *botStub) forApproval(path string, approval uuid.UUID) []botRequest {
	var out []botRequest
	for _, r := range s.atPath(path) {
		if strings.EqualFold(str(r.json["approvalId"]), approval.String()) {
			out = append(out, r)
		}
	}
	return out
}

func (s *botStub) cardsFor(approval uuid.UUID) []botRequest {
	return s.forApproval(pathCard, approval)
}

func (s *botStub) updatesFor(approval uuid.UUID) []botRequest {
	return s.forApproval(pathUpdate, approval)
}

// describe lists what the stub received, by path and ids, for failure messages.
func (s *botStub) describe() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	for i, r := range s.got {
		fmt.Fprintf(&b, "%d. %s %s at %s approvalId=%v notificationId=%v status=%v\n",
			i+1, r.method, r.path, r.at.Format(time.RFC3339), r.json["approvalId"], r.json["notificationId"], r.json["status"])
	}
	if b.Len() == 0 {
		return "(no requests)"
	}
	return b.String()
}

// notifier is a Notifier on e's database with its own pool for the lock, as a
// replica has, logging to e's capture. Its Sender, its Teller and its Updater
// are one teamsbot.Client pointed at the stub with the stub's notify token, as
// cmd/registry/config.go sets them.
func (e *env) notifier(t *testing.T, stub *botStub) *approvals.Notifier {
	t.Helper()
	client := teamsbot.New(stub.url, stub.token)
	return &approvals.Notifier{
		Service:   e.service,
		Pool:      e.newPool(t),
		Every:     3 * time.Second,
		Logger:    e.logger,
		Sender:    client,
		Teller:    client,
		Updater:   client,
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

// sendCard opens o, committed, with each step after Open in its transaction,
// then runs one tick of n, which sends its cards. It wants one card at the stub
// for each approver in the pool, and returns Jordan's notification. When
// delivered is true, it wants Jordan's card delivered, with the stub's refs on
// his row, as Sent records them.
func (e *env) sendCard(t *testing.T, n *approvals.Notifier, stub *botStub, o approvals.Opening, delivered bool,
	after ...func(context.Context, pgx.Tx) error) uuid.UUID {
	t.Helper()
	e.open(t, o, after...)
	e.mustTick(t, n)
	if got, pool := len(stub.cardsFor(o.ID)), len(e.approvers(t, o.ID)); got != pool {
		t.Fatalf("setup: one tick sent %d cards for approval %s, want one for each of the %d approvers in its pool:\n%s\nlog:\n%s",
			got, o.ID, pool, stub.describe(), e.log.tail())
	}
	row := e.notificationOf(t, o.ID, e.ids.jordan)
	if delivered {
		if row.deliveredAt == nil {
			t.Fatalf("setup: Jordan's card for approval %s has delivered_at null, want it delivered\nlog:\n%s",
				o.ID, e.log.tail())
		}
		if match, refs := e.refsAre(t, row.id, stubRefs); !match {
			t.Fatalf("setup: Jordan's notification's refs are %s, want the stub's, %s", refs, stubRefs)
		}
	}
	return uuidOf(t, row.id)
}

// jordansCard is "Jordan's card": scene 4's approval, requested now, opened and
// committed, with its card delivered to Jordan by one tick of n. It returns the
// approval and Jordan's notification.
func (e *env) jordansCard(t *testing.T, n *approvals.Notifier, stub *botStub) (approval, notification uuid.UUID) {
	t.Helper()
	o := e.sceneFour(e.clock.Now())
	return o.ID, e.sendCard(t, n, stub, o, true)
}
