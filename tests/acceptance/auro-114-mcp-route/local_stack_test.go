//go:build acceptance

package mcproute

import (
	"net/url"
	"path/filepath"
	"slices"
	"testing"
)

// authorizerDockerfile is the Dockerfile "the services" wants the local stack's
// authorizer service to build, relative to the repository root.
const authorizerDockerfile = "cmd/authorizer/Dockerfile"

// Requirement: The Authorizer runs in the local stack.
//
// This is specs/gateway-decisions/spec.md's requirement, which AURO-114 modifies
// from AURO-8's: on a laptop the gateway publishes its MCP port, 4002, beside its
// model port, 4000. What "the services" wants of the authorizer service is AURO-8's,
// unchanged, read the way AURO-8's locked test reads it. The gateway's two ports are
// also "Only the model and MCP ports are published on a laptop"'s "a laptop's
// ports", and this scenario wants them again because its wording names them.
func TestTheAuthorizerRunsInTheLocalStack(t *testing.T) {
	t.Run("the services", func(t *testing.T) {
		services := loadCompose(t, laptopEnvExample, laptopCompose)
		authorizer := services.service(t, "authorizer")
		repo, err := root()
		if err != nil {
			t.Fatalf("find the repository root: %v", err)
		}

		// Built from the checkout: compose config prints the context as an absolute
		// path, and the Dockerfile relative to it or absolute.
		if buildContext := text(dig(authorizer, "build", "context")); !samePlace(buildContext, repo) {
			t.Errorf("authorizer builds from %q, want the repo root, %s", buildContext, repo)
		}
		dockerfile := text(dig(authorizer, "build", "dockerfile"))
		relative := dockerfile != "" && !filepath.IsAbs(dockerfile) && filepath.ToSlash(filepath.Clean(dockerfile)) == authorizerDockerfile
		if !relative && !samePlace(dockerfile, filepath.Join(repo, filepath.FromSlash(authorizerDockerfile))) {
			t.Errorf("authorizer builds %q, want %s", dockerfile, authorizerDockerfile)
		}
		if policy := authorizer["pull_policy"]; policy != "build" {
			t.Errorf("authorizer's pull_policy is %v, want build", policy)
		}

		// On the compose network only: nothing published, and no network of the
		// host's or another container's.
		if !absent(authorizer["ports"]) {
			t.Errorf("authorizer publishes %v, want no ports", authorizer["ports"])
		}
		if mode := authorizer["network_mode"]; !absent(mode) {
			t.Errorf("authorizer's network_mode is %v, want the compose network only", mode)
		}

		if test := stringList(dig(authorizer, "healthcheck", "test")); !slices.Equal(test, []string{"CMD", "/authorizer", "-healthcheck"}) {
			t.Errorf("authorizer's healthcheck runs %q, want /authorizer -healthcheck", test)
		}

		// The URL holds the example's password, so only its user and host are printed.
		raw, set := environment(authorizer)["DATABASE_URL"]
		if u, err := url.Parse(raw); !set || err != nil {
			t.Error("authorizer has no DATABASE_URL that parses as a URL")
		} else {
			if user := u.User.Username(); user != "auro_authorizer_login" {
				t.Errorf("authorizer's DATABASE_URL is for user %q, want auro_authorizer_login", user)
			}
			if host := u.Hostname(); host != "postgres" {
				t.Errorf("authorizer's DATABASE_URL is at host %q, want postgres", host)
			}
		}

		if condition := dig(authorizer, "depends_on", "postgres", "condition"); condition != "service_healthy" {
			t.Errorf("authorizer waits for postgres with condition %v, want service_healthy", condition)
		}

		gateway := services.service(t, "agentgateway")
		var published []string
		for _, port := range list(gateway["ports"]) {
			published = append(published, portMapping(port))
		}
		slices.Sort(published)
		if want := []string{"127.0.0.1:4000->4000", "127.0.0.1:4002->4002"}; !slices.Equal(published, want) {
			t.Errorf("agentgateway publishes %q, want exactly %q", published, want)
		}
	})
}

// samePlace reports whether two absolute paths name the same place, past symlinks.
// A copy of AURO-8's samePath, under a name of its own.
func samePlace(a, b string) bool {
	if a == "" || b == "" || !filepath.IsAbs(a) || !filepath.IsAbs(b) {
		return false
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}
