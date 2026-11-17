package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

// bearerToken is the token in the request's Authorization header, and whether the
// header names the Bearer scheme, in any case. A header with another scheme, or
// none, isn't a bearer token.
func bearerToken(r *http.Request) (string, bool) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	return strings.TrimSpace(token), true
}

// requireConnect is the gate on Connect's runs. A request with a bearer token goes
// on to next only if the token's SHA-256 is Connect's, compared in constant time.
// Its log line then carries the connect principal, and its context carries
// Connect's marker, which the role table reads. Any other token answers the same
// 401 as having no session, so a caller can't tell a wrong token from a right one
// sent to the wrong place. A request with no bearer token goes to orElse, so a
// console session is answered as one.
func (h *routes) requireConnect(next, orElse http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		switch {
		case !ok:
			orElse.ServeHTTP(w, r)
		case !h.isConnectToken(token):
			refuseToken(w)
		default:
			if info := requestInfoFrom(r.Context()); info != nil {
				info.principalID = h.connect.PrincipalID
			}
			next.ServeHTTP(w, r.WithContext(withConnect(r.Context())))
		}
	})
}

// connectKey is the context key of Connect's marker.
type connectKey struct{}

// withConnect marks a request as one that came with Connect's token. Only
// requireConnect sets it, after the token matches. It isn't the request's
// principal id, because a session sets that too.
func withConnect(ctx context.Context) context.Context {
	return context.WithValue(ctx, connectKey{}, true)
}

// isConnect is whether the request came with Connect's token.
func isConnect(ctx context.Context) bool {
	marked, _ := ctx.Value(connectKey{}).(bool)
	return marked
}

// isConnectToken is false for an empty token, whatever hash is configured, and for
// every token when none is.
func (h *routes) isConnectToken(token string) bool {
	if h.connect == nil || token == "" {
		return false
	}
	sum := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(sum[:], h.connect.SHA256[:]) == 1
}

// requireBot is the gate on the Teams bot's answers, on the internal listener
// only. A request goes on to next only with a bearer token whose SHA-256 is the
// bot's, compared in constant time. Its log line then carries the bot's
// principal, and its context the bot's marker, which the role table reads. No
// token, a console session alone, or any other token answers the same 401.
func (h *routes) requireBot(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok || !h.isBotToken(token) {
			refuseToken(w)
			return
		}
		if info := requestInfoFrom(r.Context()); info != nil {
			info.principalID = h.bot.PrincipalID
		}
		next.ServeHTTP(w, r.WithContext(withBot(r.Context())))
	})
}

// botKey is the context key of the bot's marker.
type botKey struct{}

// withBot marks a request as one that came with the bot's token. Only
// requireBot sets it, after the token matches.
func withBot(ctx context.Context) context.Context {
	return context.WithValue(ctx, botKey{}, true)
}

// isBot is whether the request came with the bot's token.
func isBot(ctx context.Context) bool {
	marked, _ := ctx.Value(botKey{}).(bool)
	return marked
}

// isBotToken is false for an empty token, and for every token when none is
// configured.
func (h *routes) isBotToken(token string) bool {
	if h.bot == nil || token == "" {
		return false
	}
	sum := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(sum[:], h.bot.SHA256[:]) == 1
}

// refuseBearer answers 401 for any bearer token, Connect's included, on a route
// that takes only a session. It runs before the session is read, so a request
// that also has a cookie is still refused.
func refuseBearer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := bearerToken(r); ok {
			refuseToken(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// refuseToken never says why, and never echoes the token.
func refuseToken(w http.ResponseWriter) {
	writeProblem(w, http.StatusUnauthorized, typeNoSession, "Auro doesn't accept this token here.")
}
