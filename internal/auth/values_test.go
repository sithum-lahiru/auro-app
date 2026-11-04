package auth

import (
	"strings"
	"testing"
)

func TestSafeReturnTo(t *testing.T) {
	long := "/decisions?q=" + strings.Repeat("a", maxReturnTo-len("/decisions?q="))
	for _, target := range []string{
		"/",
		"/decisions?status=denied&page=2",
		"/decisions/0193f0a2?tab=evidence#top",
		"/search?q=caf%C3%A9%20au%20lait",
		"/Auth/login",
		long,
	} {
		if got := SafeReturnTo(target); got != target {
			t.Errorf("SafeReturnTo(%.60q) = %q, want it kept", target, got)
		}
	}
	for _, target := range []string{
		"",
		"decisions",
		"https://evil.example",
		"//evil.example",
		`/\evil.example`,
		"/%09/evil.example",
		"/%2F%2Fevil.example",
		"/%5Cevil.example",
		"/%2fevil.example",
		"/decisions\r\nLocation: https://evil.example",
		"/decisions\nX-Northwind: injected",
		"/decisions%0d%0aX-Northwind:%20injected",
		"/decisions?q=\"quoted\"",
		"/décisions",
		"javascript:alert(1)",
		"/auth",
		"/auth/",
		"/auth/login",
		"/auth/callback?state=northwind&code=northwind",
		"/decisions/../auth/logout",
		"/%2e%2e/auth/login",
		"/%zz",
		long + "a",
	} {
		if got := SafeReturnTo(target); got != "/" {
			t.Errorf("SafeReturnTo(%.60q) = %q, want /", target, got)
		}
	}
}

func TestTokens(t *testing.T) {
	a, b := newToken(), newToken()
	if len(a) != 43 || !validToken(a) || !ValidState(a) {
		t.Fatalf("newToken() = %q, want 43 base64url characters that validToken accepts", a)
	}
	if a == b {
		t.Fatal("two tokens are the same")
	}
	for _, s := range []string{"", a[:42], a + "A", strings.Repeat("+", 43), strings.Repeat("=", 43), a[:42] + "."} {
		if validToken(s) {
			t.Errorf("validToken(%q) = true", s)
		}
	}
	if got := sessionID(a); len(got) != 32 {
		t.Errorf("sessionID is %d bytes, want 32", len(got))
	}
}

func TestLoginValue(t *testing.T) {
	l := Login{State: newToken(), Nonce: newToken(), Verifier: newToken(), ReturnTo: "/decisions?status=denied&page=2"}
	v := l.Value()
	if strings.ContainsAny(v, "=+/") {
		t.Errorf("the login cookie value %q isn't base64url without padding", v)
	}
	got, err := decodeLogin(v)
	if err != nil || got != l {
		t.Fatalf("decodeLogin(Value()) = %+v, %v, want %+v", got, err, l)
	}
	// The longest return target still leaves room under the browser's 4 KB limit
	// for the name and attributes.
	l.ReturnTo = "/" + strings.Repeat("&", maxReturnTo-1)
	if n := len(l.Value()); n > 3000 {
		t.Errorf("a %d-byte return target makes a %d-byte cookie value", maxReturnTo, n)
	}
	for _, bad := range []string{"", "not base64!", b64.EncodeToString([]byte("[]"))} {
		if _, err := decodeLogin(bad); err == nil {
			t.Errorf("decodeLogin(%q) succeeded", bad)
		}
	}
}
