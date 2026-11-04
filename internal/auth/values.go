package auth

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// tokenBytes is the size of every random value: the session cookie, state, nonce
// and PKCE verifier. Each is 43 characters of base64url without padding.
const tokenBytes = 32

// maxReturnTo keeps the login cookie under the browser's 4 KB limit.
const maxReturnTo = 2048

var b64 = base64.RawURLEncoding

func newToken() string {
	b := make([]byte, tokenBytes)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error; it crashes instead.
	return b64.EncodeToString(b)
}

func validToken(s string) bool {
	if len(s) != b64.EncodedLen(tokenBytes) {
		return false
	}
	_, err := b64.DecodeString(s)
	return err == nil
}

// ValidState reports whether s has the shape of a state Begin makes, so the
// callback can refuse anything else before it looks for a login cookie.
func ValidState(s string) bool { return validToken(s) }

// sessionID is what auth.session.id holds for a session cookie: the sha256 of its
// value, so a database read yields no usable cookie.
func sessionID(cookie string) []byte {
	sum := sha256.Sum256([]byte(cookie))
	return sum[:]
}

// Login is one sign-in in progress, kept in the login cookie until the callback.
// It isn't signed or encrypted: its values are single-use and bound to that
// browser, and the callback checks ReturnTo again.
type Login struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	ReturnTo string `json:"return_to"`
}

// Value is the login cookie's value: the Login as JSON, in base64url without
// padding.
func (l Login) Value() string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // so each & in a return target stays one byte
	_ = enc.Encode(l)        // four strings always encode
	return b64.EncodeToString(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
}

func decodeLogin(value string) (Login, error) {
	if value == "" {
		return Login{}, errors.New("no login cookie matches the state")
	}
	data, err := b64.DecodeString(value)
	if err != nil {
		return Login{}, fmt.Errorf("the login cookie isn't base64url: %w", err)
	}
	var l Login
	if err := json.Unmarshal(data, &l); err != nil {
		return Login{}, fmt.Errorf("the login cookie isn't a login: %w", err)
	}
	return l, nil
}

// SafeReturnTo is target if the browser can safely be sent there after sign-in,
// and "/" otherwise. target must be a path on this site, as a browser sends it:
// printable ASCII with no quote or backslash, at most 2,048 bytes, starting with
// exactly one slash once decoded, and not under /auth/.
func SafeReturnTo(target string) string {
	if len(target) > maxReturnTo || !requestTarget(target) {
		return "/"
	}
	// Decoded, %09, %2F and %5C become a tab, a slash and a backslash, which a
	// browser drops or reads as a slash.
	rawPath, _, _ := strings.Cut(target, "?")
	p, err := url.PathUnescape(rawPath)
	if err != nil || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, `/\`) {
		return "/"
	}
	if strings.ContainsFunc(p, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "/"
	}
	if clean := path.Clean(p); clean == "/auth" || strings.HasPrefix(clean, "/auth/") {
		return "/"
	}
	return target
}

// requestTarget reports whether s is made of the bytes a browser leaves raw in a
// request target. Anything else arrives percent-encoded.
func requestTarget(s string) bool {
	for i := range len(s) {
		if c := s[i]; c <= ' ' || c > '~' || c == '"' || c == '\\' {
			return false
		}
	}
	return s != ""
}
