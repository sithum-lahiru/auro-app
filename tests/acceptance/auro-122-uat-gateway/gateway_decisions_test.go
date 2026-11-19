//go:build acceptance

package uatgateway

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// gateway-decisions: UAT runs the gateway with Entra and its managed identity.
//
// "a call on UAT" and "a person on UAT" are walkthroughs on UAT after the final PR
// (tasks 5.2 and 5.4), so only "UAT's gateway holds no secret" is here.
func TestUATRunsTheGatewayWithEntraAndItsManagedIdentity(t *testing.T) {
	t.Run("UAT's gateway holds no secret", func(t *testing.T) {
		config := loadCompose(t, uatEnv, uatCompose)
		agw := config.service(t, "agentgateway")

		// The auro-agentgateway image, as DAE's gateway runs it (AURO-7): the
		// registry's image, renamed, so the same host and the same IMAGE_TAG.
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
		if !absent(agw["ports"]) {
			t.Errorf("agentgateway has ports %v, want none", agw["ports"])
		}
		exposed := stringList(agw["expose"])
		slices.Sort(exposed)
		if !slices.Equal(exposed, []string{"4000", "4002"}) {
			t.Errorf("agentgateway exposes %q, want exactly 4000 and 4002", exposed)
		}

		env := environment(agw)
		for _, name := range []string{"AZURE_CLIENT_ID", "AZURE_OPENAI_RESOURCE"} {
			wantEnv(t, uatCompose+"'s agentgateway", env, name, exampleValue(t, uatEnv, name))
		}
		for _, name := range slices.Sorted(maps.Keys(env)) {
			if strings.HasSuffix(name, "_SECRET") {
				t.Errorf("agentgateway's environment has %s, so the Azure chain would sign in as a service principal, not the managed identity", name)
			}
		}
	})
}
