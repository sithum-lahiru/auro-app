package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// seen is a Server that keeps the bodies its Connect operations were handed.
type seen struct {
	*Server
	labels  *generated.ConnectLabelBatch
	created *generated.ConnectRunCreate
}

func (s *seen) ConnectRunsPutLabels(ctx context.Context, req generated.ConnectRunsPutLabelsRequestObject) (generated.ConnectRunsPutLabelsResponseObject, error) {
	s.labels = req.Body
	return s.Server.ConnectRunsPutLabels(ctx, req)
}

func (s *seen) ConnectRunsCreate(ctx context.Context, req generated.ConnectRunsCreateRequestObject) (generated.ConnectRunsCreateResponseObject, error) {
	s.created = req.Body
	return s.Server.ConnectRunsCreate(ctx, req)
}

// sendJSON sends as Connect, since these tests reach its operations without
// requireConnect in front.
func sendJSON(h http.Handler, method, path string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	req = req.WithContext(withConnect(req.Context()))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const labelsPath = "/api/v1/connect-runs/0195f3a0-0000-7000-8000-000000000001/labels"

// A key that differs only in case is an extra member to the check, but
// encoding/json would bind it. The handler must get the value that was checked.
func TestTheHandlerGetsTheBodyThatWasChecked(t *testing.T) {
	srv := &seen{Server: &Server{}}
	h := newRoutes(Config{}, nil).apiHandler(srv)

	sendJSON(h, http.MethodPut, labelsPath,
		strings.NewReader(`{"labels": [{"externalId": "nw-label-pi"}], "Labels": []}`))
	if srv.labels == nil || len(srv.labels.Labels) != 1 || srv.labels.Labels[0].ExternalId != "nw-label-pi" {
		t.Errorf("putLabels was handed %+v, want the one label that was checked", srv.labels)
	}

	sendJSON(h, http.MethodPost, "/api/v1/connect-runs",
		strings.NewReader(`{"vendor": "microsoft", "kind": "audit", "accountRef": "northwind", "VENDOR": "Northwind Housing Agency"}`))
	if srv.created == nil || srv.created.Vendor != "microsoft" {
		t.Errorf("create was handed %+v, want vendor microsoft", srv.created)
	}
}

// A body up to the cap is read and checked. One byte over is refused as a
// request Auro couldn't read, and the handler isn't called.
func TestValidateCapsTheBody(t *testing.T) {
	const open, close = `{"vendor": "microsoft", "kind": "audit", "accountRef": "northwind"`, `}`
	padded := func(size int) io.Reader {
		return strings.NewReader(open + strings.Repeat(" ", size-len(open)-len(close)) + close)
	}

	srv := &seen{Server: &Server{}}
	h := newRoutes(Config{}, nil).apiHandler(srv)
	if rec := sendJSON(h, http.MethodPost, "/api/v1/connect-runs", padded(maxRequestBody)); srv.created == nil {
		t.Errorf("a body of exactly the cap answered %d %s, want it handed on", rec.Code, rec.Body)
	}

	srv = &seen{Server: &Server{}}
	h = newRoutes(Config{}, nil).apiHandler(srv)
	rec := sendJSON(h, http.MethodPost, "/api/v1/connect-runs", padded(maxRequestBody+1))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"type":"invalid-request"`) {
		t.Errorf("a body one byte over the cap answered %d %s, want 400 invalid-request", rec.Code, rec.Body)
	}
	if srv.created != nil {
		t.Error("the handler was called for a body over the cap")
	}
}
