package sessionreview

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// gitReader runs the read-only git commands Session review needs beyond transcripts.Git: a file's text at a commit
// or blob, the commit of the session's snapshot, the commit that last changed a file, and a word search over the
// documents of a commit (the fallback when the repository has no search index yet).
type gitReader struct{ dir string }

// maxFileBytes bounds a file read for the trace; the rest is ignored.
const maxFileBytes = 1 << 20

func (g gitReader) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", g.dir}, args...)...) //nolint:gosec // G204: fixed read-only subcommands; paths after --
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("sessionreview: git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// lines splits a file's text into lines (no trailing empty line).
func lines(b []byte) []string {
	if len(b) > maxFileBytes {
		b = b[:maxFileBytes]
	}
	s := strings.TrimSuffix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// object is the text of a blob, or of commit:path; ok is false when git has none.
func (g gitReader) object(ctx context.Context, spec string) ([]string, bool) {
	if spec == "" || strings.HasPrefix(spec, "-") {
		return nil, false
	}
	b, err := g.run(ctx, "cat-file", "blob", spec)
	if err != nil {
		return nil, false
	}
	return lines(b), true
}

// commitAt is the last commit on branch (HEAD when it is gone) at or before at; HEAD when at is zero, "" when the
// repository has none.
func (g gitReader) commitAt(ctx context.Context, branch string, at time.Time) string {
	rev := "HEAD"
	if branch != "" && !strings.HasPrefix(branch, "-") {
		if _, err := g.run(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}"); err == nil {
			rev = "refs/heads/" + branch
		}
	}
	args := []string{"rev-list", "-1"}
	if !at.IsZero() {
		args = append(args, "--before="+strconv.FormatInt(at.Unix(), 10))
	}
	out, err := g.run(ctx, append(args, rev, "--")...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// lastChange is the commit at HEAD that last changed path ("" when none).
func (g gitReader) lastChange(ctx context.Context, path string) string {
	out, err := g.run(ctx, "log", "-1", "--format=%H", "HEAD", "--", path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// docGlobs are the documents the fallback search looks at (what the index calls documents).
var docGlobs = []string{"*.md", "*.markdown", "*.mdx", "*.txt"}

// grep lists the documents at commit that hold any of words (whole words, any case), by path, at most limit.
func (g gitReader) grep(ctx context.Context, commit string, words []string, limit int) []string {
	if commit == "" || len(words) == 0 {
		return nil
	}
	args := []string{"grep", "-l", "-i", "-w", "-F", "-I"}
	for _, w := range words {
		args = append(args, "-e", w)
	}
	args = append(args, commit, "--")
	out, err := g.run(ctx, append(args, docGlobs...)...)
	if err != nil {
		return nil // exit 1: no match
	}
	var paths []string
	for l := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if _, p, ok := strings.Cut(l, ":"); ok && p != "" {
			paths = append(paths, p)
		}
		if len(paths) >= limit {
			break
		}
	}
	return paths
}
