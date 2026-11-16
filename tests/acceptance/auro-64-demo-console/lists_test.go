//go:build acceptance

package democonsole

// The shapes design.md's console.tsp declares, as JSON reads them, and the
// helpers that walk a list's pages. A field that may be absent is a pointer.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ref is a PrincipalRef or a ResourceRef.
type ref struct {
	ID          string  `json:"id"`
	Type        string  `json:"type"`
	DisplayName *string `json:"displayName"`
}

type ruleRef struct {
	ID          string  `json:"id"`
	Key         string  `json:"key"`
	Description *string `json:"description"`
}

type policyRef struct {
	ID      string  `json:"id"`
	Key     string  `json:"key"`
	Name    *string `json:"name"`
	Version *string `json:"version"`
}

type decisionSummary struct {
	ID          string     `json:"id"`
	At          string     `json:"at"`
	EntryPoint  string     `json:"entryPoint"`
	Kind        string     `json:"kind"`
	Actor       *ref       `json:"actor"`
	OnBehalfOf  *ref       `json:"onBehalfOf"`
	Action      string     `json:"action"`
	Resource    *ref       `json:"resource"`
	DataClasses []string   `json:"dataClasses"`
	Result      string     `json:"result"`
	Reason      string     `json:"reason"`
	Rule        *ruleRef   `json:"rule"`
	Policy      *policyRef `json:"policy"`
	ApprovalID  *string    `json:"approvalId"`
}

type decisionDetail struct {
	decisionSummary
	Identification string            `json:"identification"`
	RoutedTo       *ref              `json:"routedTo"`
	ApplyID        *string           `json:"applyId"`
	LatencyMs      *int              `json:"latencyMs"`
	Failure        *bool             `json:"failure"`
	Hash           *string           `json:"hash"`
	PrevHash       *string           `json:"prevHash"`
	Approval       *approvalSummary  `json:"approval"`
	History        []decisionSummary `json:"history"`
}

type approvalSummary struct {
	ID                string     `json:"id"`
	Status            string     `json:"status"`
	RequestedAt       string     `json:"requestedAt"`
	ExpiresAt         string     `json:"expiresAt"`
	DecidedAt         *string    `json:"decidedAt"`
	DecidedBy         *ref       `json:"decidedBy"`
	Actor             *ref       `json:"actor"`
	OnBehalfOf        *ref       `json:"onBehalfOf"`
	Action            string     `json:"action"`
	Resource          *ref       `json:"resource"`
	Rule              *ruleRef   `json:"rule"`
	Policy            *policyRef `json:"policy"`
	PendingDecisionID *string    `json:"pendingDecisionId"`
}

type evidencePack struct {
	ID          string  `json:"id"`
	PackKey     string  `json:"packKey"`
	PeriodStart string  `json:"periodStart"`
	PeriodEnd   string  `json:"periodEnd"`
	Status      string  `json:"status"`
	CreatedAt   string  `json:"createdAt"`
	FinishedAt  *string `json:"finishedAt"`
	Sha256      *string `json:"sha256"`
}

// page is a Page<T>, with the body it came in.
type page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
	body       []byte
}

// position is where an item sits in its list: its main time, then its id.
type position struct {
	at time.Time
	id string
}

// listed is an item of one of this change's lists.
type listed interface {
	where(t *testing.T) position
}

func (d decisionSummary) where(t *testing.T) position {
	t.Helper()
	return position{instant(t, "decision "+d.ID+"'s at", d.At), d.ID}
}

func (a approvalSummary) where(t *testing.T) position {
	t.Helper()
	return position{instant(t, "approval "+a.ID+"'s requestedAt", a.RequestedAt), a.ID}
}

func (p evidencePack) where(t *testing.T) position {
	t.Helper()
	return position{instant(t, "pack "+p.ID+"'s createdAt", p.CreatedAt), p.ID}
}

// withQuery is path with q as its query, if q has any values.
func withQuery(path string, q url.Values) string {
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

func cloneQuery(q url.Values) url.Values {
	out := url.Values{}
	for name, values := range q {
		out[name] = slices.Clone(values)
	}
	return out
}

// getPage asks for one page and wants a 200 with a Page whose items is an array.
func getPage[T any](t *testing.T, e *env, s session, path string, q url.Values) page[T] {
	t.Helper()
	target := withQuery(path, q)
	resp := e.get(t, target, &s)
	wantStatus(t, resp, http.StatusOK)
	wantMediaType(t, resp, "application/json")
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(resp.body, &raw); err != nil {
		t.Fatalf("GET %s answered a body that isn't a JSON object: %v\n%s", target, err, resp.body)
	}
	wantArray(t, "GET "+target+"'s items", raw["items"])
	var p page[T]
	if err := json.Unmarshal(resp.body, &p); err != nil {
		t.Fatalf("GET %s answered a page of the wrong shape: %v\n%s", target, err, resp.body)
	}
	if p.NextCursor != nil && *p.NextCursor == "" {
		t.Fatalf("GET %s answered an empty nextCursor, want a cursor or none", target)
	}
	p.body = resp.body
	return p
}

const maxPages = 100

// listPages asks for the first page with query, then follows nextCursor with the
// same query until a page has none.
func listPages[T any](t *testing.T, e *env, s session, path string, query url.Values) []page[T] {
	t.Helper()
	q := cloneQuery(query)
	var pages []page[T]
	for range maxPages {
		p := getPage[T](t, e, s, path, q)
		pages = append(pages, p)
		if p.NextCursor == nil {
			return pages
		}
		q.Set("cursor", *p.NextCursor)
	}
	t.Fatalf("GET %s gave more than %d pages", path, maxPages)
	return nil
}

// listAll is every item of every page, in order.
func listAll[T any](t *testing.T, e *env, s session, path string, query url.Values) []T {
	t.Helper()
	var items []T
	for _, p := range listPages[T](t, e, s, path, query) {
		items = append(items, p.Items...)
	}
	return items
}

// walkPages is listAll with limit, wanting every page that has a nextCursor to be
// full and none to hold more than limit.
func walkPages[T any](t *testing.T, e *env, s session, path string, query url.Values, limit int) []T {
	t.Helper()
	q := cloneQuery(query)
	q.Set("limit", strconv.Itoa(limit))
	var items []T
	for i, p := range listPages[T](t, e, s, path, q) {
		switch {
		case len(p.Items) > limit:
			t.Errorf("GET %s page %d holds %d items, over the limit of %d", path, i+1, len(p.Items), limit)
		case p.NextCursor != nil && len(p.Items) != limit:
			t.Errorf("GET %s page %d holds %d items and a nextCursor, want %d", path, i+1, len(p.Items), limit)
		}
		items = append(items, p.Items...)
	}
	return items
}

func wantArray(t *testing.T, what string, raw json.RawMessage) {
	t.Helper()
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] != '[' {
		t.Fatalf("%s is %s, want an array", what, raw)
	}
}

// instant parses an RFC 3339 time from a response.
func instant(t *testing.T, what, value string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatalf("%s is %q, want an RFC 3339 time", what, value)
	}
	return at
}

func wantInstant(t *testing.T, what, got string, want time.Time) {
	t.Helper()
	if at := instant(t, what, got); !at.Equal(want) {
		t.Errorf("%s is %s, want %s", what, got, want.UTC().Format(time.RFC3339Nano))
	}
}

func idsOf[T listed](t *testing.T, items []T) []string {
	t.Helper()
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.where(t).id
	}
	return ids
}

// wantNewestFirst wants items strictly newest first by their main time, then id.
// Postgres orders uuids by their bytes, which is the order of their lower-case
// text.
func wantNewestFirst[T listed](t *testing.T, what string, items []T) {
	t.Helper()
	for i := 1; i < len(items); i++ {
		prev, cur := items[i-1].where(t), items[i].where(t)
		if prev.at.After(cur.at) {
			continue
		}
		if prev.at.Equal(cur.at) && strings.ToLower(prev.id) > strings.ToLower(cur.id) {
			continue
		}
		t.Errorf("%s: item %d (%s at %s) comes before item %d (%s at %s), want newest first by time, then by id",
			what, i, prev.id, prev.at.Format(time.RFC3339Nano), i+1, cur.id, cur.at.Format(time.RFC3339Nano))
		return
	}
}

func sameID(a, b string) bool {
	return strings.EqualFold(a, b)
}

func containsID(ids []string, id string) bool {
	return slices.ContainsFunc(ids, func(got string) bool { return sameID(got, id) })
}

func wantNoRepeats(t *testing.T, what string, ids []string) {
	t.Helper()
	seen := map[string]bool{}
	for _, id := range ids {
		key := strings.ToLower(id)
		if seen[key] {
			t.Errorf("%s: %s appears more than once", what, id)
		}
		seen[key] = true
	}
}

// wantSameIDs wants got and want to hold the same ids, in any order.
func wantSameIDs(t *testing.T, what string, got, want []string) {
	t.Helper()
	norm := func(ids []string) []string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = strings.ToLower(id)
		}
		slices.Sort(out)
		return out
	}
	g, w := norm(got), norm(want)
	if slices.Equal(g, w) {
		return
	}
	var missing, extra []string
	for _, id := range w {
		if !slices.Contains(g, id) {
			missing = append(missing, id)
		}
	}
	for _, id := range g {
		if !slices.Contains(w, id) {
			extra = append(extra, id)
		}
	}
	t.Errorf("%s: %d ids, want %d; missing %q, not wanted %q", what, len(g), len(w), missing, extra)
}

// wantRef wants a reference to id.
func wantRef(t *testing.T, what string, got *ref, id string) {
	t.Helper()
	switch {
	case got == nil:
		t.Errorf("%s is absent, want %s", what, id)
	case !sameID(got.ID, id):
		t.Errorf("%s.id is %s, want %s", what, got.ID, id)
	}
}

// show is an optional value for a failure message.
func show[T any](p *T) string {
	if p == nil {
		return "absent"
	}
	return fmt.Sprint(*p)
}

// wantOptional wants got to be absent when want is, and equal to it otherwise.
func wantOptional(t *testing.T, what string, got, want *string) {
	t.Helper()
	switch {
	case want == nil && got != nil:
		t.Errorf("%s is %q, want it absent", what, *got)
	case want != nil && got == nil:
		t.Errorf("%s is absent, want %q", what, *want)
	case want != nil && *got != *want:
		t.Errorf("%s is %q, want %q", what, *got, *want)
	}
}
