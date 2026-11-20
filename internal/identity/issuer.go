package identity

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// issuerTimeout bounds every call to an issuer: discovery, its keys and the code
// exchange. A stalled issuer then fails a sign-in instead of hanging it.
const issuerTimeout = 5 * time.Second

// The three ways a call to the issuer fails, for the caller's refusal reasons.
var (
	// ErrUnreachable means the issuer didn't answer in time, or its discovery
	// document couldn't be used.
	ErrUnreachable = errors.New("identity: issuer unreachable")
	// ErrExchange means the token endpoint refused the code, the verifier or the
	// client, or answered with no ID token.
	ErrExchange = errors.New("identity: code exchange refused")
	// ErrInvalidToken means the ID token failed a check.
	ErrInvalidToken = errors.New("identity: invalid ID token")

	errNoNonce = errors.New("no nonce to compare")
)

// Issuer signs people in with one issuer. Discovery is lazy and retried: nothing
// reaches the issuer until the first sign-in, and a discovery that fails is tried
// again on the next one, so an issuer outage never stops the binary or /healthz.
type Issuer struct {
	url         string
	clientID    string
	secret      string
	assertion   AssertionSource
	redirectURL string
	scopes      []string
	names       claimNames
	idTokenHint bool
	client      *http.Client
	timeout     time.Duration

	mu    sync.Mutex
	found *discovered
}

// discovered is what discovery gives an issuer. It is kept once it succeeds.
type discovered struct {
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	endSession string
}

func newIssuer(c issuerConfig, redirectURL string) *Issuer {
	return &Issuer{
		url:         c.url,
		clientID:    c.clientID,
		secret:      c.secret,
		assertion:   c.assertion,
		redirectURL: redirectURL,
		scopes:      c.Scopes,
		names:       c.Claims,
		idTokenHint: c.IDTokenHint,
		client:      &http.Client{Timeout: issuerTimeout},
		timeout:     issuerTimeout,
	}
}

// URL is the issuer's URL, with ${NAME} expanded. It isn't secret.
func (i *Issuer) URL() string { return i.url }

// AuthCodeURL is where the browser goes to sign in: the code flow, with an S256
// challenge made from verifier, and the state and nonce.
func (i *Issuer) AuthCodeURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	d, err := i.discover(ctx)
	if err != nil {
		return "", err
	}
	return d.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce)), nil
}

// Exchange trades a code for the raw ID token. The client authenticates in the POST
// body, with its secret or with a fresh assertion from its source, and the PKCE
// verifier goes with it. No other token is kept.
func (i *Issuer) Exchange(ctx context.Context, code, verifier string) (string, error) {
	d, err := i.discover(ctx)
	if err != nil {
		return "", err
	}
	ctx, cancel := i.call(ctx)
	defer cancel()
	opts := []oauth2.AuthCodeOption{oauth2.VerifierOption(verifier)}
	if i.assertion != nil {
		// The source shares the exchange's timeout. Its error stays out of the
		// returned one, because a source's error may quote what it was sent back;
		// Logged records the failure.
		a, err := i.assertion.Assertion(ctx)
		if err != nil {
			return "", fmt.Errorf("%w: the assertion source failed", ErrExchange)
		}
		opts = append(opts,
			oauth2.SetAuthURLParam("client_assertion_type", jwtBearer),
			oauth2.SetAuthURLParam("client_assertion", a))
	}
	tok, err := d.oauth.Exchange(ctx, code, opts...)
	if err != nil {
		var refused *oauth2.RetrieveError
		var transport *url.Error
		if !errors.As(err, &refused) && (errors.As(err, &transport) || errors.Is(err, context.DeadlineExceeded)) {
			return "", fmt.Errorf("%w: %w", ErrUnreachable, err)
		}
		return "", fmt.Errorf("%w: %w", ErrExchange, err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return "", fmt.Errorf("%w: the token response has no id_token", ErrExchange)
	}
	return raw, nil
}

// Verify checks an ID token and maps its claims. It must be signed RS256 with the
// issuer's keys, whatever the issuer advertises, its iss, aud and exp must hold,
// and its nonce must be the one this sign-in sent, which go-oidc leaves to us.
func (i *Issuer) Verify(ctx context.Context, rawIDToken, nonce string) (Claims, error) {
	if nonce == "" {
		return Claims{}, fmt.Errorf("%w: %w", ErrInvalidToken, errNoNonce)
	}
	d, err := i.discover(ctx)
	if err != nil {
		return Claims{}, err
	}
	ctx, cancel := i.call(ctx)
	defer cancel()
	tok, err := d.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return Claims{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if subtle.ConstantTimeCompare([]byte(tok.Nonce), []byte(nonce)) != 1 {
		return Claims{}, fmt.Errorf("%w: the nonce differs", ErrInvalidToken)
	}
	var raw map[string]any
	if err := tok.Claims(&raw); err != nil {
		return Claims{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	c, err := i.names.claims(i.url, raw)
	if err != nil {
		return Claims{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	return c, nil
}

// LogoutHints are what sign-out tells the issuer about the session it ends. Either
// may be "", and an empty one is not sent.
type LogoutHints struct {
	IDToken    string
	LogoutHint string
}

// LogoutHints are the hints to keep for this sign-in: the raw ID token only when
// the issuer file sets id_token_hint, and the claims' logout hint.
func (i *Issuer) LogoutHints(rawIDToken string, c Claims) LogoutHints {
	h := LogoutHints{LogoutHint: c.LogoutHint}
	if i.idTokenHint {
		h.IDToken = rawIDToken
	}
	return h
}

// EndSessionURL is the issuer's sign-out page, which sends the browser back to
// postLogoutURI, with each hint that isn't "". It is "" when the issuer advertises
// no end-session endpoint.
func (i *Issuer) EndSessionURL(ctx context.Context, postLogoutURI string, h LogoutHints) (string, error) {
	d, err := i.discover(ctx)
	if err != nil {
		return "", err
	}
	if d.endSession == "" {
		return "", nil
	}
	u, err := url.Parse(d.endSession)
	if err != nil {
		return "", fmt.Errorf("%w: end_session_endpoint: %w", ErrUnreachable, err)
	}
	q := u.Query()
	q.Set("client_id", i.clientID)
	q.Set("post_logout_redirect_uri", postLogoutURI)
	if h.IDToken != "" {
		q.Set("id_token_hint", h.IDToken)
	}
	if h.LogoutHint != "" {
		q.Set("logout_hint", h.LogoutHint)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// discover returns what discovery found, running it if it hasn't succeeded yet.
// The lock isn't held across the network call, so callers never queue behind a
// stalled issuer; two first sign-ins may both discover, which is harmless.
func (i *Issuer) discover(ctx context.Context) (*discovered, error) {
	i.mu.Lock()
	found := i.found
	i.mu.Unlock()
	if found != nil {
		return found, nil
	}

	ctx, cancel := i.call(ctx)
	defer cancel()
	p, err := oidc.NewProvider(ctx, i.url)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	var meta struct {
		EndSession string `json:"end_session_endpoint"`
	}
	if err := p.Claims(&meta); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	endpoint := p.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	d := &discovered{
		oauth: oauth2.Config{
			ClientID:     i.clientID,
			ClientSecret: i.secret,
			Endpoint:     endpoint,
			RedirectURL:  i.redirectURL,
			Scopes:       i.scopes,
		},
		verifier:   p.Verifier(&oidc.Config{ClientID: i.clientID, SupportedSigningAlgs: []string{oidc.RS256}}),
		endSession: meta.EndSession,
	}

	i.mu.Lock()
	defer i.mu.Unlock()
	if i.found == nil {
		i.found = d
	}
	return i.found, nil
}

// call bounds ctx by the issuer timeout and gives it the issuer's HTTP client,
// which go-oidc and x/oauth2 both read from the context. go-oidc keeps the client
// from discovery's context for later key fetches, so they are bounded too.
func (i *Issuer) call(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(oidc.ClientContext(ctx, i.client), i.timeout)
}
