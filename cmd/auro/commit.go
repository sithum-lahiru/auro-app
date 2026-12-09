package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/Type-B-Digital/auro/internal/policy/repo"
)

// maxFile is the most of one file the commit reader writes. repo.Load refuses
// a file over repo.MaxFile, so one byte more is enough for it to say so, and a
// huge file can't fill the disk first.
const maxFile = repo.MaxFile + 1

// commitRepo is a policy repo as one commit holds it, written to a temporary
// folder that Close removes.
type commitRepo struct {
	SHA string // the commit's full id
	FS  fs.FS  // the repo's rules/*.cedar, policies/*.yaml and defaults.yaml; nil with a Refusal
	// Refusal, when set, is why apply refuses the commit's files, naming the
	// file. The apply still gets its row, failed with it, as for a refused repo.
	Refusal error
	dir     string
}

// Close removes the written files.
func (c *commitRepo) Close() error {
	if c.dir == "" {
		return nil
	}
	return os.RemoveAll(c.dir)
}

// readCommit resolves ref in the Git checkout that holds dir, and writes out
// the policy repo at dir as that commit holds it, not as the working tree does
// (design.md, decision 1). It reads each file's blob with git cat-file, which
// no .gitattributes, core.autocrlf or other local setting converts, so each
// file is the commit's own bytes and a rule's hash doesn't depend on who
// applies it. Every git call reads past refs/replace/, so the files are the
// ones the recorded commit holds (Thahsan, #575).
func readCommit(ctx context.Context, dir, ref string) (*commitRepo, error) {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return nil, fmt.Errorf("--ref %q isn't a branch, tag or commit", ref)
	}
	if _, err := exec.LookPath("git"); err != nil {
		return nil, fmt.Errorf("apply reads the commit with git, which isn't on the PATH: %w", err)
	}
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("%s isn't in a Git checkout: %w", dir, err)
	}
	prefix, err := git(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, fmt.Errorf("%s isn't in a Git checkout: %w", dir, err)
	}
	sha, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		return nil, fmt.Errorf("--ref %s doesn't name a commit in the checkout that holds %s", ref, dir)
	}
	// From the top level, the tree names the policy repo's folder exactly, and
	// each path is relative to it.
	tree, err := gitOut(ctx, top, "ls-tree", "-r", "-z", sha+":"+prefix)
	if err != nil {
		return nil, fmt.Errorf("read the commit's files: %w", err)
	}
	blobs, refusal, err := pick(tree)
	switch {
	case err != nil:
		return nil, err
	case refusal != nil:
		return &commitRepo{SHA: sha, Refusal: refusal}, nil
	}

	tmp, err := os.MkdirTemp("", "auro-apply-")
	if err != nil {
		return nil, fmt.Errorf("make a folder for the commit's files: %w", err)
	}
	for _, b := range blobs {
		if err := writeBlob(ctx, top, tmp, b); err != nil {
			_ = os.RemoveAll(tmp)
			return nil, err
		}
	}
	return &commitRepo{SHA: sha, FS: os.DirFS(tmp), dir: tmp}, nil
}

// blob is one file of the commit that apply reads: its object id, and its path
// in the policy repo's folder.
type blob struct{ oid, path string }

// pick reads `git ls-tree -r -z` output, each entry "<mode> <type> <oid>\t<path>"
// and a NUL, and keeps the files apply reads: rules/*.cedar, policies/*.yaml
// and defaults.yaml. It skips every other file, whatever its name, since it's
// never written (Piyal, S1 on #569).
//
// It refuses the tree, naming the file, when a file apply reads is a link or a
// submodule, or the rules or policies folder isn't a folder. test-policy reads
// the working tree, which follows links, so skipping one would apply what
// test-policy didn't pass: a linked defaults.yaml would turn off every Auro
// default (Thahsan, B1 on #575). It refuses a near miss of those names too,
// such as defaults.yml, Policies/ or a defaults.yaml folder, which repo.Load
// refuses or, on a disk that ignores case, reads (Thahsan, S2 on #575). A
// file it keeps also refuses the tree if its name isn't UTF-8, or if this
// system would write it outside the folder or not at all, as Windows would
// rules/..\x.cedar or rules/a:b.cedar. Its error is for output git can't have
// written.
func pick(tree []byte) (blobs []blob, refusal, err error) {
	for _, entry := range strings.Split(string(tree), "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return nil, nil, fmt.Errorf("git ls-tree wrote %q, which isn't an entry", entry)
		}
		mode, typ, oid := fields[0], fields[1], fields[2]
		want := applyName(name)
		switch {
		case want == "":
			continue
		case want == "rules" || want == "policies":
			// ls-tree -r lists a folder's files, never the folder, so this is
			// a link, a submodule or a file.
			return nil, fmt.Errorf("the commit holds %q as %s, where apply reads a folder named %s", name, entryKind(mode), want), nil
		case strings.HasPrefix(want, "defaults.yaml/"):
			return nil, fmt.Errorf("the commit holds %q, in a folder where apply reads a file named defaults.yaml", name), nil
		case want != name:
			return nil, fmt.Errorf("the commit holds %q, which apply doesn't read; rename it %q", name, want), nil
		case typ != "blob" || (mode != "100644" && mode != "100755"):
			return nil, fmt.Errorf("the commit holds %q as %s, which apply doesn't follow", name, entryKind(mode)), nil
		case !fs.ValidPath(name):
			return nil, fmt.Errorf("the commit holds %q, which isn't a valid file name", name), nil
		case !filepath.IsLocal(filepath.FromSlash(name)):
			return nil, fmt.Errorf("the commit holds %q, which this system can't write inside the policy repo's folder", name), nil
		}
		blobs = append(blobs, blob{oid: oid, path: name})
	}
	return blobs, nil, nil
}

// applyName is the name apply reads that a tree entry's name is, or would be
// with its case folded and .yml read as .yaml. Those are rules/*.cedar,
// policies/*.yaml and defaults.yaml, as repo.Load reads them, and the rules and
// policies folders. A name under a defaults.yaml folder gives defaults.yaml/
// and the rest. It's "" for a name apply never reads, such as README.md or
// rules/drafts/x.cedar, which Load skips as well.
func applyName(name string) string {
	dir, file := path.Split(name)
	ext := path.Ext(file)
	stem := strings.TrimSuffix(file, ext)
	yaml := strings.EqualFold(ext, ".yaml") || strings.EqualFold(ext, ".yml")
	top, rest, _ := strings.Cut(name, "/")
	switch {
	case dir == "" && strings.EqualFold(file, "rules"):
		return "rules"
	case dir == "" && strings.EqualFold(file, "policies"):
		return "policies"
	case dir == "" && strings.EqualFold(stem, "defaults") && yaml:
		return "defaults.yaml"
	case strings.EqualFold(top, "defaults.yaml"):
		return "defaults.yaml/" + rest
	case strings.EqualFold(dir, "rules/") && strings.EqualFold(ext, ".cedar"):
		return "rules/" + stem + ".cedar"
	case strings.EqualFold(dir, "policies/") && yaml:
		return "policies/" + stem + ".yaml"
	}
	return ""
}

// entryKind names what a tree entry is, by its mode.
func entryKind(mode string) string {
	switch mode {
	case "120000":
		return "a link"
	case "160000":
		return "a submodule"
	}
	return "a file"
}

// writeBlob writes b's bytes, from git cat-file, to dst at its path. It writes
// at most maxFile bytes and discards the rest, so git isn't left writing.
func writeBlob(ctx context.Context, top, dst string, b blob) error {
	cmd := exec.CommandContext(ctx, "git", "--no-replace-objects", "-C", top, "cat-file", "blob", b.oid)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("read %s: %w", b.path, err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("read %s: %w", b.path, err)
	}
	werr := write(dst, b.path, io.LimitReader(out, maxFile))
	_, _ = io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil && werr == nil {
		werr = fmt.Errorf("git cat-file %s: %w: %s", b.path, err, strings.TrimSpace(stderr.String()))
	}
	return werr
}

// write creates dst/rel from r. It refuses a file that's already there.
func write(dst, rel string, r io.Reader) error {
	name := filepath.Join(dst, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Join(dst, filepath.FromSlash(path.Dir(rel))), 0o700); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		// A tree's names are unique, so the disk has folded two into one.
		return fmt.Errorf("write %s: another of the commit's files has the same name on this disk, such as one that differs only in case", rel)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return nil
}

// git runs git in dir, and returns its output less surrounding space. Its
// error holds git's own message.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := gitOut(ctx, dir, args...)
	return strings.TrimSpace(string(out)), err
}

// gitOut runs git in dir, and returns its output as it is. Git ignores
// refs/replace/, whose entries would have ls-tree read another commit's files
// than the one rev-parse names.
func gitOut(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects", "-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
