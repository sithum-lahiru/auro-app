//go:build acceptance

package demoenvironment

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const tfvarsExample = "deploy/tofu/uat/uat.tfvars.example"

var (
	guid       = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	privateKey = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----|PuTTY-User-Key-File`)
)

// fictional is the shape of the plan's placeholders, such as
// 00000000-0000-4000-8000-0000000000e1 in coolify.uat.env.example.
func fictional(id string) bool {
	return strings.HasPrefix(strings.ToLower(id), "00000000-0000-")
}

// demo-environment: the Azure side is code. "Nothing has drifted" and "the
// network" need the applied UAT, so they are walkthrough checks (tasks 1.2, 1.5).
func TestTheAzureSideIsCode(t *testing.T) {
	t.Run("nothing environment-specific is committed", func(t *testing.T) {
		r := run(t, repoRoot(t), dockerEnv(), "", time.Minute, "git", "ls-files", "deploy/tofu")
		if r.failed() {
			t.Fatalf("git ls-files deploy/tofu: %s", r.output())
		}
		files := strings.Fields(r.stdout)

		// design.md's files, so an empty folder can't pass.
		for _, want := range []string{
			"deploy/tofu/README.md",
			"deploy/tofu/uat/versions.tf",
			"deploy/tofu/uat/variables.tf",
			"deploy/tofu/uat/main.tf",
			"deploy/tofu/uat/outputs.tf",
			tfvarsExample,
			"deploy/tofu/uat/.terraform.lock.hcl",
		} {
			if !slices.Contains(files, want) {
				t.Errorf("%s is not committed", want)
			}
		}

		for _, file := range files {
			base := path.Base(file)
			if strings.Contains(base, ".tfstate") {
				t.Errorf("%s is a state file", file)
			}
			if strings.Contains(base, ".tfvars") && file != tfvarsExample {
				t.Errorf("%s is a tfvars file other than %s", file, path.Base(tfvarsExample))
			}
			text := readRepoFile(t, file)
			if privateKey.MatchString(text) {
				t.Errorf("%s holds a private key", file)
			}
			for _, id := range guid.FindAllString(text, -1) {
				if file == tfvarsExample && fictional(id) {
					continue
				}
				t.Errorf("%s holds the GUID %s", file, id)
			}
		}
	})

	// Not a scenario: the requirement's "the repo SHALL hold no ... tenant ID,
	// object ID", for the file this change adds that names them. design.md says
	// every placeholder in it is fictional.
	t.Run("no tenant value in UAT's values example", func(t *testing.T) {
		text := readRepoFile(t, uatEnv)
		for _, id := range guid.FindAllString(text, -1) {
			if !fictional(id) {
				t.Errorf("%s holds the GUID %s, which is not one of the plan's fictional placeholders", uatEnv, id)
			}
		}
		if privateKey.MatchString(text) {
			t.Errorf("%s holds a private key", uatEnv)
		}
	})
}
