//go:build acceptance

package llmroutes

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// pinRef is an image as name:tag@sha256:digest.
var pinRef = regexp.MustCompile(`^([^\s@]+):([^\s:@/]+)@sha256:[0-9a-f]{64}$`)

// Requirement: The gateway runs one pinned release, from files in git.
func TestTheGatewayRunsOnePinnedReleaseFromFilesInGit(t *testing.T) {
	t.Run("one pin", func(t *testing.T) {
		pinned := composeImage(t)
		match := pinRef.FindStringSubmatch(pinned)
		if match == nil {
			t.Fatalf("%s names agentgateway's image %q, want tag@sha256:digest", laptopCompose, pinned)
		}
		if from := dockerfileFrom(t); from != pinned {
			t.Errorf("%s is FROM %q, and %s names %q, want the same image", gatewayDockerfile, from, laptopCompose, pinned)
		}
		tag := match[2]
		for _, file := range configFiles {
			if comment := schemaComment(t, file); !namesTag(comment, tag) {
				t.Errorf("%s's schema comment %q doesn't name %s", file, comment, tag)
			}
		}
	})

	// Not a scenario: design.md's stop and amend. The checks of 10 Nov ran v1.7.0,
	// and AURO-25 vendors ext_mcp.proto at that release.
	t.Run("the pin is v1.7.0", func(t *testing.T) {
		pinned := composeImage(t)
		if match := pinRef.FindStringSubmatch(pinned); match == nil || strings.TrimPrefix(match[2], "v") != "1.7.0" {
			t.Errorf("%s pins agentgateway as %q, want v1.7.0", laptopCompose, pinned)
		}
	})

	t.Run("storage is read-only", func(t *testing.T) {
		for _, file := range configFiles {
			if mode := dig(parseYAML(t, file), "config", "storage", "mode"); mode != "readOnly" {
				t.Errorf("%s sets config.storage.mode %v, want readOnly", file, mode)
			}
		}
	})

	t.Run("both files load", func(t *testing.T) {
		for _, file := range configFiles {
			t.Run(filepath.Base(file), func(t *testing.T) {
				// start fails the test unless GET /v1/models answers 200 within 30 s.
				create(t, exampleLaunch(t, file)).start(t)
			})
		}
	})

	t.Run("a missing value stops the start", func(t *testing.T) {
		env := daeValues(t)
		delete(env, "AZURE_OPENAI_RESOURCE")
		g := create(t, launch{image: pinnedImage(t), config: readRepoFile(t, shippedConfig), env: env})
		if code := g.startToExit(t); code == 0 {
			t.Errorf("the gateway exited 0 without AZURE_OPENAI_RESOURCE, want non-zero")
		}
		if logs := g.logs(); !strings.Contains(logs, "AZURE_OPENAI_RESOURCE") {
			t.Errorf("the gateway's log doesn't name AZURE_OPENAI_RESOURCE:\n%s", tail(logs))
		}
	})

	t.Run("the image runs the shipped file", func(t *testing.T) {
		// No config is copied in and no command is given: the image's own CMD runs.
		g := create(t, launch{image: buildGatewayImage(t), env: daeValues(t)})
		g.start(t) // fails the test unless GET /v1/models answers 200 within 30 s

		copied := filepath.Join(t.TempDir(), "config.yaml")
		mustDocker(t, "cp", g.id+":/config.yaml", copied)
		got, err := os.ReadFile(copied)
		if err != nil {
			t.Fatalf("read the /config.yaml copied out of the image: %v", err)
		}
		if !bytes.Equal(got, readRepoFile(t, shippedConfig)) {
			t.Errorf("/config.yaml in the image isn't byte for byte %s", shippedConfig)
		}
	})
}

// dockerfileFrom is the image on the Dockerfile's one FROM line, past any flags.
func dockerfileFrom(t *testing.T) string {
	t.Helper()
	var images []string
	for line := range strings.Lines(string(readRepoFile(t, gatewayDockerfile))) {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.EqualFold(fields[0], "FROM") {
			continue
		}
		for _, field := range fields[1:] {
			if !strings.HasPrefix(field, "--") {
				images = append(images, field)
				break
			}
		}
	}
	if len(images) != 1 {
		t.Fatalf("%s has %d FROM lines, want one: %q", gatewayDockerfile, len(images), images)
	}
	return images[0]
}

// schemaComment is the first comment at the top of a file, before any YAML, that
// mentions a schema.
func schemaComment(t *testing.T, file string) string {
	t.Helper()
	for line := range strings.Lines(string(readRepoFile(t, file))) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "#") {
			break
		}
		if strings.Contains(strings.ToLower(line), "schema") {
			return line
		}
	}
	t.Fatalf("%s has no schema comment at its top", file)
	return ""
}

// namesTag reports whether comment names the release that tag is, with or without
// its leading v.
func namesTag(comment, tag string) bool {
	release := regexp.QuoteMeta(strings.TrimPrefix(tag, "v"))
	return regexp.MustCompile(`(^|[^0-9A-Za-z.])v?` + release + `($|[^0-9A-Za-z])`).MatchString(comment)
}
