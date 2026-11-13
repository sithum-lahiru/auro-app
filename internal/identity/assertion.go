package identity

import (
	"context"
	"errors"
	"log/slog"
)

// jwtBearer is RFC 7523's client_assertion_type, for a JWT sent in place of a
// client secret.
const jwtBearer = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"

// An AssertionSource gives the token a client sends in place of a secret, as an
// RFC 7523 client assertion. It is asked once for each code exchange.
type AssertionSource interface {
	Assertion(ctx context.Context) (string, error)
}

// Sources are the assertion sources a binary has, by the name an issuer file
// gives in credential.source. Each takes the value of the credential's env var.
type Sources map[string]func(env string) AssertionSource

// Logged wraps a source so each failure logs identity.assertion_failed at warn,
// with the source's name and the HTTP status when the error carries one. It
// never logs the token or a response body.
func Logged(name string, src AssertionSource, logger *slog.Logger) AssertionSource {
	return logged{name: name, src: src, logger: logger}
}

type logged struct {
	name   string
	src    AssertionSource
	logger *slog.Logger
}

// statusError is how an adapter's error carries an HTTP status, so this package
// never imports an adapter (ADR-009).
type statusError interface {
	error
	HTTPStatus() int
}

func (l logged) Assertion(ctx context.Context) (string, error) {
	a, err := l.src.Assertion(ctx)
	if err == nil {
		return a, nil
	}
	// The error's text is never logged: a source's error may quote what it was
	// sent back, and a source's answer is a token.
	attrs := []any{"source", l.name}
	if s, ok := errors.AsType[statusError](err); ok {
		attrs = append(attrs, "status", s.HTTPStatus())
	}
	l.logger.WarnContext(ctx, "identity.assertion_failed", attrs...)
	return "", err
}
