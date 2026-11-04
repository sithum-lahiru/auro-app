package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// failing is a Server whose every operation fails, with an error that names
// something a browser shouldn't see.
type failing struct{}

func (failing) GetMe(context.Context, generated.GetMeRequestObject) (generated.GetMeResponseObject, error) {
	return nil, errors.New(`relation "registry.northwind_internal" does not exist`)
}

func TestAFailureIsAProblemAndALogLine(t *testing.T) {
	var logs bytes.Buffer
	h := &routes{log: slog.New(slog.NewJSONHandler(&logs, nil))}
	rec := httptest.NewRecorder()
	h.apiHandler(failing{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil))

	var p struct {
		Status int    `json:"status"`
		Title  string `json:"title"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != http.StatusInternalServerError || p.Status != 500 || p.Title == "" {
		t.Fatalf("answered %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "northwind_internal") {
		t.Error("the error's text reached the browser")
	}
	if !strings.Contains(logs.String(), `"msg":"api.failed"`) || !strings.Contains(logs.String(), "northwind_internal") {
		t.Errorf("the failure wasn't logged: %s", logs.String())
	}
}
