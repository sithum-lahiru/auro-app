package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// thingsContract is the test contract in design.md: a list with cursor, limit
// and an enum filter, and an item by uuid. A batch write takes a required body.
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
  /api/v1/batches:
    put:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              required: [things]
              properties:
                things:
                  type: array
                  minItems: 1
                  maxItems: 2
                  items:
                    type: object
                    required: [key, ownerId]
                    properties:
                      key: {type: string, pattern: '^[a-z][a-z0-9-]{0,63}$'}
                      ownerId: {type: string, format: uuid}
      responses:
        '200': {description: Written}
`

// recorder is the handler behind validate. It keeps the query and the body of
// each request that reached it.
type recorder struct {
	queries []url.Values
	bodies  []string
}

func (rec *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rec.queries = append(rec.queries, r.URL.Query())
	body, _ := io.ReadAll(r.Body)
	rec.bodies = append(rec.bodies, string(body))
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

// putBatch sends body as JSON to the batch write.
func putBatch(h http.Handler, body string) (*httptest.ResponseRecorder, problemBody) {
	req := httptest.NewRequest(http.MethodPut, "/api/v1/batches", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var p problemBody
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return rec, p
}

const ownerID = "0195f3a0-0000-7000-8000-000000000001"

func TestValidateRefusesABodyTheContractRefuses(t *testing.T) {
	// sent is what must not come back from the request.
	for _, c := range []struct {
		name, body, sent string
	}{
		{"no body", "", ""},
		{"not JSON", "{northwind", "northwind"},
		{"an empty batch", `{"things": []}`, ""},
		{"too many", `{"things": [{"key": "a", "ownerId": "` + ownerID + `"}, {"key": "b", "ownerId": "` + ownerID + `"}, {"key": "c", "ownerId": "` + ownerID + `"}]}`, ""},
		{"a field missing", `{"things": [{"key": "applicant-files"}]}`, "applicant-files"},
		{"a key that breaks its pattern", `{"things": [{"key": "Applicant Files", "ownerId": "` + ownerID + `"}]}`, "Applicant Files"},
		{"an id that isn't a uuid", `{"things": [{"key": "a", "ownerId": "northwind-maya"}]}`, "northwind-maya"},
		{"the wrong type", `{"things": [{"key": 42, "ownerId": "` + ownerID + `"}]}`, "42"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, rec := newValidated(t)
			resp, p := putBatch(h, c.body)
			if resp.Code != http.StatusBadRequest || p.Type != typeInvalidRequest || p.Status != http.StatusBadRequest {
				t.Fatalf("answered %d %s", resp.Code, resp.Body)
			}
			if got := resp.Header().Get("Content-Type"); got != problemContentType {
				t.Errorf("Content-Type is %q", got)
			}
			if p.Title == "" || p.Detail != "" {
				t.Errorf("the title is %q and the detail %q, want a title and no detail", p.Title, p.Detail)
			}
			if c.sent != "" && strings.Contains(resp.Body.String(), c.sent) {
				t.Errorf("the body holds %q from the request: %s", c.sent, resp.Body)
			}
			if len(rec.bodies) != 0 {
				t.Error("the handler was called")
			}
		})
	}
}

func TestValidatePassesAValidBodyUnchanged(t *testing.T) {
	h, rec := newValidated(t)
	body := `{"things": [{"key": "applicant-files", "ownerId": "` + ownerID + `"}]}`
	if resp, _ := putBatch(h, body); resp.Code != http.StatusOK {
		t.Fatalf("answered %d %s", resp.Code, resp.Body)
	}
	if len(rec.bodies) != 1 || rec.bodies[0] != body {
		t.Errorf("the handler read %q, want the body as sent", rec.bodies)
	}
}
