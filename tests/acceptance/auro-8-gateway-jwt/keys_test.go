//go:build acceptance

package gatewayjwt

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

var b64 = base64.RawURLEncoding

// signing is how a test token is signed.
type signing int

const (
	signedInSet      signing = iota // RS256, with the key the key server publishes
	signedOutsideSet                // RS256, with a key it never published, under the published kid
	unsigned                        // alg none, and no signature
)

// noClaimType, as a claim's value, takes the claim out of a token.
type noClaimType struct{}

var noClaim = noClaimType{}

// keyServer is design.md's key server: an issuer of the test's own, apart from the
// stub upstream. It serves its key set where a container reaches this process, and
// signs the test's tokens.
type keyServer struct {
	issuer  string
	jwksURL string
	kid     string
	key     *rsa.PrivateKey
	other   *rsa.PrivateKey
}

func newKeyServer(t *testing.T) *keyServer {
	t.Helper()
	ln := hostListener(t)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("read the key server's port: %v", err)
	}
	k := &keyServer{
		issuer: "http://host.docker.internal:" + port + "/realms/auro",
		kid:    "northwind-" + randomHex(4),
		key:    newRSAKey(t),
		other:  newRSAKey(t),
	}
	k.jwksURL = k.issuer + "/protocol/openid-connect/certs"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /realms/auro/protocol/openid-connect/certs", k.serveKeys)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return k
}

func (k *keyServer) serveKeys(w http.ResponseWriter, _ *http.Request) {
	pub := k.key.PublicKey
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": k.kid,
		"n":   b64.EncodeToString(pub.N.Bytes()),
		"e":   b64.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// claims are design.md's valid token's: the key server's issuer, the audience,
// azp intake-agent, sub subject-canary-91c2, and an exp an hour ahead. changes are
// laid over them, and noClaim takes one out.
func (k *keyServer) claims(changes map[string]any) map[string]any {
	now := time.Now()
	c := map[string]any{
		"iss": k.issuer,
		"aud": gatewayAudience,
		"azp": intakeAgent,
		"sub": subjectCanary,
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
	}
	for name, value := range changes {
		if _, gone := value.(noClaimType); gone {
			delete(c, name)
			continue
		}
		c[name] = value
	}
	return c
}

// valid is a valid token.
func (k *keyServer) valid() string { return k.token(nil) }

// token is a valid token with changes, signed with the key in the set.
func (k *keyServer) token(changes map[string]any) string {
	return k.sign(k.claims(changes), signedInSet)
}

func (k *keyServer) sign(claims map[string]any, how signing) string {
	header := map[string]any{"typ": "JWT", "alg": "RS256", "kid": k.kid}
	if how == unsigned {
		header = map[string]any{"typ": "JWT", "alg": "none"}
	}
	input := segment(header) + "." + segment(claims)
	switch how {
	case signedInSet:
		return input + "." + b64.EncodeToString(rsaSign(k.key, input))
	case signedOutsideSet:
		return input + "." + b64.EncodeToString(rsaSign(k.other, input))
	default:
		return input + "."
	}
}

// badToken is a token a scenario sends, and what it is.
type badToken struct{ what, token string }

// badTokens are "a bad token"'s six, each a valid token with one thing changed but
// the first.
func (k *keyServer) badTokens() []badToken {
	expired := time.Now().Add(-5 * time.Minute)
	return []badToken{
		{"a malformed token", "abc.def.ghi"},
		{"a token whose exp passed five minutes ago", k.token(map[string]any{
			"iat": expired.Add(-time.Hour).Unix(),
			"exp": expired.Unix(),
		})},
		{"a token with alg none and no signature", k.sign(k.claims(nil), unsigned)},
		{"a token signed by a key outside the set", k.sign(k.claims(nil), signedOutsideSet)},
		{"a token whose iss is another issuer's", k.token(map[string]any{"iss": "https://other.example/realms/auro"})},
		{"a token whose aud is account", k.token(map[string]any{"aud": "account"})},
	}
}

// jwtClaims are a token's payload, decoded without checking its signature.
func jwtClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("the token has %d parts, want three", len(parts))
	}
	data, err := b64.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		t.Fatalf("the token's payload isn't base64url: %v", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(data, &claims); err != nil {
		t.Fatalf("the token's payload isn't a JSON object: %v", err)
	}
	return claims
}

func segment(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b64.EncodeToString(data)
}

func rsaSign(key *rsa.PrivateKey, input string) []byte {
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	return sig
}

func newRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate an RSA key: %v", err)
	}
	return key
}

// hostListener listens where a container reaches this process as
// host.docker.internal, mapped to host-gateway. On Linux that is the default
// bridge's gateway address, which is one of this host's own, so only containers
// reach it. Docker Desktop instead forwards host.docker.internal to this machine's
// loopback, and the bridge's address isn't local there, so that listen fails and
// loopback is used.
func hostListener(t *testing.T) net.Listener {
	t.Helper()
	bridge := docker(t, "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{.Gateway}} {{end}}")
	if !bridge.failed {
		for _, addr := range strings.Fields(bridge.stdout) {
			if ip := net.ParseIP(addr); ip == nil || ip.To4() == nil {
				continue
			}
			if ln, err := net.Listen("tcp", net.JoinHostPort(addr, "0")); err == nil {
				return ln
			}
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen where containers reach this process: %v", err)
	}
	return ln
}
