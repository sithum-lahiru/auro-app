//go:build acceptance

package demoenvironment

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

const driftCheck = "scripts/check-coolify-files.sh"

// deploy-flow: the two Coolify files stay in step.
//
// design.md gives the drift check no arguments, so these run it as make
// check-deploy would: from the root, with none. To check an edited
// coolify.uat.yaml without touching the real one, they run it in a mirror, a new
// git repository holding copies of scripts/ and deploy/compose/. The check finds
// its files there the same ways it could in the repository: from the working
// directory, from its own path, or from git.
func TestTheTwoCoolifyFilesStayInStep(t *testing.T) {
	// Unedited, the mirror must pass, or a failure below could come from the mirror
	// rather than from the edit it makes.
	if r := driftRun(t, mirror(t)); r.failed() {
		t.Fatalf("the drift check fails on an unedited mirror of scripts/ and deploy/compose/ (exit %d):\n%s", r.code, r.output())
	}

	t.Run("a service on DAE only", func(t *testing.T) {
		t.Run("coolify.uat.yaml lacks it", func(t *testing.T) {
			root := mirror(t)
			e := editCompose(t, root, uatCompose)
			e.removeService("connect")
			e.save()
			wantRefused(t, driftRun(t, root), "connect", "coolify.uat.yaml")
		})

		t.Run("coolify.yaml lacks it", func(t *testing.T) {
			root := mirror(t)
			e := editCompose(t, root, uatCompose)
			e.addService("northwind-probe", map[string]string{
				"image":       e.probeImage(),
				"pull_policy": "always",
				"restart":     "unless-stopped",
			})
			e.save()
			wantRefused(t, driftRun(t, root), "northwind-probe", "coolify.yaml")
		})
	})

	t.Run("a shared service differs", func(t *testing.T) {
		for _, c := range []struct {
			name    string
			service string
			edit    func(e *composeEdit)
			what    []string // the words the output may use for the difference
		}{
			{"in its image", "connect",
				func(e *composeEdit) { e.set("connect", "image", e.probeImage()) },
				[]string{"image", "auro-northwind-probe"}},
			{"in its pull policy", "connect",
				func(e *composeEdit) { e.set("connect", "pull_policy", "missing") },
				[]string{"pull_policy", "pull policy"}},
			{"in its restart policy", "connect",
				func(e *composeEdit) { e.set("connect", "restart", otherRestart(e.get("connect", "restart"))) },
				[]string{"restart"}},
			{"in its dependencies", "registry",
				func(e *composeEdit) { e.remove("registry", "depends_on") },
				[]string{"depends_on", "depend"}},
			{"in its healthcheck", "connect",
				func(e *composeEdit) {
					e.setIn("connect", "healthcheck", "retries", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "97"})
				},
				[]string{"healthcheck"}},
			{"in its exposed ports", "connect",
				func(e *composeEdit) { e.appendTo("connect", "expose", "9797") },
				[]string{"expose"}},
			{"in its volumes", "connect",
				func(e *composeEdit) { e.appendTo("connect", "volumes", "/tmp/northwind-probe:/northwind-probe:ro") },
				[]string{"volume"}},
			{"in the names of its env variables", "connect",
				func(e *composeEdit) { e.addEnv("connect", "NORTHWIND_PROBE", "northwind") },
				[]string{"NORTHWIND_PROBE", "environment"}},
		} {
			t.Run(c.name, func(t *testing.T) {
				root := mirror(t)
				e := editCompose(t, root, uatCompose)
				c.edit(e)
				e.save()
				wantRefused(t, driftRun(t, root), c.service, c.what...)
			})
		}
	})

	t.Run("only the identity provider differs", func(t *testing.T) {
		if r := driftRun(t, repoRoot(t)); r.failed() {
			t.Fatalf("want exit 0 on the repository's two files, got exit %d:\n%s", r.code, r.output())
		}

		// The allow-list seen from outside. On registry an ENTRA_ variable may differ
		// and any other variable may not, and on no other service may an ENTRA_ one.
		// The image tag has its own scenario below.
		t.Run("an ENTRA_ variable on registry is allowed", func(t *testing.T) {
			root := mirror(t)
			e := editCompose(t, root, uatCompose)
			e.addEnv("registry", "ENTRA_NORTHWIND_PROBE", "northwind")
			e.save()
			if r := driftRun(t, root); r.failed() {
				t.Fatalf("want exit 0, because ENTRA_* on registry is on the allow-list, got exit %d:\n%s", r.code, r.output())
			}
		})

		t.Run("another variable on registry is not", func(t *testing.T) {
			root := mirror(t)
			e := editCompose(t, root, uatCompose)
			e.addEnv("registry", "NORTHWIND_PROBE", "northwind")
			e.save()
			wantRefused(t, driftRun(t, root), "registry", "NORTHWIND_PROBE", "environment")
		})

		t.Run("an ENTRA_ variable on another service is not", func(t *testing.T) {
			root := mirror(t)
			e := editCompose(t, root, uatCompose)
			e.addEnv("connect", "ENTRA_NORTHWIND_PROBE", "northwind")
			e.save()
			wantRefused(t, driftRun(t, root), "connect", "ENTRA_NORTHWIND_PROBE", "environment")
		})
	})

	t.Run("a tag pinned in one file", func(t *testing.T) {
		root := mirror(t)
		e := editCompose(t, root, uatCompose)
		image := e.get("connect", "image")
		start := strings.Index(image, "${IMAGE_TAG")
		if start < 0 {
			t.Fatalf("connect's image %q doesn't use ${IMAGE_TAG}", image)
		}
		end := strings.Index(image[start:], "}")
		if end < 0 {
			t.Fatalf("connect's image %q doesn't close ${IMAGE_TAG", image)
		}
		e.set("connect", "image", image[:start]+"0.1.0"+image[start+end+1:])
		e.save()
		wantRefused(t, driftRun(t, root), "connect", "image", "auro-connect")
	})

	// Not a scenario: the requirement's "make check-deploy ... SHALL fail when" the
	// files drift, and design.md's "part of make check". The drift check is what
	// fails, so both targets must run it. A dry run shows that without tofu, trivy or
	// the network.
	t.Run("make check-deploy runs the drift check", func(t *testing.T) {
		for _, target := range []string{"check-deploy", "check"} {
			r := run(t, repoRoot(t), os.Environ(), "", 2*time.Minute, "make", "-n", target)
			if r.failed() {
				t.Errorf("make -n %s failed (exit %d):\n%s", target, r.code, r.output())
				continue
			}
			if !strings.Contains(r.stdout, "check-coolify-files.sh") {
				t.Errorf("make -n %s doesn't run check-coolify-files.sh:\n%s", target, r.stdout)
			}
		}
	})
}

// driftRun runs the drift check at root, the repository or a mirror of it.
func driftRun(t *testing.T, root string) cmdRun {
	t.Helper()
	env := append(dockerEnv(), "TMPDIR="+t.TempDir())
	return run(t, root, env, "", 3*time.Minute, filepath.Join(root, filepath.FromSlash(driftCheck)))
}

// wantRefused wants the drift check to fail, naming the service and at least one
// of what, the words its output may use for the difference.
func wantRefused(t *testing.T, r cmdRun, service string, what ...string) {
	t.Helper()
	if !r.failed() {
		t.Fatalf("want a non-zero exit naming %s, got exit 0:\n%s", service, r.output())
	}
	out := r.output()
	if !strings.Contains(out, service) {
		t.Errorf("want the output to name the service %s:\n%s", service, out)
	}
	if !containsAnyFold(out, what...) {
		t.Errorf("want the output to name what differs, as one of %q:\n%s", what, out)
	}
}

func otherRestart(current string) string {
	if current == "on-failure" {
		return "always"
	}
	return "on-failure"
}

// mirror copies scripts/ and deploy/compose/ into a new git repository.
func mirror(t *testing.T) string {
	t.Helper()
	src := repoRoot(t)
	dst := t.TempDir()
	for _, dir := range []string{"scripts", filepath.Join("deploy", "compose")} {
		copyTree(t, filepath.Join(src, dir), filepath.Join(dst, dir))
	}
	if r := run(t, dst, dockerEnv(), "", time.Minute, "git", "init", "-q"); r.failed() {
		t.Fatalf("git init the mirror: %s", r.output())
	}
	return dst
}

// copyTree copies the regular files under src, keeping their modes, so scripts stay
// executable.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("copy %s: %v", src, err)
	}
}

// composeEdit is one compose file as a YAML tree, edited in place. Each edit
// touches one service. A value shared through a YAML alias is copied before it is
// changed, so no other service changes with it.
type composeEdit struct {
	t    *testing.T
	path string
	doc  yaml.Node
}

func editCompose(t *testing.T, root, rel string) *composeEdit {
	t.Helper()
	e := &composeEdit{t: t, path: filepath.Join(root, filepath.FromSlash(rel))}
	data, err := os.ReadFile(e.path)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	if err := yaml.Unmarshal(data, &e.doc); err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	if e.doc.Kind != yaml.DocumentNode || len(e.doc.Content) != 1 || e.doc.Content[0].Kind != yaml.MappingNode {
		t.Fatalf("%s is not one YAML mapping", rel)
	}
	return e
}

func (e *composeEdit) save() {
	e.t.Helper()
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&e.doc); err != nil {
		e.t.Fatalf("encode %s: %v", e.path, err)
	}
	if err := enc.Close(); err != nil {
		e.t.Fatalf("encode %s: %v", e.path, err)
	}
	if err := os.WriteFile(e.path, buf.Bytes(), 0o644); err != nil {
		e.t.Fatalf("write %s: %v", e.path, err)
	}
}

func (e *composeEdit) services() *yaml.Node {
	e.t.Helper()
	services := own(e.doc.Content[0], "services")
	if services == nil || services.Kind != yaml.MappingNode {
		e.t.Fatalf("%s has no services mapping", e.path)
	}
	return services
}

func (e *composeEdit) service(name string) *yaml.Node {
	e.t.Helper()
	service := own(e.services(), name)
	if service == nil || service.Kind != yaml.MappingNode {
		e.t.Fatalf("%s has no service %s", e.path, name)
	}
	return service
}

func (e *composeEdit) get(service, key string) string {
	e.t.Helper()
	value := lookup(e.service(service), key)
	if value == nil {
		return ""
	}
	return value.Value
}

func (e *composeEdit) set(service, key, value string) {
	e.t.Helper()
	mappingSet(e.service(service), key, str(value))
}

func (e *composeEdit) remove(service, key string) {
	e.t.Helper()
	if !mappingDelete(e.service(service), key) {
		e.t.Fatalf("%s: service %s has no %s", e.path, service, key)
	}
}

// setIn sets field inside the mapping at key, making the mapping if there is none.
func (e *composeEdit) setIn(service, key, field string, value *yaml.Node) {
	e.t.Helper()
	svc := e.service(service)
	m := own(svc, key)
	if m == nil {
		m = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		mappingSet(svc, key, m)
	}
	if m.Kind != yaml.MappingNode {
		e.t.Fatalf("%s: service %s's %s is not a mapping", e.path, service, key)
	}
	mappingSet(m, field, value)
}

// appendTo adds item to the list at key, making the list if there is none.
func (e *composeEdit) appendTo(service, key, item string) {
	e.t.Helper()
	svc := e.service(service)
	seq := own(svc, key)
	if seq == nil {
		seq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		mappingSet(svc, key, seq)
	}
	if seq.Kind != yaml.SequenceNode {
		e.t.Fatalf("%s: service %s's %s is not a list", e.path, service, key)
	}
	seq.Content = append(seq.Content, str(item))
}

// addEnv adds a variable in whichever shape the service's environment is written.
func (e *composeEdit) addEnv(service, name, value string) {
	e.t.Helper()
	svc := e.service(service)
	env := own(svc, "environment")
	switch {
	case env == nil:
		env = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		mappingSet(svc, "environment", env)
		mappingSet(env, name, str(value))
	case env.Kind == yaml.MappingNode:
		mappingSet(env, name, str(value))
	case env.Kind == yaml.SequenceNode:
		env.Content = append(env.Content, str(name+"="+value))
	default:
		e.t.Fatalf("%s: service %s's environment is neither a mapping nor a list", e.path, service)
	}
}

// removeService deletes a service and every dependency on it, so the file stays
// valid and the only difference is the missing service.
func (e *composeEdit) removeService(name string) {
	e.t.Helper()
	services := e.services()
	if !mappingDelete(services, name) {
		e.t.Fatalf("%s has no service %s", e.path, name)
	}
	for i := 1; i < len(services.Content); i += 2 {
		svc := services.Content[i]
		if svc.Kind != yaml.MappingNode || lookup(svc, "depends_on") == nil {
			continue
		}
		deps := own(svc, "depends_on")
		switch deps.Kind {
		case yaml.MappingNode:
			mappingDelete(deps, name)
		case yaml.SequenceNode:
			kept := deps.Content[:0]
			for _, dep := range deps.Content {
				if dep.Value != name {
					kept = append(kept, dep)
				}
			}
			deps.Content = kept
		}
		if len(deps.Content) == 0 {
			mappingDelete(svc, "depends_on")
		}
	}
}

func (e *composeEdit) addService(name string, fields map[string]string) {
	e.t.Helper()
	service := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, key := range []string{"image", "pull_policy", "restart"} {
		if value, ok := fields[key]; ok {
			mappingSet(service, key, str(value))
		}
	}
	mappingSet(e.services(), name, service)
}

// probeImage is connect's image under another name, in the same registry and with
// the same tag.
func (e *composeEdit) probeImage() string {
	e.t.Helper()
	image := e.get("connect", "image")
	if !strings.Contains(image, "auro-connect") {
		e.t.Fatalf("connect's image is %q, not an auro-connect image", image)
	}
	return strings.Replace(image, "auro-connect", "auro-northwind-probe", 1)
}

func lookup(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// own is lookup, except that an alias is first replaced by a copy of what it
// points to, so an edit to the result changes this mapping only.
func own(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != key {
			continue
		}
		if value := m.Content[i+1]; value.Kind == yaml.AliasNode && value.Alias != nil {
			m.Content[i+1] = deepCopy(value.Alias)
		}
		return m.Content[i+1]
	}
	return nil
}

func mappingSet(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content, str(key), value)
}

func mappingDelete(m *yaml.Node, key string) bool {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return true
		}
	}
	return false
}

func str(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

func deepCopy(n *yaml.Node) *yaml.Node {
	c := *n
	c.Anchor = ""
	c.Content = nil
	for _, child := range n.Content {
		c.Content = append(c.Content, deepCopy(child))
	}
	return &c
}
