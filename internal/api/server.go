// Package api is the registry's HTTP surface, the transport layer in ADR-028: the
// mux, the sign-in routes and their cookies, the session middleware, and the
// generated strict server. It turns requests into plain values for the areas, and
// their answers into status codes.
package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/connect"
	"github.com/Type-B-Digital/auro/internal/console"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/evidence"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// Config is what the handler needs besides the services.
type Config struct {
	// PublicURL is AURO_PUBLIC_URL, the console's origin. An https:// URL makes
	// every cookie Secure and __Host-. Nothing is read from the request's Host.
	PublicURL string
	// IssuerURL is the login issuer's URL, for the line logged when it can't be
	// reached.
	IssuerURL string
	// Logger takes the auth.* events. nil means slog.Default().
	Logger *slog.Logger
	// Connect is Connect's service token. nil means Connect's operations answer 401
	// to every bearer token.
	Connect *ConnectToken
	// TeamsBot is the Teams bot's token, or nil when AURO_TEAMS_BOT_TOKEN_SHA256 is
	// unset, which makes both of the bot's operations answer 401.
	TeamsBot *BotToken
}

// ConnectToken is what a request needs to reach Connect's operations.
type ConnectToken struct {
	// SHA256 is the token's hash, AURO_CONNECT_TOKEN_SHA256. The token itself is
	// never held.
	SHA256 [32]byte
	// PrincipalID is the app principal with key connect, whose id a matching
	// request carries.
	PrincipalID uuid.UUID
}

// BotToken is what a request needs to reach the Teams bot's operations, as
// ConnectToken is for Connect's.
type BotToken struct {
	// SHA256 is the token's hash, AURO_TEAMS_BOT_TOKEN_SHA256. The token itself is
	// never held.
	SHA256 [32]byte
	// PrincipalID is the app principal with key teams-bot, whose id a matching
	// request carries.
	PrincipalID uuid.UUID
}

// Server implements the generated strict interface, with one file per area. Each
// field is an area's own, and only that area's routes use it, so &Server{}
// still serves sign-in and /api/v1/me.
type Server struct {
	// Registry reads the registry's counts and its policies for the console
	// (AURO-162).
	Registry  *registry.Reader
	Decisions *decisionlog.Reader
	Approvals *approvals.Reader
	// ApprovalService decides approvals. nil answers 500 to approve and deny.
	ApprovalService *approvals.Service
	Evidence        *evidence.Packs
	// Connect records Connect's runs. nil answers 503 to each of its operations.
	Connect *connect.Store
	// Decider asks the Authorizer about Connect's interactions. nil, when
	// AURO_AUTHORIZER_ADDR is unset, answers 503 to every interactions batch.
	Decider connect.Decider
	// OrganisationName is AURO_ORGANISATION_NAME, trimmed, or "" when the
	// deployment sets none (AURO-162).
	OrganisationName string

	// now is a test's clock, and nil is time.Now. summaryTimeout is a test's
	// deadline on the summary's reads, and zero is summaryDeadline. Both are set
	// through export_test.go.
	now            func() time.Time
	summaryTimeout time.Duration
}

var _ generated.StrictServerInterface = (*Server)(nil)

// NewHandler is the registry's whole mux. Routes register by path, not "GET /", because
// "GET /" beside "/api/" panics at startup; the console checks its own method.
// /api/v1/me, Connect's runs and /api/ are separate patterns on one generated
// handler, so who reaches what is visible here. Each starts with apiRequest, and
// checks the caller before the contract, so a caller with neither a session nor
// Connect's token can't map the API by its 404s and 405s.
//
// Connect's runs take only Connect's bearer token, and every other API route
// refuses one. A bearer request carries no cookie, so the cross-origin check
// doesn't apply to it, and one that also has a cookie is judged on its token.
func NewHandler(cfg Config, svc *auth.Service, srv *Server) http.Handler {
	h := newRoutes(cfg, svc)
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeProblem(w, http.StatusForbidden, typeCrossOrigin, "This request came from another site, so Auro refused it.")
	}))
	api := h.apiHandler(srv)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.HandleFunc("GET /auth/login", h.login)
	mux.HandleFunc("GET /auth/callback", h.callback)
	mux.Handle("POST /auth/logout", csrf.Handler(http.HandlerFunc(h.logout)))
	session := func(next http.Handler) http.Handler { return csrf.Handler(h.requireSession(next)) }
	connect := h.apiRequest(h.requireConnect(api, session(requireAnyRole(http.HandlerFunc(connectOnly)))))
	mux.Handle("/api/v1/me", h.apiRequest(refuseBearer(session(api))))
	mux.Handle(connectPath, connect)
	mux.Handle(connectPath+"/", connect)
	mux.Handle("/api/", h.apiRequest(refuseBearer(session(requireAnyRole(api)))))
	// The bot's answers are served only on the internal listener (NewInternalHandler).
	// Here they're not found, before any check, so a bot token from outside gets
	// nowhere and learns nothing.
	mux.Handle(botPath+"/", h.apiRequest(http.HandlerFunc(notHere)))
	mux.Handle(console.Path, console.Handler(h.redirectWithoutSession))
	return mux
}

// botPath is where the Teams bot's answers live, on the internal listener only.
const botPath = "/api/v1/approval-notifications"

// NewInternalHandler serves only the Teams bot's answers, behind the bot's token,
// with the same validate and api.request line as the public API. It's for
// AURO_INTERNAL_ADDR, which nothing publishes (AURO-28's design.md, decision 5).
// Every other path is not found.
func NewInternalHandler(cfg Config, srv *Server) http.Handler {
	h := newRoutes(cfg, nil)
	mux := http.NewServeMux()
	mux.Handle(botPath+"/", h.apiRequest(h.requireBot(h.apiHandler(srv))))
	mux.Handle("/", h.apiRequest(http.HandlerFunc(notHere)))
	return mux
}

// notHere answers a path that isn't served on this listener.
func notHere(w http.ResponseWriter, _ *http.Request) {
	writeProblem(w, http.StatusNotFound, typeNotFound, "Auro has nothing at this address.")
}

// apiHandler is the generated handler on srv, behind validate on the embedded
// contract (ADR-030). A request it can't read answers a 400 Problem, and a failure
// a 500 Problem with the error logged, so no error's text reaches the browser.
func (h *routes) apiHandler(srv generated.StrictServerInterface) http.Handler {
	badRequest := func(w http.ResponseWriter, _ *http.Request, _ error) {
		writeProblem(w, http.StatusBadRequest, typeInvalidRequest, "Auro couldn't read this request.")
	}
	strict := generated.NewStrictHandlerWithOptions(srv, []generated.StrictMiddlewareFunc{requireRole}, generated.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: badRequest,
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			h.log.Error("api.failed", "request_id", requestIDFrom(r.Context()), "path", r.URL.Path, "err", err)
			if errors.Is(err, errTooSlow) {
				writeProblem(w, http.StatusServiceUnavailable, typeUnavailable, "Auro took too long to count this. Try again in a minute.")
				return
			}
			if errors.Is(err, errUnavailable) {
				title := "Auro can't reach its database. Try again in a minute."
				if errors.Is(err, errAuthorizer) {
					title = "Auro can't reach its Authorizer. Try again in a minute."
				}
				writeProblem(w, http.StatusServiceUnavailable, typeUnavailable, title)
				return
			}
			writeProblem(w, http.StatusInternalServerError, typeInternal, "Something went wrong in Auro. Try again in a minute.")
		},
	})
	checked, err := validate(embeddedContract(), generated.HandlerWithOptions(strict, generated.StdHTTPServerOptions{ErrorHandlerFunc: badRequest}))
	if err != nil {
		panic(err)
	}
	return checked
}

// embeddedContract is the contract compiled into the binary. Only a bad build can
// fail to load or route it, so NewHandler panics rather than return an error, and
// TestTheEmbeddedContractRoutes loads it on every make check.
func embeddedContract() *openapi3.T {
	spec, err := generated.GetSpec()
	if err != nil {
		panic("api: the embedded contract doesn't load: " + err.Error())
	}
	return spec
}

// routes holds what the sign-in routes and the middleware share.
type routes struct {
	svc       *auth.Service
	log       *slog.Logger
	secure    bool
	prefix    string // "__Host-" on HTTPS
	issuerURL string
	connect   *ConnectToken
	bot       *BotToken
}

func newRoutes(cfg Config, svc *auth.Service) *routes {
	h := &routes{svc: svc, log: cfg.Logger, issuerURL: cfg.IssuerURL, connect: cfg.Connect, bot: cfg.TeamsBot}
	if h.log == nil {
		h.log = slog.Default()
	}
	if strings.HasPrefix(cfg.PublicURL, "https://") {
		h.secure, h.prefix = true, "__Host-"
	}
	return h
}

func private(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
}
