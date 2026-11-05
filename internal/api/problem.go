package api

import (
	"encoding/json"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
)

// problemContentType is how every error under /api/ is sent (ADR-030).
const problemContentType = "application/problem+json"

// The Problem types the shared writers set (ADR-030). Code branches on a type,
// and a person reads the title. An operation's own types are named in its doc
// comment.
const (
	typeInvalidRequest   = "invalid-request"
	typeNoSession        = "no-session"
	typeNoRole           = "no-role"
	typeCrossOrigin      = "cross-origin"
	typeNotFound         = "not-found"
	typeMethodNotAllowed = "method-not-allowed"
	typeInternal         = "internal"
	typeUnavailable      = "unavailable"
)

// problem is a Problem body, for a writer here or for a handler's own default
// response. title is one plain sentence, and holds no value from the request.
func problem(status int, typ, title string) generated.Problem {
	return generated.Problem{Type: &typ, Status: int32(status), Title: title}
}

// writeProblem answers one Problem. The body repeats the status, as the
// contract's Problem requires.
func writeProblem(w http.ResponseWriter, status int, typ, title string) {
	sendProblem(w, problem(status, typ, title))
}

func sendProblem(w http.ResponseWriter, p generated.Problem) {
	w.Header().Set("Content-Type", problemContentType)
	w.WriteHeader(int(p.Status))
	_ = json.NewEncoder(w).Encode(p)
}
