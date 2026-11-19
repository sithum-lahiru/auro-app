//go:build acceptance

package uatgateway

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// teamsBotValues are the bot's five values, which "the bot's values are optional"
// empties together.
var teamsBotValues = []string{
	"TEAMS_BOT_CLIENT_ID",
	"TEAMS_BOT_CLIENT_SECRET",
	"AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256",
	"AURO_INTERNAL_API_URL",
	"AURO_TEAMS_BOT_TOKEN",
}

// teamsBotFiles are the two Coolify files with their env examples, which both of
// the bot's scenarios run on.
var teamsBotFiles = []struct{ env, file string }{{daeEnv, daeCompose}, {uatEnv, uatCompose}}

// deploy-flow: Coolify's compose file fails loudly, the two scenarios AURO-29 added
// to it. TestCoolifysComposeFileFailsLoudly locks the requirement's other ten, so
// task 0.8 locks these in a Test of their own, because AURO-29's suite stops running
// once it's archived. "the bot's service" also covers teams-bot in each file's
// service list, and its pull on every deploy, which the locked "every named service
// pulls on every deploy" was written before.
func TestCoolifysComposeFileFailsLoudlyWithTheBot(t *testing.T) {
	t.Run("the bot's service", func(t *testing.T) {
		for _, c := range teamsBotFiles {
			t.Run(filepath.Base(c.file), func(t *testing.T) {
				config := loadCompose(t, c.env, c.file)
				bot := config.service(t, "teams-bot")

				// The auro-teams-bot image, read as this suite reads agentgateway's:
				// the registry's image, renamed, so the same host and the same
				// IMAGE_TAG.
				registryImage := text(config.service(t, "registry")["image"])
				want := strings.Replace(registryImage, "/auro-registry:", "/auro-teams-bot:", 1)
				if want == registryImage {
					t.Fatalf("the registry's image is %q, not <host>/auro-registry:<tag>, so the bot's can't be checked against it", registryImage)
				}
				if got := text(bot["image"]); got != want {
					t.Errorf("teams-bot's image is %q, want %q", got, want)
				}

				if got := text(bot["pull_policy"]); got != "always" {
					t.Errorf("teams-bot's pull_policy is %q, want always", got)
				}
				if got := text(bot["restart"]); got != "unless-stopped" {
					t.Errorf("teams-bot's restart is %q, want unless-stopped", got)
				}
				if !absent(bot["ports"]) {
					t.Errorf("teams-bot has ports %v, want none", bot["ports"])
				}

				// 3978 for the proxy and 8080 for the registry, and no other.
				var exposed []string
				for _, port := range stringList(bot["expose"]) {
					port, _, _ = strings.Cut(port, "/")
					exposed = append(exposed, port)
				}
				slices.Sort(exposed)
				if !slices.Equal(exposed, []string{"3978", "8080"}) {
					t.Errorf("teams-bot exposes %q, want exactly 3978 and 8080", exposed)
				}

				if dig(bot, "healthcheck", "disable") == true {
					t.Error("teams-bot's healthcheck is disabled")
				}
				if got := commandLine(dig(bot, "healthcheck", "test")); !strings.Contains(got, "/healthz") {
					t.Errorf("teams-bot's healthcheck runs %q, want a call to /healthz", got)
				}

				for _, name := range slices.Sorted(maps.Keys(config.Services)) {
					_, holds := environment(config.Services[name])["TEAMS_BOT_CLIENT_SECRET"]
					if holds != (name == "teams-bot") {
						t.Errorf("service %s: carries TEAMS_BOT_CLIENT_SECRET is %v, want %v", name, holds, name == "teams-bot")
					}
				}
			})
		}
	})

	t.Run("the bot's values are optional", func(t *testing.T) {
		// A value in the environment overrides the env file's, so this empties the
		// bot's five and leaves the others as the example documents them.
		empty := make([]string, 0, len(teamsBotValues))
		for _, name := range teamsBotValues {
			empty = append(empty, name+"=")
		}
		for _, c := range teamsBotFiles {
			t.Run(filepath.Base(c.file), func(t *testing.T) {
				r := compose(t, empty, "--env-file", c.env, "-f", c.file, "config", "-q")
				if r.failed() {
					t.Fatalf("%s with the bot's five values empty: want exit 0, got:\n%s", c.file, r.output())
				}

				// Not the scenario's THEN, a guard on it: exit 0 says nothing about
				// the bot's values if the file runs no bot.
				services := compose(t, empty, "--env-file", c.env, "-f", c.file, "config", "--services")
				if services.failed() {
					t.Fatalf("%s with the bot's five values empty: config --services failed:\n%s", c.file, services.output())
				}
				if !slices.Contains(strings.Fields(services.stdout), "teams-bot") {
					t.Errorf("%s runs no teams-bot service, so its values' being optional proves nothing; it runs:\n%s", c.file, services.stdout)
				}
			})
		}
	})
}
