//go:build acceptance

package llmroutes

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// warning is what the gateway logs when it starts with no SESSION_KEY.
const warning = "no session key configured"

// Requirement: MCP session IDs are encrypted.
func TestMCPSessionIDsAreEncrypted(t *testing.T) {
	t.Run("a key is configured", func(t *testing.T) {
		for _, file := range configFiles {
			t.Run(filepath.Base(file), func(t *testing.T) {
				if logs := startedLogs(t, exampleLaunch(t, file)); strings.Contains(logs, warning) {
					t.Errorf("with %s and its env example's values, the log holds %q:\n%s", file, warning, tail(logs))
				}
			})
		}

		t.Run("without SESSION_KEY", func(t *testing.T) {
			env := daeValues(t)
			delete(env, "SESSION_KEY")
			logs := startedLogs(t, launch{image: pinnedImage(t), config: readRepoFile(t, shippedConfig), env: env})
			if !strings.Contains(logs, warning) {
				t.Errorf("with SESSION_KEY left out, the log doesn't hold %q:\n%s", warning, tail(logs))
			}
		})
	})
}

// startedLogs starts a gateway, waits until it serves, and returns its log.
func startedLogs(t *testing.T, l launch) string {
	t.Helper()
	g := create(t, l)
	g.start(t)
	time.Sleep(time.Second) // the warning is written as the gateway starts
	return g.logs()
}
