//go:build acceptance

package gatewayjwt

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"testing"
)

// Requirement: The Authorizer runs in the local stack.
func TestTheAuthorizerRunsInTheLocalStack(t *testing.T) {
	t.Run("the services", func(t *testing.T) {
		services := loadCompose(t, laptopEnvExample, laptopCompose)
		authorizer := services.service(t, "authorizer")
		repo := repoRoot(t)

		if buildContext := text(dig(authorizer, "build", "context")); !samePath(buildContext, repo) {
			t.Errorf("authorizer builds from %q, want the repo root", buildContext)
		}
		dockerfile := text(dig(authorizer, "build", "dockerfile"))
		if dockerfile != authorizerDockerfile && !samePath(dockerfile, filepath.Join(repo, filepath.FromSlash(authorizerDockerfile))) {
			t.Errorf("authorizer builds %q, want %s", dockerfile, authorizerDockerfile)
		}
		if policy := authorizer["pull_policy"]; policy != "build" {
			t.Errorf("authorizer's pull_policy is %v, want build", policy)
		}
		if !unset(authorizer["ports"]) {
			t.Errorf("authorizer publishes %v, want no ports", authorizer["ports"])
		}
		if mode := authorizer["network_mode"]; !unset(mode) {
			t.Errorf("authorizer's network_mode is %v, want the compose network only", mode)
		}
		if test := stringList(dig(authorizer, "healthcheck", "test")); !slices.Equal(test, []string{"CMD", "/authorizer", "-healthcheck"}) {
			t.Errorf("authorizer's healthcheck runs %q, want /authorizer -healthcheck", test)
		}
		// The URL holds the example's password, so only its parts are printed.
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

		wantOnlyTheModelPort(t, services.service(t, "agentgateway"))
	})
}

// wantOnlyTheModelPort wants agentgateway's ports to be exactly 127.0.0.1:4000 to
// 4000.
func wantOnlyTheModelPort(t *testing.T, service map[string]any) {
	t.Helper()
	ports := list(service["ports"])
	if len(ports) != 1 {
		t.Errorf("agentgateway publishes %d ports, want one, 127.0.0.1:4000 to 4000: %v", len(ports), service["ports"])
		return
	}
	// Compose prints the long form. The short one is read too, in case it doesn't.
	switch port := ports[0].(type) {
	case string:
		if port != "127.0.0.1:4000:4000" {
			t.Errorf("agentgateway publishes %q, want 127.0.0.1:4000 to 4000", port)
		}
	default:
		hostIP := text(dig(port, "host_ip"))
		published := fmt.Sprint(dig(port, "published"))
		target := fmt.Sprint(dig(port, "target"))
		if hostIP != "127.0.0.1" || published != "4000" || target != "4000" {
			t.Errorf("agentgateway publishes %s:%s to %s, want 127.0.0.1:4000 to 4000", hostIP, published, target)
		}
	}
}

// samePath reports whether two absolute paths name the same place, past symlinks.
func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}
