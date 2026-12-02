package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/authorizerclient"
	"github.com/Type-B-Digital/auro/internal/azurevm"
	"github.com/Type-B-Digital/auro/internal/connect"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/evidence"
	"github.com/Type-B-Digital/auro/internal/identity"
	"github.com/Type-B-Digital/auro/internal/registry"
	"github.com/Type-B-Digital/auro/internal/teamsbot"
)

// connectTokenEnv holds the SHA-256 of Connect's token, in hex. It's optional:
// without it, Connect's operations answer 401 to every bearer token.
const connectTokenEnv = "AURO_CONNECT_TOKEN_SHA256"

// botTokenEnv holds the SHA-256 of the Teams bot's token, in hex (AURO-28). It's
// optional: without it, both of the bot's operations answer 401.
const botTokenEnv = "AURO_TEAMS_BOT_TOKEN_SHA256"

// internalAddrEnv is the internal listener's address, such as :8081, which serves
// only the bot's answers and which nothing publishes (AURO-28). It's optional:
// without it, the bot can't answer a card, and approvals wait in the console.
const internalAddrEnv = "AURO_INTERNAL_ADDR"

// botURLEnv is the Teams bot's base URL on the private network, such as
// http://teams-bot:8080, where the notifier sends cards (AURO-28) and requesters'
// notices (AURO-163). It's optional: without it, no card or notice is sent and
// approvals wait in the console.
const botURLEnv = "AURO_TEAMS_BOT_URL"

// notifyTokenEnv is the token the registry sends the bot with each card and
// notice. It's required when botURLEnv is set.
const notifyTokenEnv = "AURO_TEAMS_BOT_NOTIFY_TOKEN"

// authorizerEnv is the Authorizer's host and port, for Connect's interactions.
// It's optional: without it, every interactions batch answers 503.
const authorizerEnv = "AURO_AUTHORIZER_ADDR"

// config is what the registry needs to serve. It is read only when serving, so
// -version, -migrate and -healthcheck ask for nothing new.
type config struct {
	publicURL   string
	issuersFile string
	databaseURL string
	// connectToken is the decoded AURO_CONNECT_TOKEN_SHA256, or nil when it's unset.
	connectToken *[32]byte
	// botToken is the decoded AURO_TEAMS_BOT_TOKEN_SHA256, or nil when it's unset.
	botToken *[32]byte
	// internalAddr is AURO_INTERNAL_ADDR, or "" for no internal listener.
	internalAddr string
	// botURL and notifyToken are where cards and notices go and what goes with
	// them, or "" for neither.
	botURL      string
	notifyToken string
	// organisationName is AURO_ORGANISATION_NAME, trimmed, or "" for none
	// (AURO-162). The console leaves the line out without one.
	organisationName string
	// evidenceDir is optional. Without it the evidence list still works, and a
	// download answers 500 and logs evidence.file_failed.
	evidenceDir string
}

// loadConfig reads the env, and names every missing value at once.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{
		publicURL:        getenv("AURO_PUBLIC_URL"),
		issuersFile:      getenv("AURO_ISSUERS_FILE"),
		databaseURL:      getenv("DATABASE_URL"),
		evidenceDir:      getenv("AURO_EVIDENCE_DIR"),
		organisationName: strings.TrimSpace(getenv("AURO_ORGANISATION_NAME")),
		internalAddr:     getenv(internalAddrEnv),
		botURL:           getenv(botURLEnv),
		notifyToken:      getenv(notifyTokenEnv),
	}
	var missing []string
	for _, v := range []struct{ name, value string }{
		{"AURO_PUBLIC_URL", c.publicURL},
		{"AURO_ISSUERS_FILE", c.issuersFile},
		{"DATABASE_URL", c.databaseURL},
	} {
		if v.value == "" {
			missing = append(missing, v.name)
		}
	}
	if len(missing) > 0 {
		return config{}, fmt.Errorf("not set: %s", strings.Join(missing, ", "))
	}
	origin, err := publicOrigin(c.publicURL)
	if err != nil {
		return config{}, fmt.Errorf("AURO_PUBLIC_URL %s: %w", c.publicURL, err)
	}
	c.publicURL = origin
	if v := getenv(connectTokenEnv); v != "" {
		sum, err := tokenHash(connectTokenEnv, "Connect's token", v)
		if err != nil {
			return config{}, err
		}
		c.connectToken = &sum
	}
	if v := getenv(botTokenEnv); v != "" {
		sum, err := tokenHash(botTokenEnv, "the Teams bot's token", v)
		if err != nil {
			return config{}, err
		}
		c.botToken = &sum
	}
	if c.botURL != "" {
		if err := botURL(c.botURL); err != nil {
			return config{}, fmt.Errorf("%s: %w", botURLEnv, err)
		}
		if c.notifyToken == "" {
			return config{}, fmt.Errorf("%s is set, so %s is needed too", botURLEnv, notifyTokenEnv)
		}
	}
	if c.evidenceDir != "" {
		if info, err := os.Stat(c.evidenceDir); err != nil {
			return config{}, fmt.Errorf("AURO_EVIDENCE_DIR: %w", err)
		} else if !info.IsDir() {
			return config{}, fmt.Errorf("AURO_EVIDENCE_DIR %s: is not a directory", c.evidenceDir)
		}
	}
	return c, nil
}

// botURL checks the bot's base URL. Its error never holds the value, which
// could carry a credential by mistake.
func botURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("is not an http:// or https:// URL such as http://teams-bot:8080")
	}
	if u.User != nil {
		return errors.New("has credentials in it, which the bot's URL never needs: the registry sends AURO_TEAMS_BOT_NOTIFY_TOKEN")
	}
	return nil
}

// tokenHash decodes the SHA-256 of whose token, written in env as 64 hex
// characters. Its error never holds the value, because it may be the token
// itself, put there by mistake.
func tokenHash(env, whose, v string) ([32]byte, error) {
	var sum [32]byte
	if len(v) != hex.EncodedLen(len(sum)) {
		return sum, fmt.Errorf("%s is not 64 hex characters, the SHA-256 of %s", env, whose)
	}
	if _, err := hex.Decode(sum[:], []byte(v)); err != nil {
		// hex's own error quotes the byte, so it isn't wrapped.
		return sum, fmt.Errorf("%s holds a character that isn't hex", env)
	}
	// Hashing a shell variable that isn't set gives this, and it would let an
	// empty token in.
	if sum == sha256.Sum256(nil) {
		return sum, fmt.Errorf("%s is the SHA-256 of an empty string, so %s would be empty", env, whose)
	}
	return sum, nil
}

// publicOrigin is the console's origin, which the redirect URI and the cookies'
// Secure and __Host- are built from. Plain http:// is allowed only on this
// machine, so neither can be turned off by accident.
func publicOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return "", errors.New("is not an origin such as https://auro.example.org")
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("is an origin only, with no path or query")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if h := u.Hostname(); h != "127.0.0.1" && h != "localhost" {
			return "", errors.New("plain http:// is allowed only on 127.0.0.1 or localhost")
		}
	default:
		return "", errors.New("is not https:// or http://")
	}
	return u.Scheme + "://" + u.Host, nil
}

// assertionSources are the sources an issuer file's assertion credential can name.
// azure_vm is the VM's user-assigned identity, whose client ID is the credential's
// env value, asked on the VM's own metadata address. Each failure is logged.
func assertionSources(logger *slog.Logger) identity.Sources {
	return identity.Sources{
		"azure_vm": func(clientID string) identity.AssertionSource {
			return identity.Logged("azure_vm", azurevm.New(clientID), logger)
		},
	}
}

// served is what the registry listens with: the public handler, and the internal
// one with its address, which is "" when AURO_INTERNAL_ADDR is unset.
type served struct {
	public       http.Handler
	internal     http.Handler
	internalAddr string
	// notifier always runs: it expires approvals, and sends cards and notices
	// when the bot's URL is set (AURO-28, AURO-163).
	notifier *approvals.Notifier
}

// newHandler builds everything the registry serves from the env, and fails on the
// first thing missing or wrong, before anything listens. The pool connects
// lazily, so a database that is down answers 503 rather than stopping the binary.
func newHandler(getenv func(string) string, logger *slog.Logger) (served, *pgxpool.Pool, error) {
	c, err := loadConfig(getenv)
	if err != nil {
		return served{}, nil, err
	}
	issuers, err := identity.Load(c.issuersFile)
	if err != nil {
		return served{}, nil, fmt.Errorf("AURO_ISSUERS_FILE: %w", err)
	}
	if err := issuers.Check(getenv, assertionSources(logger)); err != nil {
		return served{}, nil, fmt.Errorf("AURO_ISSUERS_FILE: %w", err)
	}
	issuer, err := issuers.LoginIssuer(c.publicURL + "/auth/callback")
	if err != nil {
		return served{}, nil, err
	}
	pool, err := pgxpool.New(context.Background(), c.databaseURL)
	if err != nil {
		return served{}, nil, fmt.Errorf("DATABASE_URL: %w", err)
	}
	packs, err := evidence.New(pool, c.evidenceDir)
	if err != nil {
		return served{}, nil, fmt.Errorf("AURO_EVIDENCE_DIR: %w", err)
	}
	svc := auth.New(auth.NewPostgres(pool), issuer, c.publicURL)
	cfg := api.Config{PublicURL: c.publicURL, IssuerURL: issuer.URL(), Logger: logger}
	var connectID uuid.UUID // uuid.Nil without a token, which the store refuses
	if c.connectToken != nil {
		if connectID, err = ensureConnect(pool); err != nil {
			pool.Close()
			return served{}, nil, err
		}
		cfg.Connect = &api.ConnectToken{SHA256: *c.connectToken, PrincipalID: connectID}
	}
	if c.botToken != nil {
		botID, err := ensureTeamsBot(pool)
		if err != nil {
			pool.Close()
			return served{}, nil, err
		}
		cfg.TeamsBot = &api.BotToken{SHA256: *c.botToken, PrincipalID: botID}
	}
	d, err := decider(getenv)
	if err != nil {
		pool.Close()
		return served{}, nil, err
	}
	srv := &api.Server{
		Connect: connect.New(pool, connectID), Decider: d,
		Decisions: decisionlog.NewReader(pool), Approvals: approvals.NewReader(pool), Evidence: packs,
		Registry:         registry.NewReader(pool),
		OrganisationName: c.organisationName,
		ApprovalService:  approvals.NewService(pool, nil),
	}
	notifier := &approvals.Notifier{
		Service: srv.ApprovalService, Pool: pool, Every: 3 * time.Second, Logger: logger, PublicURL: c.publicURL,
	}
	if c.botURL != "" {
		// One client sends the approvers' cards, tells the people approvals
		// acted for (AURO-163), and updates the cards once they close (AURO-193).
		bot := teamsbot.New(c.botURL, c.notifyToken)
		notifier.Sender, notifier.Teller, notifier.Updater = bot, bot, bot
	}
	out := served{public: api.NewHandler(cfg, svc, srv), internalAddr: c.internalAddr, notifier: notifier}
	if c.internalAddr != "" {
		out.internal = api.NewInternalHandler(cfg, srv)
	}
	return out, pool, nil
}

// decider is the Authorizer's client for Connect's interactions, and nil when
// AURO_AUTHORIZER_ADDR is unset. It connects on the first call, so an Authorizer
// that's down doesn't stop the registry, and only an address it can't parse does.
func decider(getenv func(string) string) (connect.Decider, error) {
	addr := getenv(authorizerEnv)
	if addr == "" {
		return nil, nil
	}
	client, err := authorizerclient.Dial(addr)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", authorizerEnv, err)
	}
	return client, nil
}

// ensureTeamsBot makes the Teams bot's principal if it's missing, as
// ensureConnect does for Connect's.
func ensureTeamsBot(pool *pgxpool.Pool) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	id, err := registry.EnsureTeamsBot(ctx, pool)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%s is set, but %w", botTokenEnv, err)
	}
	return id, nil
}

// ensureConnect makes Connect's principal if it's missing, so a token that's
// configured always has one to resolve to. Unlike the rest of the registry, this
// needs the database at start-up: one that's down stops the binary, and the
// deployment restarts it.
func ensureConnect(pool *pgxpool.Pool) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	id, err := registry.EnsureConnect(ctx, pool)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%s is set, but %w", connectTokenEnv, err)
	}
	return id, nil
}
