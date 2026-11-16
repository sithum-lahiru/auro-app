package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/azurevm"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/evidence"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// config is what the registry needs to serve. It is read only when serving, so
// -version, -migrate and -healthcheck ask for nothing new.
type config struct {
	publicURL   string
	issuersFile string
	databaseURL string
	// evidenceDir is optional. Without it the evidence list still works, and a
	// download answers 500 and logs evidence.file_failed.
	evidenceDir string
}

// loadConfig reads the env, and names every missing value at once.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{
		publicURL:   getenv("AURO_PUBLIC_URL"),
		issuersFile: getenv("AURO_ISSUERS_FILE"),
		databaseURL: getenv("DATABASE_URL"),
		evidenceDir: getenv("AURO_EVIDENCE_DIR"),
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
	if c.evidenceDir != "" {
		if info, err := os.Stat(c.evidenceDir); err != nil {
			return config{}, fmt.Errorf("AURO_EVIDENCE_DIR: %w", err)
		} else if !info.IsDir() {
			return config{}, fmt.Errorf("AURO_EVIDENCE_DIR %s: is not a directory", c.evidenceDir)
		}
	}
	return c, nil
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

// newHandler builds everything the registry serves from the env, and fails on the
// first thing missing or wrong, before anything listens. The pool connects
// lazily, so a database that is down answers 503 rather than stopping the binary.
func newHandler(getenv func(string) string, logger *slog.Logger) (http.Handler, *pgxpool.Pool, error) {
	c, err := loadConfig(getenv)
	if err != nil {
		return nil, nil, err
	}
	issuers, err := identity.Load(c.issuersFile)
	if err != nil {
		return nil, nil, fmt.Errorf("AURO_ISSUERS_FILE: %w", err)
	}
	if err := issuers.Check(getenv, assertionSources(logger)); err != nil {
		return nil, nil, fmt.Errorf("AURO_ISSUERS_FILE: %w", err)
	}
	issuer, err := issuers.LoginIssuer(c.publicURL + "/auth/callback")
	if err != nil {
		return nil, nil, err
	}
	pool, err := pgxpool.New(context.Background(), c.databaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("DATABASE_URL: %w", err)
	}
	packs, err := evidence.New(pool, c.evidenceDir)
	if err != nil {
		return nil, nil, fmt.Errorf("AURO_EVIDENCE_DIR: %w", err)
	}
	svc := auth.New(auth.NewPostgres(pool), issuer, c.publicURL)
	cfg := api.Config{PublicURL: c.publicURL, IssuerURL: issuer.URL(), Logger: logger}
	srv := &api.Server{Decisions: decisionlog.NewReader(pool), Approvals: approvals.NewReader(pool), Evidence: packs}
	return api.NewHandler(cfg, svc, srv), pool, nil
}
