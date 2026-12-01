package hook

import (
	"os"
	"path/filepath"
	"strings"
)

// GitHead reads the HEAD commit of the repository or worktree around dir by reading files, never by starting git (the
// hook must stay fast and must not touch the repository). It returns "" when dir is in no repository or HEAD cannot
// be resolved (an unborn branch).
func GitHead(dir string) string {
	if dir == "" {
		return ""
	}
	for range 64 {
		g := filepath.Join(dir, ".git")
		if fi, err := os.Lstat(g); err == nil {
			if fi.IsDir() {
				return readHead(g)
			}
			b, err := os.ReadFile(g) //nolint:gosec // G304: the .git file of a worktree
			if err != nil {
				return ""
			}
			rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
			if !ok {
				return ""
			}
			if !filepath.IsAbs(rest) {
				rest = filepath.Join(dir, rest)
			}
			return readHead(rest)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
	return ""
}

// readHead resolves <gitdir>/HEAD: a commit id, or a ref looked up in the git directory, the common directory of a
// linked worktree, and packed-refs.
func readHead(gitdir string) string {
	b, err := os.ReadFile(filepath.Join(gitdir, "HEAD")) //nolint:gosec // G304: a fixed name in a git directory
	if err != nil {
		return ""
	}
	head := strings.TrimSpace(string(b))
	ref, isRef := strings.CutPrefix(head, "ref: ")
	if !isRef {
		if isOID(head) {
			return head
		}
		return ""
	}
	common := gitdir
	if c, err := os.ReadFile(filepath.Join(gitdir, "commondir")); err == nil { //nolint:gosec // G304: a fixed name in a git directory
		common = strings.TrimSpace(string(c))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitdir, common)
		}
	}
	for _, base := range []string{gitdir, common} {
		if b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(ref))); err == nil { //nolint:gosec // G304: a ref named by HEAD, inside the git directory
			if oid := strings.TrimSpace(string(b)); isOID(oid) {
				return oid
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(common, "packed-refs")); err == nil { //nolint:gosec // G304: a fixed name in a git directory
		for line := range strings.SplitSeq(string(b), "\n") {
			if oid, name, ok := strings.Cut(line, " "); ok && name == ref && isOID(oid) {
				return oid
			}
		}
	}
	return ""
}

func isOID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
