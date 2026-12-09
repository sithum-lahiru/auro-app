package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// checkout is a Git repository in a temp folder, with commits made as a fixed
// fictional author, and line endings committed as they're written.
type checkout struct{ dir string }

func newCheckout(t *testing.T) *checkout {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("the commit reader's tests need git: %v", err)
	}
	c := &checkout{dir: t.TempDir()}
	c.git(t, "init", "-q")
	return c
}

func (c *checkout) git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false", "-c", "commit.gpgsign=false",
		"-c", "user.name=Northwind Test", "-c", "user.email=test@northwind.test"}, args...)...)
	cmd.Dir = c.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// write writes each file, by its slash path under the checkout, with its body.
func (c *checkout) write(t *testing.T, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(c.dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// commit commits every file, and returns the commit's full id.
func (c *checkout) commit(t *testing.T, message string) string {
	t.Helper()
	c.git(t, "add", "-A")
	c.git(t, "commit", "-q", "-m", message)
	return c.git(t, "rev-parse", "HEAD")
}

// commitLink commits what's staged, with name a link to target, and returns
// the commit's full id. The link is made in the index, so Windows needs no
// privilege to make it.
func (c *checkout) commitLink(t *testing.T, name, target string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(f, []byte(target), 0o600); err != nil {
		t.Fatal(err)
	}
	oid := c.git(t, "hash-object", "-w", "--no-filters", f)
	c.git(t, "update-index", "--add", "--cacheinfo", "120000,"+oid+","+name)
	c.git(t, "commit", "-q", "-m", name+" as a link")
	return c.git(t, "rev-parse", "HEAD")
}

// files is every file in fsys, by its path, with its body.
func files(t *testing.T, fsys fs.FS) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, name)
		got[name] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// read is readCommit, closed when the test ends.
func read(t *testing.T, dir, ref string) *commitRepo {
	t.Helper()
	repo, err := readCommit(t.Context(), dir, ref)
	if err != nil {
		t.Fatalf("readCommit(%s): %v", ref, err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return repo
}

const (
	rule       = "@id(\"staff-use-models\")\n@rule(\"Staff may use models.\")\npermit (principal is person, action == Action::\"invoke\", resource is model);\n"
	policyFile = "key: staff-models\nname: Staff models\nversion: 0.1.0\nrules: [staff-use-models]\n"
	pins       = "schema_version: 1\npins: {}\n"
)

func TestReadCommit(t *testing.T) {
	t.Run("the repo at the checkout's root, and nothing but what apply reads", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{
			"rules/staff-use-models.cedar": rule, "policies/staff-models.yaml": policyFile, "defaults.yaml": pins,
			"README.md": "# Northwind's policies\n", "cases.yaml": "schema_version: 1\n", "rules/README.md": "One rule per file.\n",
			"rules/drafts/later.cedar": rule, "resources/models.yaml": "[]\n", "policies/notes.txt": "not a policy\n",
		})
		sha := c.commit(t, "Northwind's policies")

		repo := read(t, c.dir, "HEAD")
		if repo.SHA != sha {
			t.Errorf("SHA = %s, want %s", repo.SHA, sha)
		}
		want := map[string]string{"rules/staff-use-models.cedar": rule, "policies/staff-models.yaml": policyFile, "defaults.yaml": pins}
		if got := files(t, repo.FS); !reflect.DeepEqual(got, want) {
			t.Errorf("files = %q, want %q", got, want)
		}
	})

	t.Run("a folder below the checkout's root", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{
			"northwind/policy/rules/staff-use-models.cedar": rule, "northwind/policy/defaults.yaml": pins,
			"rules/elsewhere.cedar": rule, "northwind/rules/beside.cedar": rule,
		})
		c.commit(t, "a policy repo in a folder")

		repo := read(t, filepath.Join(c.dir, "northwind", "policy"), "HEAD")
		want := map[string]string{"rules/staff-use-models.cedar": rule, "defaults.yaml": pins}
		if got := files(t, repo.FS); !reflect.DeepEqual(got, want) {
			t.Errorf("files = %q, want only the folder's, at paths less the folder: %q", got, want)
		}
	})

	t.Run("the commit, not the working tree", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{"rules/staff-use-models.cedar": rule})
		first := c.commit(t, "one rule")
		c.write(t, map[string]string{"rules/staff-use-models.cedar": "edited, then committed\n"})
		c.commit(t, "an edit")
		c.git(t, "tag", "v1", first)
		c.write(t, map[string]string{"rules/staff-use-models.cedar": "edited, not committed\n", "rules/untracked.cedar": rule})

		for _, ref := range []string{first, first[:12], "v1", "HEAD~1"} {
			repo := read(t, c.dir, ref)
			if want := map[string]string{"rules/staff-use-models.cedar": rule}; !reflect.DeepEqual(files(t, repo.FS), want) || repo.SHA != first {
				t.Errorf("%s: %s and files %q, want %s and the first commit's file", ref, repo.SHA, files(t, repo.FS), first)
			}
		}
		if got := files(t, read(t, c.dir, "HEAD").FS)["rules/staff-use-models.cedar"]; got != "edited, then committed\n" {
			t.Errorf("HEAD's rule = %q, want the committed edit", got)
		}
	})

	// A rule's hash is of its bytes, so apply reads the commit's, whatever
	// would convert them on the way out: the repo's .gitattributes, or the
	// local Git's own settings, such as core.autocrlf true, which Windows' Git
	// often sets. export-ignore would leave a file out, and a policy left out is
	// retired.
	t.Run("the commit's own bytes, whatever the repo's attributes", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{"rules/staff-use-models.cedar": rule, "policies/staff-models.yaml": policyFile,
			".gitattributes": "* text eol=crlf\npolicies/* export-ignore\n"})
		c.commit(t, "one rule, one policy, and attributes")

		want := map[string]string{"rules/staff-use-models.cedar": rule, "policies/staff-models.yaml": policyFile}
		if got := files(t, read(t, c.dir, "HEAD").FS); !reflect.DeepEqual(got, want) {
			t.Errorf("files = %q, want the committed bytes %q", got, want)
		}
	})
	t.Run("the commit's own bytes, whatever the local settings", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{"rules/staff-use-models.cedar": rule, "policies/staff-models.yaml": policyFile})
		c.commit(t, "one rule, one policy")
		c.git(t, "config", "core.autocrlf", "true")
		c.write(t, map[string]string{".git/info/attributes": "* text eol=crlf\npolicies/* export-ignore\n"})

		want := map[string]string{"rules/staff-use-models.cedar": rule, "policies/staff-models.yaml": policyFile}
		if got := files(t, read(t, c.dir, "HEAD").FS); !reflect.DeepEqual(got, want) {
			t.Errorf("files = %q, want the committed bytes %q", got, want)
		}
	})

	// refs/replace/ would have ls-tree or cat-file read another commit's or
	// file's bytes than the commit apply records holds (Thahsan, #575).
	t.Run("the commit's own files, whatever refs/replace/ holds", func(t *testing.T) {
		for _, replaced := range []string{"commit", "file"} {
			c := newCheckout(t)
			c.write(t, map[string]string{"rules/staff-use-models.cedar": "the first commit's\n"})
			first := c.commit(t, "first")
			c.write(t, map[string]string{"rules/staff-use-models.cedar": rule})
			second := c.commit(t, "second")
			if replaced == "commit" {
				c.git(t, "replace", second, first)
			} else {
				c.git(t, "replace", c.git(t, "rev-parse", second+":rules/staff-use-models.cedar"), c.git(t, "rev-parse", first+":rules/staff-use-models.cedar"))
			}
			repo := read(t, c.dir, "HEAD")
			if got := files(t, repo.FS); repo.SHA != second || got["rules/staff-use-models.cedar"] != rule {
				t.Errorf("with the %s replaced: %s and %q, want %s and its own rule", replaced, repo.SHA, got, second)
			}
		}
	})

	// The apply still gets its row, failed with the refusal, so the refusal
	// comes with the commit's id (Thahsan, B1 on #575).
	t.Run("a linked defaults.yaml is refused", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{"rules/staff-use-models.cedar": rule, "policies/staff-models.yaml": policyFile, "pins.yaml": pins})
		c.git(t, "add", "-A")
		sha := c.commitLink(t, "defaults.yaml", "pins.yaml")

		repo, err := readCommit(t.Context(), c.dir, "HEAD")
		if err != nil || repo.Refusal == nil || !strings.Contains(repo.Refusal.Error(), `"defaults.yaml" as a link`) || repo.SHA != sha || repo.FS != nil {
			t.Fatalf("readCommit = %+v, %v; want %s refused for its linked defaults.yaml", repo, err, sha)
		}
		if err := repo.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	t.Run("a file is cut one byte past repo.Load's limit", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{"rules/huge.cedar": strings.Repeat("x", 2<<20)})
		c.commit(t, "a huge rule")

		repo := read(t, c.dir, "HEAD")
		info, err := os.Stat(filepath.Join(repo.dir, "rules", "huge.cedar"))
		if err != nil || info.Size() != maxFile {
			t.Errorf("the file holds %v bytes, err %v; want %d", info, err, maxFile)
		}
	})

	t.Run("a ref that doesn't resolve", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{"defaults.yaml": pins})
		c.commit(t, "pins")
		for _, ref := range []string{"no-such-branch", "", "--output=elsewhere", "-n"} {
			if repo, err := readCommit(t.Context(), c.dir, ref); err == nil || repo != nil {
				t.Errorf("readCommit(%q) = %v, %v; want an error", ref, repo, err)
			}
		}
		if _, err := os.Stat(filepath.Join(c.dir, "elsewhere")); !os.IsNotExist(err) {
			t.Errorf("a ref that looks like an option wrote a file: %v", err)
		}
	})

	t.Run("a folder outside any checkout", func(t *testing.T) {
		if repo, err := readCommit(t.Context(), t.TempDir(), "HEAD"); err == nil || repo != nil {
			t.Errorf("readCommit = %v, %v; want an error", repo, err)
		}
	})

	t.Run("a folder with no file in the commit", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{"defaults.yaml": pins})
		c.commit(t, "pins")
		c.write(t, map[string]string{"later/defaults.yaml": pins})
		if repo, err := readCommit(t.Context(), filepath.Join(c.dir, "later"), "HEAD"); err == nil || repo != nil {
			t.Errorf("readCommit = %v, %v; want an error, as the commit has no such folder", repo, err)
		}
	})

	t.Run("Close removes the files", func(t *testing.T) {
		c := newCheckout(t)
		c.write(t, map[string]string{"defaults.yaml": pins})
		c.commit(t, "pins")
		repo, err := readCommit(t.Context(), c.dir, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		if err := repo.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(repo.dir); !os.IsNotExist(err) {
			t.Errorf("after Close, %s: %v, want it gone", repo.dir, err)
		}
	})
}

func TestPick(t *testing.T) {
	const oid = "0123456789abcdef0123456789abcdef01234567"
	entry := func(mode, typ, name string) string { return mode + " " + typ + " " + oid + "\t" + name + "\x00" }

	// repo.Load skips the others too: a file in a folder under rules/ or
	// policies/, a rule file that isn't .cedar, a policy file that isn't .yaml or
	// .yml, and a defaults.yml folder, since it reads only defaults.yaml.
	t.Run("regular files apply reads, and no other file", func(t *testing.T) {
		tree := entry("100644", "blob", "rules/staff-use-models.cedar") +
			entry("100755", "blob", "policies/staff-models.yaml") + entry("100644", "blob", "defaults.yaml")
		for _, name := range []string{"rules/drafts/later.cedar", "Rules/Drafts/later.cedar", "rules/later.yml",
			"policies/later.cedar", "defaults.yml/pins.yaml", "defaults.yaml.bak", "README.md"} {
			tree += entry("100644", "blob", name)
		}
		got, refusal, err := pick([]byte(tree))
		want := []blob{{oid, "rules/staff-use-models.cedar"}, {oid, "policies/staff-models.yaml"}, {oid, "defaults.yaml"}}
		if refusal != nil || err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("pick = %v, %v, %v; want %v", got, refusal, err, want)
		}
	})

	// None of these is written, so none refuses the tree: three outside the
	// folder, one that isn't UTF-8, two that Windows can't hold (Piyal, S1 on
	// #569), and links and a submodule that apply doesn't read through.
	t.Run("a file apply doesn't read is skipped, whatever its name", func(t *testing.T) {
		tree := entry("100644", "blob", "defaults.yaml")
		for _, name := range []string{"../rules/x.cedar", "rules/../../x.cedar", "/etc/x.cedar", "notes-\xe9.md", "notes: v1.md", "docs/aux"} {
			tree += entry("100644", "blob", name)
		}
		tree += entry("120000", "blob", "README.md") + entry("120000", "blob", "rules/drafts") + entry("160000", "commit", "vendor")
		got, refusal, err := pick([]byte(tree))
		if want := []blob{{oid, "defaults.yaml"}}; refusal != nil || err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("pick = %v, %v, %v; want %v", got, refusal, err, want)
		}
	})

	// test-policy reads the working tree, which follows a link, so a skipped
	// one would apply what test-policy didn't pass (Thahsan, B1 on #575). A near
	// miss of a name apply reads, skipped, would turn off every Auro default or
	// retire a policy. repo.Load refuses most of them, and a disk that ignores
	// case has test-policy read Defaults.yaml and Policies/ (Thahsan, S2).
	refused := []struct{ mode, name, says string }{
		{"100644", "rules/\xff.cedar", "isn't a valid file name"},
		{"120000", "defaults.yaml", "as a link"},
		{"120000", "rules/linked.cedar", "as a link"},
		{"160000", "policies/sub.yaml", "as a submodule"},
		{"120000", "rules", "as a link, where apply reads a folder named rules"},
		{"160000", "policies", "as a submodule, where apply reads a folder named policies"},
		{"100644", "rules", "as a file, where apply reads a folder named rules"},
		{"120000", "Policies", "as a link, where apply reads a folder named policies"},
		{"100644", "defaults.yml", `rename it "defaults.yaml"`},
		{"100644", "Defaults.yaml", `rename it "defaults.yaml"`},
		{"100644", "DEFAULTS.YML", `rename it "defaults.yaml"`},
		{"100644", "defaults.yaml/pins.yaml", "in a folder where apply reads a file named defaults.yaml"},
		{"100644", "Defaults.yaml/pins.yaml", "in a folder where apply reads a file named defaults.yaml"},
		{"100644", "policies/northwind-access.yml", `rename it "policies/northwind-access.yaml"`},
		{"100644", "policies/northwind-access.YAML", `rename it "policies/northwind-access.yaml"`},
		{"100644", "Policies/northwind-access.yaml", `rename it "policies/northwind-access.yaml"`},
		{"100644", "Rules/Staff-Use-Models.cedar", `rename it "rules/Staff-Use-Models.cedar"`},
		{"100644", "rules/staff-use-models.Cedar", `rename it "rules/staff-use-models.cedar"`},
	}
	if runtime.GOOS == "windows" {
		// Git elsewhere can commit both. Windows would read the first as
		// climbing out of rules/, and can't hold the second.
		refused = append(refused,
			struct{ mode, name, says string }{"100644", `rules/..\..\x.cedar`, "can't write inside"},
			struct{ mode, name, says string }{"100644", "rules/a:b.cedar", "can't write inside"})
	}
	for _, e := range refused {
		typ := "blob"
		if e.mode == "160000" {
			typ = "commit"
		}
		t.Run(fmt.Sprintf("%s %q is refused", e.mode, e.name), func(t *testing.T) {
			got, refusal, err := pick([]byte(entry("100644", "blob", "rules/staff-use-models.cedar") + entry(e.mode, typ, e.name)))
			if err != nil || got != nil || refusal == nil || !strings.Contains(refusal.Error(), fmt.Sprintf("%q", e.name)) ||
				!strings.Contains(refusal.Error(), e.says) {
				t.Errorf("pick = %v, %v, %v; want a refusal naming %q that says %q", got, refusal, err, e.name, e.says)
			}
		})
	}

	t.Run("an entry that isn't one is an error", func(t *testing.T) {
		if got, refusal, err := pick([]byte("100644 blob\x00")); err == nil || got != nil || refusal != nil {
			t.Errorf("pick = %v, %v, %v; want an error", got, refusal, err)
		}
	})
}

// A case-insensitive disk folds rules/A.cedar and rules/a.cedar into one file,
// and write says so (Piyal, #569).
func TestWriteSameNameOnDisk(t *testing.T) {
	dst := t.TempDir()
	if err := write(dst, "rules/a.cedar", strings.NewReader("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "rules", "A.cedar")); err != nil {
		t.Skip("this disk tells rules/a.cedar and rules/A.cedar apart")
	}
	if err := write(dst, "rules/A.cedar", strings.NewReader("A")); err == nil || !strings.Contains(err.Error(), "only in case") {
		t.Errorf("write: %v, want it to say the names may differ only in case", err)
	}
}
