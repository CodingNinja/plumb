package testsupport

import (
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// Sandbox copies fixtures/entropy-<profile>/<names...> into t.TempDir() and
// returns the folder holding the copies, under their fixture names. Tests that
// write config, chmod or rename work on a sandbox, never on the fixtures.
//
// Links git keeps as absolute paths are rewritten to point into the copy, but
// only when they name a repo that was copied: linked-worktree .git files,
// <common>/worktrees/*/gitdir, objects/info/alternates and file:// remote URLs
// in config. git worktree repair is not used: it does not relocate a copy while
// the original exists (handoffs/m1-01.md).
func Sandbox(t testing.TB, profile string, names ...string) string {
	t.Helper()
	if len(names) == 0 {
		t.Fatal("testsupport.Sandbox: no fixture names")
	}
	sources := make([]string, len(names))
	for i, name := range names {
		sources[i] = Fixture(t, profile, name)
	}
	root := t.TempDir()
	for i, name := range names {
		dst := filepath.Join(root, name)
		if err := copyTree(sources[i], dst); err != nil {
			t.Fatalf("copy fixture %s: %v", name, err)
		}
	}
	profileDir := filepath.Dir(sources[0])
	rw := linkRewriter{to: root, names: map[string]bool{}}
	rw.froms = append(rw.froms, profileDir)
	if real, err := filepath.EvalSymlinks(profileDir); err == nil && real != profileDir {
		rw.froms = append(rw.froms, real)
	}
	for _, name := range names {
		rw.names[name] = true
	}
	for _, name := range names {
		if err := rw.rewriteLinks(filepath.Join(root, name)); err != nil {
			t.Fatalf("rewrite links in %s: %v", name, err)
		}
	}
	iso := isolator{root: root, profileFolder: filepath.Base(profileDir), names: rw.names}
	for _, name := range names {
		if err := iso.isolate(filepath.Join(root, name)); err != nil {
			t.Fatalf("testsupport.Sandbox(%s, %v): %v", profile, names, err)
		}
	}
	return root
}

// isolator makes sure no git write in a sandbox can reach a fixture (never-break rule 5). git writes refs, HEAD,
// the index and objects through the worktree links, so every link must lead into the copy:
//
//   - a linked worktree's .git file and a worktree's gitdir back-link that name a copied fixture under any spelling
//     of the fixtures folder (the prefix rewrite only knows the folder's current path; fixtures copied or generated
//     elsewhere keep the old one) are pointed into the copy by the part after the profile folder;
//   - a worktree whose checkout was not copied is pruned from the copy, as git worktree prune does once a checkout
//     is gone, so the copy never runs git in the fixture's checkout;
//   - a linked worktree whose repository was not copied, or a link that still leads outside the copy, fails the
//     test before it runs.
type isolator struct {
	root          string
	profileFolder string
	names         map[string]bool
}

func (iso isolator) isolate(repo string) error {
	var gitDirs, gitFiles []string
	collectGit(repo, 0, &gitDirs, &gitFiles)
	for _, f := range gitFiles {
		target, err := iso.relinkFile(f, "gitdir: ")
		if err != nil {
			return err
		}
		if !iso.inside(target) {
			return &leakError{link: f, target: target, hint: "copy the repository it belongs to into the same Sandbox"}
		}
	}
	for _, dir := range gitDirs {
		entries, _ := os.ReadDir(filepath.Join(dir, "worktrees"))
		for _, e := range entries {
			admin := filepath.Join(dir, "worktrees", e.Name())
			target, err := iso.relinkFile(filepath.Join(admin, "gitdir"), "")
			if err != nil {
				return err
			}
			if target != "" && !iso.inside(target) {
				//plumblint:ignore repowrite test helper writes only under t.TempDir()
				if err := os.RemoveAll(admin); err != nil {
					return err
				}
				continue
			}
			common, err := iso.relinkFile(filepath.Join(admin, "commondir"), "")
			if err != nil {
				return err
			}
			if common != "" && !iso.inside(common) {
				return &leakError{link: filepath.Join(admin, "commondir"), target: common, hint: "the fixture's commondir must be relative"}
			}
		}
	}
	return nil
}

// relinkFile reads a one-line link file (prefix, then a path), points it into the copy when it names a copied
// fixture, and returns the absolute target ("" when the file is absent).
func (iso isolator) relinkFile(path, prefix string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: test helper on fixture copies and temp dirs
	if err != nil {
		return "", nil // absent: nothing links from here
	}
	line := strings.TrimRight(string(data), "\r\n")
	target, ok := strings.CutPrefix(line, prefix)
	if !ok {
		return "", &leakError{link: path, target: line, hint: "not a git link file"}
	}
	if moved := iso.relinked(target); moved != target {
		//plumblint:ignore repowrite test helper writes only under t.TempDir()
		if err := os.WriteFile(path, []byte(prefix+moved+"\n"), 0o600); err != nil { //nolint:gosec // G703: test helper on fixture copies and temp dirs
			return "", err
		}
		target = moved
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return filepath.Clean(target), nil
}

// relinked maps an absolute .../<profile folder>/<copied name>/rest to <root>/<copied name>/rest, matching the
// profile folder case-insensitively; other paths are returned unchanged.
func (iso isolator) relinked(target string) string {
	if !filepath.IsAbs(target) {
		return target
	}
	segs := strings.Split(filepath.ToSlash(target), "/")
	for i := len(segs) - 2; i >= 0; i-- {
		if strings.EqualFold(segs[i], iso.profileFolder) && iso.names[segs[i+1]] {
			return filepath.Join(append([]string{iso.root}, segs[i+1:]...)...)
		}
	}
	return target
}

// inside reports whether path lies in the sandbox root (either spelling of it, ignoring case where the disk does).
func (iso isolator) inside(path string) bool {
	roots := []string{iso.root}
	if real, err := filepath.EvalSymlinks(iso.root); err == nil {
		roots = append(roots, real)
	}
	candidates := []string{path}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		candidates = append(candidates, real)
	}
	fold := runtime.GOOS == "darwin" || runtime.GOOS == "windows"
	for _, r := range roots {
		for _, c := range candidates {
			rel, err := filepath.Rel(r, c)
			if fold {
				rel, err = filepath.Rel(strings.ToLower(r), strings.ToLower(c))
			}
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return true
			}
		}
	}
	return false
}

// leakError is a git link in a sandbox that would let git write outside it.
type leakError struct {
	link, target, hint string
}

func (e *leakError) Error() string {
	return e.link + " links to " + e.target + ", outside the sandbox: " + e.hint
}

// copyTree copies src to dst: an APFS clone on darwin, a Go copy elsewhere
// (keeping modes, symlinks and mtimes).
func copyTree(src, dst string) error {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("cp", "-cR", src, dst).CombinedOutput(); err == nil { //nolint:gosec // G204: test helper on fixture copies and temp dirs
			return nil
		} else if _, statErr := os.Lstat(dst); statErr != nil {
			return &copyError{out: string(out), err: err}
		}
		// A partial clone is not trustworthy: start over with the Go copy.
		//plumblint:ignore repowrite test helper writes only under t.TempDir()
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
	}
	return goCopy(src, dst)
}

type copyError struct {
	out string
	err error
}

func (e *copyError) Error() string {
	return "cp -cR: " + e.err.Error() + ": " + strings.TrimSpace(e.out)
}

type dirTime struct {
	path  string
	mtime time.Time
}

func goCopy(src, dst string) error {
	var dirs []dirTime
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			//plumblint:ignore repowrite test helper writes only under t.TempDir()
			return os.Symlink(link, target) //nolint:gosec // G122: test helper on fixture copies and temp dirs
		case d.IsDir():
			//plumblint:ignore repowrite test helper writes only under t.TempDir()
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			dirs = append(dirs, dirTime{target, info.ModTime()})
			return nil
		case info.Mode().IsRegular():
			return copyFile(path, target, info)
		default:
			return nil // sockets, devices: nothing git keeps
		}
	})
	if err != nil {
		return err
	}
	// Directories last, deepest first, so writing children does not move their mtimes.
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i].path) > len(dirs[j].path) })
	for _, d := range dirs {
		info, err := os.Stat(filepath.Join(src, mustRel(dst, d.path)))
		if err != nil {
			return err
		}
		//plumblint:ignore repowrite test helper writes only under t.TempDir()
		if err := os.Chmod(d.path, info.Mode().Perm()); err != nil {
			return err
		}
		//plumblint:ignore repowrite test helper writes only under t.TempDir()
		if err := os.Chtimes(d.path, d.mtime, d.mtime); err != nil {
			return err
		}
	}
	return nil
}

func mustRel(base, path string) string {
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return path
	}
	return rel
}

func copyFile(src, dst string, info fs.FileInfo) error {
	in, err := os.Open(src) //nolint:gosec // G304: test helper on fixture copies and temp dirs
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	//plumblint:ignore repowrite test helper writes only under t.TempDir()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: test helper on fixture copies and temp dirs
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	//plumblint:ignore repowrite test helper writes only under t.TempDir()
	if err := os.Chmod(dst, info.Mode().Perm()); err != nil {
		return err
	}
	//plumblint:ignore repowrite test helper writes only under t.TempDir()
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

// linkRewriter rewrites absolute paths <from>/<name>... to <to>/<name>... for
// the copied names. Matching is case-insensitive because generated fixtures
// may have recorded the folder with another case on a case-insensitive disk.
type linkRewriter struct {
	froms []string
	to    string
	names map[string]bool
}

func (r linkRewriter) rewriteLinks(repo string) error {
	var gitDirs, gitFiles []string
	collectGit(repo, 0, &gitDirs, &gitFiles)
	for _, f := range gitFiles {
		if err := r.rewriteFile(f); err != nil {
			return err
		}
	}
	for _, dir := range gitDirs {
		for _, rel := range []string{"config", filepath.Join("objects", "info", "alternates")} {
			if err := r.rewriteFile(filepath.Join(dir, rel)); err != nil {
				return err
			}
		}
		entries, _ := os.ReadDir(filepath.Join(dir, "worktrees"))
		for _, e := range entries {
			if err := r.rewriteFile(filepath.Join(dir, "worktrees", e.Name(), "gitdir")); err != nil {
				return err
			}
		}
	}
	return nil
}

// collectGit finds git dirs (HEAD plus objects/, bare or .git) and .git link
// files up to three levels below dir.
func collectGit(dir string, depth int, gitDirs, gitFiles *[]string) {
	if exists(filepath.Join(dir, "HEAD")) && exists(filepath.Join(dir, "objects")) {
		*gitDirs = append(*gitDirs, dir)
		return
	}
	if depth >= 3 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		child := filepath.Join(dir, e.Name())
		switch {
		case e.Name() == ".git" && e.Type().IsRegular():
			*gitFiles = append(*gitFiles, child)
		case e.IsDir():
			collectGit(child, depth+1, gitDirs, gitFiles)
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (r linkRewriter) rewriteFile(path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // G304: test helper on fixture copies and temp dirs
	if err != nil {
		return nil // absent: nothing to rewrite
	}
	text := string(data)
	updated := r.rewritten(text)
	if updated == text {
		return nil
	}
	//plumblint:ignore repowrite test helper writes only under t.TempDir()
	return os.WriteFile(path, []byte(updated), 0o600) //nolint:gosec // G703: test helper on fixture copies and temp dirs
}

func (r linkRewriter) rewritten(text string) string {
	for _, from := range r.froms {
		text = r.rewrittenFrom(text, filepath.ToSlash(from)+"/")
	}
	return text
}

func (r linkRewriter) rewrittenFrom(text, prefix string) string {
	lower := strings.ToLower(text) // ASCII-safe for offsets on the paths we meet
	lowerPrefix := strings.ToLower(prefix)
	if len(lower) != len(text) {
		lower = text
		lowerPrefix = prefix
	}
	var out strings.Builder
	pos := 0
	for {
		i := strings.Index(lower[pos:], lowerPrefix)
		if i < 0 {
			break
		}
		start := pos + i
		after := start + len(prefix)
		if start > 0 && !isPathBoundary(text[start-1]) && !strings.HasSuffix(text[:start], "file://") {
			// The prefix sits inside a longer path (/var/x inside /private/var/x): not ours.
			out.WriteString(text[pos:after])
			pos = after
			continue
		}
		end := after
		for end < len(text) && text[end] != '/' && text[end] != '\n' && text[end] != '"' && text[end] != '\r' {
			end++
		}
		out.WriteString(text[pos:start])
		if r.names[text[after:end]] {
			out.WriteString(filepath.ToSlash(r.to) + "/")
		} else {
			out.WriteString(text[start:after])
		}
		pos = after
	}
	out.WriteString(text[pos:])
	return out.String()
}

// isPathBoundary reports whether b may precede an absolute path in a git link
// file or config value: anything that is not part of a path.
func isPathBoundary(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '"', '\'', '=', ':', ',', '(', '[':
		return true
	}
	return false
}

func writeExecutable(t testing.TB, path, body string) {
	t.Helper()
	//plumblint:ignore repowrite test helper writes only under t.TempDir()
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil { //nolint:gosec // G306: test helper on fixture copies and temp dirs
		t.Fatal(err)
	}
}
