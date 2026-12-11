// Package authtest has fakes of auth.Store and auth.Issuer, for tests. Nothing
// else imports it: the only session store that ships is Postgres.
package authtest

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// Store is an in-memory auth.Store with its own clock, which Advance moves.
type Store struct {
	mu         sync.Mutex
	now        time.Time
	err        error
	retired    map[string]bool
	notPeople  map[string]bool
	principals map[string]uuid.UUID
	sessions   map[string]auth.StoredSession
	hints      map[string]identity.LogoutHints
	touches    int
}

var _ auth.Store = (*Store)(nil)

func NewStore() *Store {
	return &Store{
		now:        time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC),
		retired:    map[string]bool{},
		notPeople:  map[string]bool{},
		principals: map[string]uuid.UUID{},
		sessions:   map[string]auth.StoredSession{},
		hints:      map[string]identity.LogoutHints{},
	}
}

// Advance moves the store's clock on.
func (s *Store) Advance(d time.Duration) { s.mu.Lock(); s.now = s.now.Add(d); s.mu.Unlock() }

// Fail makes every call return err, as a broken database would. nil mends it.
func (s *Store) Fail(err error) { s.mu.Lock(); s.err = err; s.mu.Unlock() }

// Retire retires the principal with this subject.
func (s *Store) Retire(subject string) { s.mu.Lock(); s.retired[subject] = true; s.mu.Unlock() }

// NotAPerson makes the principal with this subject an agent, a vendor agent or an app.
func (s *Store) NotAPerson(subject string) { s.mu.Lock(); s.notPeople[subject] = true; s.mu.Unlock() }

// Sessions is how many sessions are stored.
func (s *Store) Sessions() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.sessions) }

// Touches is how many times last_seen_at was written.
func (s *Store) Touches() int { s.mu.Lock(); defer s.mu.Unlock(); return s.touches }

// Hints are the sign-out hints stored with the session with this ID.
func (s *Store) Hints(id []byte) identity.LogoutHints {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hints[string(id)]
}

// Stored is the session with this ID, as it would be in auth.session.
func (s *Store) Stored(id []byte) (auth.StoredSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.sessions[string(id)]
	return row, ok
}

func (s *Store) SignIn(_ context.Context, c identity.Claims, n auth.NewSession) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return uuid.Nil, s.err
	}
	if s.retired[c.Subject] {
		return uuid.Nil, auth.ErrRetired
	}
	if s.notPeople[c.Subject] {
		return uuid.Nil, auth.ErrNotAPerson
	}
	key := c.Issuer + " " + c.Subject
	id, ok := s.principals[key]
	if !ok {
		id = uuid.Must(uuid.NewV7())
		s.principals[key] = id
	}
	s.sessions[string(n.ID)] = auth.StoredSession{
		PrincipalID: id, DisplayName: c.Name, Subject: c.Subject, Roles: n.Roles,
		ExpiresAt: s.now.Add(n.Lifetime), LastSeenAt: s.now,
	}
	s.hints[string(n.ID)] = n.Hints
	return id, nil
}

func (s *Store) Session(_ context.Context, id []byte) (auth.StoredSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return auth.StoredSession{}, s.err
	}
	row, ok := s.sessions[string(id)]
	if !ok {
		return auth.StoredSession{}, auth.ErrNoSession
	}
	row.Retired, row.Now = s.retired[row.Subject], s.now
	return row, nil
}

func (s *Store) Touch(_ context.Context, id []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	if row, ok := s.sessions[string(id)]; ok {
		row.LastSeenAt = s.now
		s.sessions[string(id)] = row
		s.touches++
	}
	return nil
}

func (s *Store) Delete(_ context.Context, id []byte) (identity.LogoutHints, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return identity.LogoutHints{}, s.err
	}
	h := s.hints[string(id)]
	delete(s.sessions, string(id))
	delete(s.hints, string(id))
	return h, nil
}

// Issuer is a fake auth.Issuer. Approve stands in for the person signing in, and
// Exchange and Verify check the verifier and nonce, as a real issuer and
// identity.Issuer do. Set a field's error to make that call fail.
type Issuer struct {
	// Claims is what Verify returns for a token it accepts.
	Claims identity.Claims
	// EndSession is the issuer's end-session endpoint, or "" for none.
	EndSession string
	// IDTokenHint makes LogoutHints keep the raw ID token, as the issuer file's
	// id_token_hint does.
	IDTokenHint bool

	AuthCodeErr, ExchangeErr, VerifyErr, EndSessionErr error

	mu     sync.Mutex
	logins map[string]auth.Login // by state, then by code and by token
}

var _ auth.Issuer = (*Issuer)(nil)

func (i *Issuer) AuthCodeURL(_ context.Context, state, nonce, verifier string) (string, error) {
	if i.AuthCodeErr != nil {
		return "", i.AuthCodeErr
	}
	i.remember(state, auth.Login{State: state, Nonce: nonce, Verifier: verifier})
	return "https://issuer.northwind.test/authorize?" + url.Values{"state": {state}}.Encode(), nil
}

// Approve is the person signing in at the issuer for state: it returns the code
// the issuer sends back to the callback.
func (i *Issuer) Approve(state string) string {
	code := "code-for-" + state
	i.remember(code, i.login(state))
	return code
}

func (i *Issuer) Exchange(_ context.Context, code, verifier string) (string, error) {
	if i.ExchangeErr != nil {
		return "", i.ExchangeErr
	}
	l := i.login(code)
	if l.State == "" || l.Verifier != verifier {
		return "", fmt.Errorf("%w: invalid_grant", identity.ErrExchange)
	}
	token := "token-for-" + l.State
	i.remember(token, l)
	return token, nil
}

func (i *Issuer) Verify(_ context.Context, rawIDToken, nonce string) (identity.Claims, error) {
	if i.VerifyErr != nil {
		return identity.Claims{}, i.VerifyErr
	}
	if l := i.login(rawIDToken); l.State == "" || l.Nonce != nonce {
		return identity.Claims{}, fmt.Errorf("%w: the nonce differs", identity.ErrInvalidToken)
	}
	return i.Claims, nil
}

func (i *Issuer) LogoutHints(rawIDToken string, c identity.Claims) identity.LogoutHints {
	h := identity.LogoutHints{LogoutHint: c.LogoutHint}
	if i.IDTokenHint {
		h.IDToken = rawIDToken
	}
	return h
}

func (i *Issuer) EndSessionURL(_ context.Context, postLogoutURI string, h identity.LogoutHints) (string, error) {
	if i.EndSessionErr != nil || i.EndSession == "" {
		return "", i.EndSessionErr
	}
	q := url.Values{"post_logout_redirect_uri": {postLogoutURI}}
	if h.IDToken != "" {
		q.Set("id_token_hint", h.IDToken)
	}
	if h.LogoutHint != "" {
		q.Set("logout_hint", h.LogoutHint)
	}
	return i.EndSession + "?" + q.Encode(), nil
}

func (i *Issuer) remember(key string, l auth.Login) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.logins == nil {
		i.logins = map[string]auth.Login{}
	}
	i.logins[key] = l
}

func (i *Issuer) login(key string) auth.Login {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.logins[key]
}
