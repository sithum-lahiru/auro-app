//go:build acceptance

package llmroutes

import (
	"strings"
	"testing"
)

// Requirement: Coolify's compose file fails loudly.
//
// AURO-67 locked the scenarios whose text this change keeps. These are the one it
// adds, and the one its seven new values could break.
func TestCoolifysComposeFileFailsLoudly(t *testing.T) {
	t.Run("a missing gateway value", func(t *testing.T) {
		for _, name := range daeValueNames {
			run := compose(t, []string{name + "="},
				"--env-file", coolifyEnvExample, "-f", coolifyCompose, "config", "-q")
			if !run.failed {
				t.Errorf("want a non-zero exit with %s empty", name)
				continue
			}
			if !strings.Contains(run.stderr, name) {
				t.Errorf("want the error to name %s, got:\n%s", name, run.stderr)
			}
		}
	})

	t.Run("every value is documented", func(t *testing.T) {
		run := compose(t, nil, "--env-file", coolifyEnvExample, "-f", coolifyCompose, "config", "-q")
		if run.failed {
			t.Fatalf("want exit 0, got:\n%s", run.stderr)
		}
	})
}

// Requirement: The gateway on DAE has no public address and no real credentials.
func TestTheGatewayOnDAEHasNoPublicAddressAndNoRealCredentials(t *testing.T) {
	t.Run("no way in from outside", func(t *testing.T) {
		config := loadCompose(t, coolifyEnvExample, coolifyCompose)
		agw := config.service(t, "agentgateway")

		// The requirement's "the auro-agentgateway image at IMAGE_TAG": the registry's
		// image, renamed, so the same host and the same tag.
		registryImage := text(config.service(t, "registry")["image"])
		want := strings.Replace(registryImage, "/auro-registry:", "/auro-agentgateway:", 1)
		if want == registryImage {
			t.Fatalf("the registry's image is %q, not <host>/auro-registry:<tag>, so the gateway's can't be checked against it", registryImage)
		}
		if got := text(agw["image"]); got != want {
			t.Errorf("agentgateway's image is %q, want %q", got, want)
		}

		if got := text(agw["pull_policy"]); got != "always" {
			t.Errorf("agentgateway's pull_policy is %q, want always", got)
		}
		if got := text(agw["restart"]); got != "unless-stopped" {
			t.Errorf("agentgateway's restart is %q, want unless-stopped", got)
		}
		for _, key := range []string{"ports", "labels", "command"} {
			if !absent(agw[key]) {
				t.Errorf("agentgateway has %s %v, want none", key, agw[key])
			}
		}
		for name := range environment(agw) {
			if strings.HasPrefix(name, "SERVICE_FQDN_") || strings.HasPrefix(name, "SERVICE_URL_") {
				t.Errorf("agentgateway's environment has %s, which asks Coolify for a domain", name)
			}
		}
	})

	t.Run("only the gateway holds the credentials", func(t *testing.T) {
		config := loadCompose(t, coolifyEnvExample, coolifyCompose)
		config.service(t, "agentgateway") // fails the test if there's none
		for _, name := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "AZURE_CLIENT_SECRET", "SESSION_KEY"} {
			for service, definition := range config.Services {
				_, holds := environment(definition)[name]
				if holds != (service == "agentgateway") {
					t.Errorf("service %s: holds %s is %v, want %v", service, name, holds, service == "agentgateway")
				}
			}
		}
	})
}
