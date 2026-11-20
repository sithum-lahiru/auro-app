package api

import (
	"errors"
	"io"
	"net/http"

	"github.com/Type-B-Digital/auro/internal/auth"
)

// loginMaxAge is how long a person has to sign in at the issuer: ten minutes.
const loginMaxAge = 600

// failurePage is the one page every refused callback gets, whatever the reason, so
// it tells an attacker nothing. Its link home starts a fresh sign-in.
const failurePage = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Sign-in didn't work · Auro</title>
<h1>Sign-in didn't work</h1>
<p>Auro couldn't sign you in. <a href="/">Try again</a></p>
</html>
`

// loginCookie is named for the state's first 8 characters, so two tabs signing in
// at once keep a cookie each. Only a valid state, 43 characters, names one.
func (h *routes) loginCookie(state string) string { return h.prefix + "auro_login_" + state[:8] }

// cookie is one of the two cookies in design.md's table. maxAge 0 sets no Max-Age,
// so the session cookie lives as long as its row, and -1 clears the cookie.
func (h *routes) cookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   h.secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

// login sends the browser to the issuer, with the login cookie set.
func (h *routes) login(w http.ResponseWriter, r *http.Request) {
	private(w.Header())
	l, to, err := h.svc.Begin(r.Context(), r.URL.Query().Get("return_to"))
	if err != nil {
		// Begin fails only at discovery, whose error holds no secret.
		h.log.Warn("auth.refused", "reason", reason(err), "issuer", h.issuerURL, "err", err)
		http.Error(w, "Auro can't reach its sign-in service. Try again in a minute.", http.StatusServiceUnavailable)
		return
	}
	http.SetCookie(w, h.cookie(h.loginCookie(l.State), l.Value(), loginMaxAge))
	http.Redirect(w, r, to, http.StatusFound)
}

// callback finishes a sign-in. The login cookie is cleared whatever happens, so a
// callback can't be replayed.
func (h *routes) callback(w http.ResponseWriter, r *http.Request) {
	private(w.Header())
	q := r.URL.Query()
	state, code := q.Get("state"), q.Get("code")
	if q.Has("error") {
		code = "" // the issuer refused, whatever else it sent
	}
	var login string
	if auth.ValidState(state) {
		if c, err := r.Cookie(h.loginCookie(state)); err == nil {
			login = c.Value
			http.SetCookie(w, h.cookie(c.Name, "", -1))
		}
	}

	in, err := h.svc.Complete(r.Context(), login, state, code)
	if err != nil {
		// Only the reason: err can hold the token endpoint's reply.
		h.log.Warn("auth.refused", "reason", reason(err))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, failurePage)
		return
	}
	http.SetCookie(w, h.cookie(h.sessionCookie(), in.Cookie, 0))
	h.log.Info("auth.signed_in", "principal_id", in.PrincipalID)
	http.Redirect(w, r, in.ReturnTo, http.StatusFound)
}

// logout ends the session and sends the browser to the issuer to end its own.
func (h *routes) logout(w http.ResponseWriter, r *http.Request) {
	private(w.Header())
	c, err := r.Cookie(h.sessionCookie())
	if err != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	ended, err := h.svc.End(r.Context(), c.Value)
	if err != nil {
		// The row is still there, so the cookie stays and the person can try again.
		http.Error(w, "Auro couldn't sign you out. Try again in a minute.", http.StatusServiceUnavailable)
		return
	}
	http.SetCookie(w, h.cookie(c.Name, "", -1))
	h.log.Info("auth.signed_out", "id_token_hint", ended.IDTokenHint, "logout_hint", ended.LogoutHint)
	http.Redirect(w, r, ended.URL, http.StatusSeeOther)
}

// reason is a refusal's reason, from design.md's fixed list. Begin and Complete
// fail only with an *auth.Refusal.
func reason(err error) string {
	if r, ok := errors.AsType[*auth.Refusal](err); ok {
		return r.Reason
	}
	return "unknown"
}
