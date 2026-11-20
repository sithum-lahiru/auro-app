// Package identity reads the issuer file, signs people in with an OIDC issuer, and
// maps the issuer's claims onto Auro's (ADR-012, ADR-015). It is the only reader of
// sub, oid and roles. It is a client of the identity provider, so it is one of the
// named exceptions to the net/http rule (ADR-028).
package identity

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"

	"go.yaml.in/yaml/v3"
)

// Credential kinds. A secret is read from env. An assertion is the federated
// credential ADR-013 names: a token from source, sent in place of a secret, where
// env holds what the source needs, such as an identity's client ID.
const (
	kindSecret    = "secret"
	kindAssertion = "assertion"
)

// Config is the issuer file that AURO_ISSUERS_FILE names. Load parses it, and Check
// reads the env it names. LoginIssuer works only after Check.
type Config struct {
	login   string
	issuers map[string]issuerConfig
	checked bool
}

type file struct {
	Login   string                  `yaml:"login"`
	Issuers map[string]issuerConfig `yaml:"issuers"`
}

type issuerConfig struct {
	URL        string     `yaml:"url"`
	ClientID   string     `yaml:"client_id"`
	Scopes     []string   `yaml:"scopes"`
	Credential credential `yaml:"credential"`
	Claims     claimNames `yaml:"claims"`
	// IDTokenHint asks for the ID token to be stored and sent as id_token_hint at
	// sign-out. Leave it off for an issuer that skips its prompt without one.
	IDTokenHint bool `yaml:"id_token_hint"`

	// Set by Check.
	url       string
	clientID  string
	secret    string
	assertion AssertionSource
}

type credential struct {
	Kind   string `yaml:"kind"`
	Source string `yaml:"source"`
	Env    string `yaml:"env"`
}

// claimNames are an issuer's names for Auro's claims. Only subject is required; a
// claim with no name is never read.
type claimNames struct {
	Subject    string `yaml:"subject"`
	Name       string `yaml:"name"`
	Roles      string `yaml:"roles"`
	Groups     string `yaml:"groups"`
	LogoutHint string `yaml:"logout_hint"`
}

// Load parses the issuer file strictly, so an unknown field is an error that names
// it. It reads no env, so a file can be checked anywhere.
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("issuer file: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	var f file
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return Config{}, fmt.Errorf("issuer file %s is empty", path)
		}
		return Config{}, fmt.Errorf("issuer file %s: %w", path, err)
	}
	if err := f.validate(); err != nil {
		return Config{}, fmt.Errorf("issuer file %s: %w", path, err)
	}
	return Config{login: f.Login, issuers: f.Issuers}, nil
}

func (f file) validate() error {
	if f.Login == "" {
		return errors.New("login is required")
	}
	if _, ok := f.Issuers[f.Login]; !ok {
		return fmt.Errorf("login names %q, which is not under issuers", f.Login)
	}
	for _, name := range slices.Sorted(maps.Keys(f.Issuers)) {
		if err := f.Issuers[name].validate(); err != nil {
			return fmt.Errorf("issuers.%s.%w", name, err)
		}
	}
	return nil
}

func (c issuerConfig) validate() error {
	switch {
	case c.URL == "":
		return errors.New("url is required")
	case c.ClientID == "":
		return errors.New("client_id is required")
	case !slices.Contains(c.Scopes, "openid"):
		return errors.New("scopes must include openid, or the issuer sends no ID token")
	case c.Claims.Subject == "":
		return errors.New("claims.subject is required")
	}
	switch c.Credential.Kind {
	case kindSecret:
		if c.Credential.Env == "" {
			return errors.New("credential.env is required for kind secret")
		}
		if c.Credential.Source != "" {
			return errors.New("credential.source is only for kind assertion")
		}
	case kindAssertion:
		if c.Credential.Source == "" {
			return errors.New("credential.source is required for kind assertion")
		}
		if c.Credential.Env == "" {
			return errors.New("credential.env is required for kind assertion")
		}
	default:
		return fmt.Errorf("credential.kind %q is not a credential kind; use secret or assertion", c.Credential.Kind)
	}
	return nil
}

// Check reads the env the file names, through getenv. It expands ${NAME} in each
// url and client_id, refuses plain HTTP away from this machine, reads each
// secret, and refuses an assertion whose source isn't in sources. Only the login
// issuer's source is built, so only its env must be set. Every error names the
// variable or field, and never a value.
func (c *Config) Check(getenv func(string) string, sources Sources) error {
	for _, name := range slices.Sorted(maps.Keys(c.issuers)) {
		iss := c.issuers[name]
		u, err := expand(iss.URL, getenv)
		if err != nil {
			return fmt.Errorf("issuers.%s.url: %w", name, err)
		}
		if err := checkURL(u); err != nil {
			return fmt.Errorf("issuers.%s.url %s: %w", name, u, err)
		}
		iss.url = u
		if iss.clientID, err = expand(iss.ClientID, getenv); err != nil {
			return fmt.Errorf("issuers.%s.client_id: %w", name, err)
		}
		switch iss.Credential.Kind {
		case kindSecret:
			iss.secret = getenv(iss.Credential.Env)
			if iss.secret == "" {
				return fmt.Errorf("issuers.%s.credential: %s is unset or empty", name, iss.Credential.Env)
			}
		case kindAssertion:
			newSource, ok := sources[iss.Credential.Source]
			if !ok {
				return fmt.Errorf("issuers.%s.credential.source: this binary has no assertion source %q", name, iss.Credential.Source)
			}
			if name == c.login {
				env := getenv(iss.Credential.Env)
				if env == "" {
					return fmt.Errorf("issuers.%s.credential: %s is unset or empty", name, iss.Credential.Env)
				}
				iss.assertion = newSource(env)
			}
		}
		c.issuers[name] = iss
	}
	c.checked = true
	return nil
}

// LoginIssuer is the issuer people sign in with. redirectURL is the console's
// origin plus /auth/callback. It makes no network call.
func (c *Config) LoginIssuer(redirectURL string) (*Issuer, error) {
	if !c.checked {
		return nil, errors.New("identity: LoginIssuer needs a successful Check first")
	}
	return newIssuer(c.issuers[c.login], redirectURL), nil
}

var envName = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expand replaces each ${NAME} with its value. An unset or empty NAME is an error,
// because a half-built issuer URL would only fail later, at someone's sign-in.
func expand(s string, getenv func(string) string) (string, error) {
	var missing string
	out := envName.ReplaceAllStringFunc(s, func(m string) string {
		name := envName.FindStringSubmatch(m)[1]
		v := getenv(name)
		if v == "" && missing == "" {
			missing = name
		}
		return v
	})
	if missing != "" {
		return "", fmt.Errorf("${%s} is unset or empty", missing)
	}
	return out, nil
}

// checkURL allows https, and plain http only on this machine. Discovery, signing
// keys and tokens all travel on an issuer's URL, so plain HTTP across a network
// would let anyone on the path swap the keys.
func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("is not an absolute URL")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if h := u.Hostname(); h == "127.0.0.1" || h == "localhost" {
			return nil
		}
		return errors.New("plain http:// is allowed only on 127.0.0.1 or localhost")
	}
	return errors.New("must be https://")
}
