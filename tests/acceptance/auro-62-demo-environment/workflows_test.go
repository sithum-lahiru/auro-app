//go:build acceptance

package demoenvironment

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	deployWorkflow = ".github/workflows/deploy.yml"
	ciWorkflow     = ".github/workflows/ci.yml"
)

// deploy-flow: deployment is a manual dispatch.
func TestDeploymentIsAManualDispatch(t *testing.T) {
	t.Run("nothing deploys on its own", func(t *testing.T) {
		text := readRepoFile(t, deployWorkflow)
		others := regexp.MustCompile(`(?m)^  (push|pull_request|pull_request_target|schedule|workflow_run|repository_dispatch):`)
		if found := others.FindAllString(text, -1); len(found) > 0 {
			t.Errorf("deploy.yml has other triggers: %q", found)
		}
		if n := len(regexp.MustCompile(`(?m)^  workflow_dispatch:`).FindAllString(text, -1)); n != 1 {
			t.Errorf("want one workflow_dispatch trigger, found %d", n)
		}
	})

	t.Run("no new action is trusted", func(t *testing.T) {
		uses := regexp.MustCompile(`uses:\s*['"]?([^\s'"#]+)`)
		trusted := map[string]bool{}
		for _, m := range uses.FindAllStringSubmatch(readRepoFile(t, ciWorkflow), -1) {
			trusted[m[1]] = true
		}
		for _, m := range uses.FindAllStringSubmatch(readRepoFile(t, deployWorkflow), -1) {
			if !trusted[m[1]] {
				t.Errorf("deploy.yml uses %s, which ci.yml doesn't use at that SHA", m[1])
			}
		}
	})

	t.Run("the environments offered", func(t *testing.T) {
		wf := readWorkflow(t, deployWorkflow)
		dispatch, _ := wf.On["workflow_dispatch"].(map[string]any)
		inputs, _ := dispatch["inputs"].(map[string]any)
		input, ok := inputs["environment"].(map[string]any)
		if !ok {
			t.Fatal("workflow_dispatch has no environment input")
		}
		raw, _ := input["options"].([]any)
		var options []string
		for _, option := range raw {
			options = append(options, fmt.Sprint(option))
		}
		slices.Sort(options)
		if !slices.Equal(options, []string{"dae", "uat"}) {
			t.Errorf("the environment input offers %q, want exactly dae and uat", options)
		}
		if got := fmt.Sprint(input["default"]); got != "dae" {
			t.Errorf("the environment input's default is %q, want dae", got)
		}
	})
}

// deploy-flow: a deploy proves itself. Only the scenario that reads the workflow
// is here: the others dispatch it against DAE or UAT.
func TestADeployProvesItself(t *testing.T) {
	// The run itself can only be dispatched once deploy.yml is on develop. What can
	// be read before that: the workflow no longer reads KEYCLOAK_PUBLIC_URL, a step
	// that comes before any image is built reads ISSUER_URL, which is design.md's
	// values check, and the verify step passes ISSUER_URL on.
	t.Run("a missing issuer variable", func(t *testing.T) {
		if strings.Contains(readRepoFile(t, deployWorkflow), "KEYCLOAK_PUBLIC_URL") {
			t.Error("deploy.yml still reads KEYCLOAK_PUBLIC_URL")
		}

		wf := readWorkflow(t, deployWorkflow)
		buildJob, build := "", -1
		for _, name := range slices.Sorted(maps.Keys(wf.Jobs)) {
			if i := wf.Jobs[name].firstStep("make images"); i >= 0 {
				buildJob, build = name, i
				break
			}
		}
		if build < 0 {
			t.Fatal("no step in deploy.yml runs make images")
		}

		checked := false
		for name, job := range wf.Jobs {
			for i, step := range job.Steps {
				if !strings.Contains(stepText(step), "ISSUER_URL") {
					continue
				}
				if (name == buildJob && i < build) || wf.dependsOn(buildJob, name) {
					checked = true
				}
			}
		}
		if !checked {
			t.Error("no step before the build reads ISSUER_URL, so a run without it can't fail before an image is built")
		}

		verified := false
		for _, job := range wf.Jobs {
			for _, step := range job.Steps {
				if !strings.Contains(stepRun(step), "deploy-verify.sh") {
					continue
				}
				verified = true
				if !strings.Contains(stepText(step), "ISSUER_URL") {
					t.Errorf("the step that runs deploy-verify.sh doesn't pass it ISSUER_URL:\n%s", stepText(step))
				}
			}
		}
		if !verified {
			t.Error("no step in deploy.yml runs deploy-verify.sh")
		}
	})
}

// ci-gates: language checks run only for what changed. Which jobs GitHub runs or
// skips on a given PR shows only on a PR (task 1.4). What ci.yml must say for that
// is checked here: the deploy filter, the deploy job's gate, and its steps.
func TestLanguageChecksRunOnlyForWhatChanged(t *testing.T) {
	wf := readWorkflow(t, ciWorkflow)
	deploy, ok := wf.job("deploy")
	if !ok {
		t.Fatal("ci.yml has no deploy job")
	}
	changesName, filters := "", map[string][]string(nil)
	for _, need := range deploy.needs() {
		if found, ok := pathFilters(t, wf.Jobs[need]); ok {
			changesName, filters = need, found
			break
		}
	}
	if filters == nil {
		t.Fatalf("none of the jobs the deploy job needs (%q) has a paths filter", deploy.needs())
	}
	changes := wf.Jobs[changesName]
	deployPaths := filters["deploy"]
	gate := deploy.condition()

	t.Run("a Python-only PR", func(t *testing.T) {
		if !slices.Equal(deployPaths, []string{"deploy/**"}) {
			t.Errorf("the deploy filter is %q, want exactly deploy/**", deployPaths)
		}
		for _, file := range []string{"python/connect/pyproject.toml", "python/evidence/README.md"} {
			if matchesAny(deployPaths, file) {
				t.Errorf("the deploy filter matches %s", file)
			}
		}
	})

	t.Run("a compose-only PR", func(t *testing.T) {
		if !matchesAny(deployPaths, "deploy/compose/coolify.yaml") {
			t.Errorf("the deploy filter %q doesn't match deploy/compose/coolify.yaml", deployPaths)
		}
		if out := fmt.Sprint(changes.Outputs["deploy"]); !strings.Contains(out, "outputs.deploy") {
			t.Errorf("the %s job doesn't output the deploy filter: outputs.deploy is %q", changesName, out)
		}
		if want := "needs." + changesName + ".outputs.deploy"; !strings.Contains(gate, want) {
			t.Errorf("the deploy job's if is %q, which doesn't read %s", gate, want)
		}
		if deploy.firstStep("make check-deploy") < 0 {
			t.Error("the deploy job doesn't run make check-deploy")
		}
	})

	t.Run("a tooling change runs everything", func(t *testing.T) {
		if want := "needs." + changesName + ".outputs.tooling"; !strings.Contains(gate, want) {
			t.Errorf("the deploy job's if is %q, which doesn't read %s", gate, want)
		}
	})

	t.Run("Docker is proven", func(t *testing.T) {
		for _, c := range []struct{ job, target string }{{"go", "make check-go"}, {"deploy", "make check-deploy"}} {
			job, ok := wf.job(c.job)
			if !ok {
				t.Errorf("ci.yml has no %s job", c.job)
				continue
			}
			docker, check := job.firstStep("docker info"), job.firstStep(c.target)
			if check < 0 {
				t.Errorf("the %s job doesn't run %s", c.job, c.target)
				continue
			}
			if docker < 0 || docker > check {
				t.Errorf("the %s job doesn't run docker info before %s", c.job, c.target)
			}
		}
	})
}

type workflow struct {
	On   map[string]any         `yaml:"on"`
	Jobs map[string]workflowJob `yaml:"jobs"`
}

type workflowJob struct {
	Name    any              `yaml:"name"`
	Needs   any              `yaml:"needs"`
	If      any              `yaml:"if"`
	Outputs map[string]any   `yaml:"outputs"`
	Steps   []map[string]any `yaml:"steps"`
}

func readWorkflow(t *testing.T, rel string) workflow {
	t.Helper()
	var wf workflow
	if err := yaml.Unmarshal([]byte(readRepoFile(t, rel)), &wf); err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	return wf
}

// job finds a job by its id, or else by its name, as a PR's checks show it.
func (wf workflow) job(name string) (workflowJob, bool) {
	if job, ok := wf.Jobs[name]; ok {
		return job, true
	}
	for _, job := range wf.Jobs {
		if job.Name != nil && fmt.Sprint(job.Name) == name {
			return job, true
		}
	}
	return workflowJob{}, false
}

func (j workflowJob) needs() []string {
	switch v := j.Needs.(type) {
	case string:
		return []string{v}
	case []any:
		out := make([]string, 0, len(v))
		for _, need := range v {
			out = append(out, fmt.Sprint(need))
		}
		return out
	}
	return nil
}

func (j workflowJob) condition() string {
	if j.If == nil {
		return ""
	}
	return fmt.Sprint(j.If)
}

// firstStep is the index of the first step whose run holds command, or -1.
func (j workflowJob) firstStep(command string) int {
	return slices.IndexFunc(j.Steps, func(step map[string]any) bool {
		return strings.Contains(stepRun(step), command)
	})
}

// dependsOn reports whether job needs other, directly or through other jobs.
func (wf workflow) dependsOn(job, other string) bool {
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(name string) bool {
		for _, need := range wf.Jobs[name].needs() {
			if need == other {
				return true
			}
			if !seen[need] {
				seen[need] = true
				if walk(need) {
					return true
				}
			}
		}
		return false
	}
	return walk(job)
}

func stepRun(step map[string]any) string {
	run, _ := step["run"].(string)
	return run
}

// stepText is a step as YAML, to find a name wherever the step uses it.
func stepText(step map[string]any) string {
	data, err := yaml.Marshal(step)
	if err != nil {
		return fmt.Sprint(step)
	}
	return string(data)
}

// pathFilters reads a job's paths-filter filters, written inline or in a file, with
// lists that YAML anchors nest flattened.
func pathFilters(t *testing.T, job workflowJob) (map[string][]string, bool) {
	t.Helper()
	for _, step := range job.Steps {
		with, _ := step["with"].(map[string]any)
		text, ok := with["filters"].(string)
		if !ok {
			continue
		}
		if !strings.Contains(text, "\n") {
			text = readRepoFile(t, strings.TrimSpace(text))
		}
		var raw map[string]any
		if err := yaml.Unmarshal([]byte(text), &raw); err != nil {
			t.Fatalf("parse the paths filter: %v", err)
		}
		filters := map[string][]string{}
		for name, value := range raw {
			filters[name] = flatten(value)
		}
		return filters, true
	}
	return nil, false
}

func flatten(value any) []string {
	switch v := value.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, item := range v {
			out = append(out, flatten(item)...)
		}
		return out
	}
	return nil
}

// matchesAny matches a path against glob patterns as paths-filter writes them,
// where ** crosses directories and * doesn't.
func matchesAny(patterns []string, path string) bool {
	for _, pattern := range patterns {
		var b strings.Builder
		b.WriteString("^")
		for i := 0; i < len(pattern); i++ {
			switch c := pattern[i]; {
			case c == '*' && i+1 < len(pattern) && pattern[i+1] == '*':
				b.WriteString(".*")
				i++
			case c == '*':
				b.WriteString("[^/]*")
			case c == '?':
				b.WriteString("[^/]")
			default:
				b.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
		b.WriteString("$")
		if regexp.MustCompile(b.String()).MatchString(path) {
			return true
		}
	}
	return false
}
