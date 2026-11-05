package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// thingsContract is the test contract in design.md: a list with cursor, limit
// and an enum filter, and an item by uuid.
const thingsContract = `
openapi: 3.0.0
info: {title: Northwind things, version: 0.0.0}
paths:
  /api/v1/things:
    get:
      parameters:
        - {name: cursor, in: query, schema: {type: string}}
        - {name: limit, in: query, schema: {type: integer, format: int32, minimum: 1, maximum: 200, default: 50}}
        - {name: kind, in: query, schema: {type: string, enum: [model, data_source, tool, system]}}
      responses:
        '200': {description: A page}
  /api/v1/things/{id}:
    get:
      parameters:
        - {name: id, in: path, required: true, schema: {type: string, format: uuid}}
      responses:
        '200': {description: A thing}
`

// recorder is the handler behind validate. It keeps the query of each request
// that reached it.
type recorder struct{ queries []url.Values }

func (rec *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rec.queries = append(rec.queries, r.URL.Query())
	w.WriteHeader(http.StatusOK)
}

func newValidated(t *testing.T) (http.Handler, *recorder) {
	t.Helper()
	spec, err := openapi3.NewLoader().LoadFromData([]byte(thingsContract))
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	h, err := validate(spec, rec)
	if err != nil {
		t.Fatal(err)
	}
	return h, rec
}

type problemBody struct {
	Type   string `json:"type"`
	Status int    `json:"status"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

func serve(h http.Handler, method, target string) (*httptest.ResponseRecorder, problemBody) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	var p problemBody
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return rec, p
}

func TestValidateRefusesWhatTheContractRefuses(t *testing.T) {
	// sent is what must not come back: the value, or for a 45-character id the
	// nine characters uuid.Parse would quote.
	for _, c := range []struct {
		target, param, sent string
	}{
		{"/api/v1/things?limit=1000", "limit", "1000"},
		{"/api/v1/things?limit=0", "limit", "=0"},
		{"/api/v1/things?limit=abc", "limit", "abc"},
		{"/api/v1/things?kind=maybe", "kind", "maybe"},
		{"/api/v1/things/not-a-uuid", "id", "not-a-uuid"},
		{"/api/v1/things/0195f3a0-0000-7000-8000-00000000000z", "id", "00000000000z"},
		{"/api/v1/things/northwind0195f3a0-0000-7000-8000-000000000001", "id", "northwind"},
	} {
		t.Run(c.target, func(t *testing.T) {
			h, rec := newValidated(t)
			resp, p := serve(h, http.MethodGet, c.target)
			if resp.Code != http.StatusBadRequest || p.Type != typeInvalidRequest || p.Status != http.StatusBadRequest {
				t.Fatalf("answered %d %s", resp.Code, resp.Body)
			}
			if got := resp.Header().Get("Content-Type"); got != problemContentType {
				t.Errorf("Content-Type is %q", got)
			}
			if !strings.Contains(p.Title, c.param) {
				t.Errorf("the title %q doesn't name %s", p.Title, c.param)
			}
			if strings.Contains(resp.Body.String(), c.sent) {
				t.Errorf("the body holds %q from the request: %s", c.sent, resp.Body)
			}
			if len(rec.queries) != 0 {
				t.Error("the handler was called")
			}
		})
	}
}

func TestValidateFillsInDefaults(t *testing.T) {
	h, rec := newValidated(t)
	if resp, _ := serve(h, http.MethodGet, "/api/v1/things"); resp.Code != http.StatusOK {
		t.Fatalf("answered %d %s", resp.Code, resp.Body)
	}
	if len(rec.queries) != 1 || rec.queries[0].Get("limit") != "50" {
		t.Errorf("the handler saw %v, want limit=50 once", rec.queries)
	}
}

func TestValidatePassesAValidRequestUnchanged(t *testing.T) {
	h, rec := newValidated(t)
	if resp, _ := serve(h, http.MethodGet, "/api/v1/things?limit=7&kind=model"); resp.Code != http.StatusOK {
		t.Fatalf("answered %d %s", resp.Code, resp.Body)
	}
	if len(rec.queries) != 1 || rec.queries[0].Get("limit") != "7" || rec.queries[0].Get("kind") != "model" {
		t.Errorf("the handler saw %v", rec.queries)
	}
}

func TestValidateAnswersUnknownPathsAndMethods(t *testing.T) {
	for _, c := range []struct {
		method, target string
		status         int
		typ, allow     string
	}{
		{http.MethodGet, "/api/v1/nothing", http.StatusNotFound, typeNotFound, ""},
		{http.MethodDelete, "/api/v1/things/0195f3a0-0000-7000-8000-000000000001", http.StatusMethodNotAllowed, typeMethodNotAllowed, "GET"},
		{http.MethodPost, "/api/v1/things", http.StatusMethodNotAllowed, typeMethodNotAllowed, "GET"},
		{http.MethodHead, "/api/v1/things", http.StatusMethodNotAllowed, typeMethodNotAllowed, "GET"},
	} {
		t.Run(c.method+" "+c.target, func(t *testing.T) {
			h, rec := newValidated(t)
			resp, p := serve(h, c.method, c.target)
			if resp.Code != c.status || p.Type != c.typ || p.Title == "" {
				t.Errorf("answered %d %s", resp.Code, resp.Body)
			}
			if got := resp.Header().Get("Allow"); got != c.allow {
				t.Errorf("Allow is %q, want %q", got, c.allow)
			}
			if len(rec.queries) != 0 {
				t.Error("the handler was called")
			}
		})
	}
}
