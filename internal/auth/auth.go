// Package auth signs people in to the console and keeps their sessions (ADR-015).
// It takes and returns plain values: cookies, status codes and redirects belong to
// internal/api, the SQL to the Postgres store, and the issuer to internal/identity.
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/identity"
)

// The session rules in design.md.
const (
	sessionLifetime = 8 * time.Hour
	idleTimeout     = time.Hour
	touchEvery      = time.Minute
)

var (
	// ErrNoSession means a cookie names no usable session: it is missing,
	// malformed, expired, idle, or its principal is retired.
	ErrNoSession = errors.New("auth: no session")
	// ErrRetired is what Store.SignIn returns for a retired principal.
	ErrRetired = errors.New("auth: principal retired")
	// ErrNotAPerson is what Store.SignIn returns for a principal that isn't a person.
	ErrNotAPerson = errors.New("auth: principal isn't a person")
)

// Store keeps sessions. Postgres meets it, and authtest has a fake for tests.
type Store interface {
	// SignIn resolves the claims to a principal and inserts the session, in one
	// transaction. It returns ErrRetired for a retired principal, and
	// ErrNotAPerson for an active one that isn't a person.
	SignIn(ctx context.Context, c identity.Claims, s NewSession) (principalID uuid.UUID, err error)
	// Session reads a session joined to its principal and identity, or returns
	// ErrNoSession when there is no row.
	Session(ctx context.Context, id []byte) (StoredSession, error)
	// Touch sets the session's last_seen_at to the database's now.
	Touch(ctx context.Context, id []byte) error
	// Delete removes the session and returns the hints it held. A session that
	// doesn't exist is no error, and returns no hints.
	Delete(ctx context.Context, id []byte) (identity.LogoutHints, error)
}

// NewSession is what Store.SignIn inserts. ID is the sha256 of the cookie value,
// and expires_at is the transaction's now plus Lifetime.
type NewSession struct {
	ID       []byte
	Roles    []string
	Lifetime time.Duration
	// Hints are stored for sign-out only. Nothing else reads them.
	Hints identity.LogoutHints
}

// StoredSession is a session as Store.Session reads it. DisplayName is "" when the
// principal has none. Now is the database's clock, so the rules hold whatever the
// binary's clock says.
type StoredSession struct {
	PrincipalID uuid.UUID
	DisplayName string
	Subject     string
	Retired     bool
	Roles       []string
	ExpiresAt   time.Time
	LastSeenAt  time.Time
	Now         time.Time
}

// Issuer is what sign-in needs from an OIDC issuer. *identity.Issuer meets it.
type Issuer interface {
	AuthCodeURL(ctx context.Context, state, nonce, verifier string) (string, error)
	Exchange(ctx context.Context, code, verifier string) (rawIDToken string, err error)
	Verify(ctx context.Context, rawIDToken, nonce string) (identity.Claims, error)
	LogoutHints(rawIDToken string, c identity.Claims) identity.LogoutHints
	EndSessionURL(ctx context.Context, postLogoutURI string, h identity.LogoutHints) (string, error)
}

var _ Issuer = (*identity.Issuer)(nil)

// Session is a signed-in person. DisplayName falls back to the subject when the
// principal has no name.
type Session struct {
	PrincipalID uuid.UUID
	DisplayName string
	Roles       []string
}

// SignedIn is a completed sign-in: the session cookie's value, where to send the
// browser, and who signed in, for the log.
type SignedIn struct {
	Cookie      string
	ReturnTo    string
	PrincipalID uuid.UUID
}

// Ended is where sign-out sends the browser, and which hints went with it.
type Ended struct {
	URL         string
	IDTokenHint bool
	LogoutHint  bool
}

// The reasons a sign-in is refused, as design.md's Observability names them.
const (
	ReasonBadState          = "bad_state"
	ReasonIssuerError       = "issuer_error"
	ReasonIssuerUnreachable = "issuer_unreachable"
	ReasonExchangeFailed    = "exchange_failed"
	ReasonInvalidToken      = "invalid_token"
	ReasonRetired           = "retired"
	ReasonNotAPerson        = "not_a_person"
	ReasonDatabase          = "database"
)

// Refusal is a refused sign-in. Reason is for the log. Err can hold what the
// issuer said. Begin's comes from discovery, which is public, so it may be logged;
// Complete's can hold the token endpoint's reply, so it never reaches a log or a
// browser.
type Refusal struct {
	Reason string
	Err    error
}

func (r *Refusal) Error() string { return "auth: sign-in refused: " + r.Reason + ": " + r.Err.Error() }
func (r *Refusal) Unwrap() error { return r.Err }

func refuse(reason string, err error) error { return &Refusal{Reason: reason, Err: err} }

// Service signs people in and out, and resolves their sessions.
type Service struct {
	store     Store
	issuer    Issuer
	publicURL string
}

// New builds the service. publicURL is AURO_PUBLIC_URL, where sign-out sends the
// browser back to.
func New(store Store, issuer Issuer, publicURL string) *Service {
	return &Service{store: store, issuer: issuer, publicURL: publicURL}
}

// Begin starts a sign-in. The Login goes into the login cookie, and the browser
// goes to redirectURL at the issuer. returnTo is kept only if SafeReturnTo allows
// it. An issuer that can't be reached is a Refusal for issuer_unreachable.
func (s *Service) Begin(ctx context.Context, returnTo string) (Login, string, error) {
	l := Login{State: newToken(), Nonce: newToken(), Verifier: newToken(), ReturnTo: SafeReturnTo(returnTo)}
	u, err := s.issuer.AuthCodeURL(ctx, l.State, l.Nonce, l.Verifier)
	if err != nil {
		return Login{}, "", refuse(ReasonIssuerUnreachable, err)
	}
	return l, u, nil
}

// Complete finishes a sign-in at the callback. login is the value of the login
// cookie named for gotState, or "" when there is none, and code is "" when the
// issuer sent error= instead. Every failure is a *Refusal, checked in the order of
// design.md's reasons.
func (s *Service) Complete(ctx context.Context, login, gotState, code string) (SignedIn, error) {
	if !ValidState(gotState) {
		return SignedIn{}, refuse(ReasonBadState, errors.New("the state is malformed"))
	}
	l, err := decodeLogin(login)
	if err != nil {
		return SignedIn{}, refuse(ReasonBadState, err)
	}
	if subtle.ConstantTimeCompare([]byte(l.State), []byte(gotState)) != 1 {
		return SignedIn{}, refuse(ReasonBadState, errors.New("the state differs from the login cookie's"))
	}
	if code == "" {
		return SignedIn{}, refuse(ReasonIssuerError, errors.New("the issuer sent no code"))
	}
	raw, err := s.issuer.Exchange(ctx, code, l.Verifier)
	if err != nil {
		return SignedIn{}, refuse(issuerReason(err, ReasonExchangeFailed), err)
	}
	claims, err := s.issuer.Verify(ctx, raw, l.Nonce)
	if err != nil {
		return SignedIn{}, refuse(issuerReason(err, ReasonInvalidToken), err)
	}
	cookie := newToken()
	principalID, err := s.store.SignIn(ctx, claims, NewSession{
		ID: sessionID(cookie), Roles: claims.Roles, Lifetime: sessionLifetime,
		Hints: s.issuer.LogoutHints(raw, claims),
	})
	switch {
	case errors.Is(err, ErrRetired):
		return SignedIn{}, refuse(ReasonRetired, err)
	case errors.Is(err, ErrNotAPerson):
		return SignedIn{}, refuse(ReasonNotAPerson, err)
	case err != nil:
		return SignedIn{}, refuse(ReasonDatabase, err)
	}
	return SignedIn{Cookie: cookie, ReturnTo: SafeReturnTo(l.ReturnTo), PrincipalID: principalID}, nil
}

// issuerReason is issuer_unreachable when the issuer didn't answer, and otherwise
// the reason for the step that failed.
func issuerReason(err error, otherwise string) string {
	if errors.Is(err, identity.ErrUnreachable) {
		return ReasonIssuerUnreachable
	}
	return otherwise
}

// Resolve finds the session a cookie names. It returns ErrNoSession for a missing,
// malformed, expired, idle or retired session, so any other error is the
// database's. It writes last_seen_at at most once a minute.
func (s *Service) Resolve(ctx context.Context, cookie string) (Session, error) {
	if !validToken(cookie) {
		return Session{}, ErrNoSession
	}
	id := sessionID(cookie)
	row, err := s.store.Session(ctx, id)
	if errors.Is(err, ErrNoSession) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("auth: read the session: %w", err)
	}
	idle := row.Now.Sub(row.LastSeenAt)
	if row.Retired || !row.Now.Before(row.ExpiresAt) || idle > idleTimeout {
		return Session{}, ErrNoSession
	}
	if idle >= touchEvery {
		if err := s.store.Touch(ctx, id); err != nil {
			return Session{}, fmt.Errorf("auth: touch the session: %w", err)
		}
	}
	name := row.DisplayName
	if name == "" {
		name = row.Subject
	}
	return Session{PrincipalID: row.PrincipalID, DisplayName: name, Roles: row.Roles}, nil
}

// End signs a session out, and returns where to send the browser: the issuer's
// end-session page, with the hints the session held, or "/" when there was no
// session cookie, or the issuer has no such page or doesn't answer. Only the
// delete failing is an error, because the Auro session must be gone before the
// browser leaves.
func (s *Service) End(ctx context.Context, cookie string) (Ended, error) {
	home := Ended{URL: "/"}
	if !validToken(cookie) {
		return home, nil
	}
	h, err := s.store.Delete(ctx, sessionID(cookie))
	if err != nil {
		return Ended{}, fmt.Errorf("auth: delete the session: %w", err)
	}
	u, err := s.issuer.EndSessionURL(ctx, s.publicURL+"/", h)
	if err != nil || u == "" {
		return home, nil
	}
	return Ended{URL: u, IDTokenHint: h.IDToken != "", LogoutHint: h.LogoutHint != ""}, nil
}
