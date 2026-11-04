package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"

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
			writeProblem(w, http.StatusUnauthorized, "Sign in to use Auro.")
		case err != nil:
			h.log.Error("api.session_failed", "err", err)
			writeProblem(w, http.StatusServiceUnavailable, "Auro can't reach its database. Try again in a minute.")
		default:
			next.ServeHTTP(w, r.WithContext(withSession(r.Context(), s)))
		}
	})
}

// requireAnyRole answers 403 for a session with no roles. It follows requireSession
// on every API route but /api/me, so signing in alone reaches nothing else.
func requireAnyRole(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s, _ := sessionFrom(r.Context()); len(s.Roles) == 0 {
			writeProblem(w, http.StatusForbidden, "You have no role in Auro yet. An administrator can give you one.")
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
