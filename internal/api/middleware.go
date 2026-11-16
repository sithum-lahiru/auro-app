package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/auth"
)

// Caller says who made a request: the principal and their roles, or ok false.
// Handlers take one rather than reading the session, so a test can stub it.
type Caller func(r *http.Request) (principalID uuid.UUID, roles []string, ok bool)

var _ Caller = SessionCaller

// SessionCaller is the Caller for a request that came through requireSession.
func SessionCaller(r *http.Request) (principalID uuid.UUID, roles []string, ok bool) {
	s, ok := sessionFrom(r.Context())
	return s.PrincipalID, s.Roles, ok
}

type sessionKey struct{}

func withSession(ctx context.Context, s auth.Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, s)
}

func sessionFrom(ctx context.Context) (auth.Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(auth.Session)
	return s, ok
}

func (h *routes) sessionCookie() string { return h.prefix + "auro_session" }

// resolve reads the request's session cookie. auth.ErrNoSession means there is no
// session to use, and any other error is the database's.
func (h *routes) resolve(r *http.Request) (auth.Session, error) {
	var value string
	if c, err := r.Cookie(h.sessionCookie()); err == nil {
		value = c.Value
	}
	return h.svc.Resolve(r.Context(), value)
}

// requireSession answers 401 without a session, never a redirect, because the
// console's fetch can't follow one to the issuer. A database error answers 503 and
// leaves the cookie alone, so a blip signs nobody out; its error is logged, and
// holds no content.
func (h *routes) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := h.resolve(r)
		switch {
		case errors.Is(err, auth.ErrNoSession):
			writeProblem(w, http.StatusUnauthorized, typeNoSession, "Sign in to use Auro.")
		case err != nil:
			h.log.Error("api.session_failed", "request_id", requestIDFrom(r.Context()), "err", err)
			writeProblem(w, http.StatusServiceUnavailable, typeUnavailable, "Auro can't reach its database. Try again in a minute.")
		default:
			if info := requestInfoFrom(r.Context()); info != nil {
				info.principalID = s.PrincipalID
			}
			next.ServeHTTP(w, r.WithContext(withSession(r.Context(), s)))
		}
	})
}

// requireAnyRole answers 403 for a session with no roles. It follows requireSession
// on every API route but /api/v1/me, so signing in alone reaches nothing else.
func requireAnyRole(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s, _ := sessionFrom(r.Context()); len(s.Roles) == 0 {
			writeProblem(w, http.StatusForbidden, typeNoRole, "You have no role in Auro yet. An administrator can give you one.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// redirectWithoutSession is the console shell's gate. Without a session, the
// browser goes to sign in, and comes back to the same path and query.
func (h *routes) redirectWithoutSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := h.resolve(r)
		switch {
		case errors.Is(err, auth.ErrNoSession):
			target := "/auth/login?" + url.Values{"return_to": {r.URL.RequestURI()}}.Encode()
			http.Redirect(w, r, target, http.StatusFound)
		case err != nil:
			h.log.Error("api.session_failed", "err", err)
			http.Error(w, "Auro can't reach its database. Try again in a minute.", http.StatusServiceUnavailable)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// requestInfo is what an API request's log line learns from the layers inside it.
// apiRequest puts one in the context, and requireSession fills in the principal.
// log is the handler's logger, for an operation that logs an event of its own.
type requestInfo struct {
	id          string
	principalID uuid.UUID
	log         *slog.Logger
}

type requestInfoKey struct{}

func requestInfoFrom(ctx context.Context) *requestInfo {
	info, _ := ctx.Value(requestInfoKey{}).(*requestInfo)
	return info
}

// requestIDFrom is the request's X-Request-Id, or "" outside /api/.
func requestIDFrom(ctx context.Context) string {
	if info := requestInfoFrom(ctx); info != nil {
		return info.id
	}
	return ""
}

// apiRequest is the outermost layer of every /api/ route (ADR-030). Each answer,
// a Problem or not, carries Auro's own X-Request-Id, and no cache or Referer keeps
// it. Each request logs one api.request line, with the path and never the query
// string (ADR-017). A client's X-Request-Id is ignored, so an ID in the log always
// means one request Auro served.
func (h *routes) apiRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := &requestInfo{id: uuid.Must(uuid.NewV7()).String(), log: h.log}
		w.Header().Set("X-Request-Id", info.id)
		private(w.Header())
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), requestInfoKey{}, info)))

		attrs := []any{
			"request_id", info.id,
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if info.principalID != uuid.Nil {
			attrs = append(attrs, "principal_id", info.principalID)
		}
		h.log.Info("api.request", attrs...)
	})
}

// statusRecorder keeps the status a handler answered with, for the log line.
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (s *statusRecorder) WriteHeader(status int) {
	if !s.wrote {
		s.status, s.wrote = status, true
	}
	s.ResponseWriter.WriteHeader(status)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
