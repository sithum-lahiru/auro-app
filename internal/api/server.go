// Package api is the registry's HTTP surface, the transport layer in ADR-028: the
// mux, the sign-in routes and their cookies, the session middleware, and the
// generated strict server. It turns requests into plain values for the areas, and
// their answers into status codes.
package api

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/console"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/evidence"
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
}

// Server implements the generated strict interface, with one file per area. Each
// field is an area's reader, and only that area's routes use it, so &Server{}
// still serves sign-in and /api/v1/me.
type Server struct {
	Decisions *decisionlog.Reader
	Approvals *approvals.Reader
	Evidence  *evidence.Packs
}

var _ generated.StrictServerInterface = (*Server)(nil)

// NewHandler is the registry's whole mux. Routes register by path, not "GET /", because
// "GET /" beside "/api/" panics at startup; the console checks its own method.
// /api/v1/me and /api/ are separate patterns on one generated handler, so the one API
// route a session with no roles reaches is visible here. Both start with apiRequest,
// and check the session and role before the contract, so a caller with no session
// can't map the API by its 404s and 405s.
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
	mux.Handle("/api/v1/me", h.apiRequest(csrf.Handler(h.requireSession(api))))
	mux.Handle("/api/", h.apiRequest(csrf.Handler(h.requireSession(requireAnyRole(api)))))
	mux.Handle(console.Path, console.Handler(h.redirectWithoutSession))
	return mux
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

// routes holds what the sign-in routes and the session middleware share.
type routes struct {
	svc       *auth.Service
	log       *slog.Logger
	secure    bool
	prefix    string // "__Host-" on HTTPS
	issuerURL string
}

func newRoutes(cfg Config, svc *auth.Service) *routes {
	h := &routes{svc: svc, log: cfg.Logger, issuerURL: cfg.IssuerURL}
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
