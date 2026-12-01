package transcripts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Resolutions of a context read (activity.context_reads.resolution).
const (
	// ResolutionHookOID: the PostToolUse Read hook recorded the file's content when it was read (exact).
	ResolutionHookOID = "hook_oid"
	// ResolutionRevList: the last commit on the session's branch before the read that changed the file.
	ResolutionRevList = "rev_list_before"
	// ResolutionUnknown: the file was outside the repository, not committed then, or git could not tell.
	ResolutionUnknown = "working_tree_unknown"
)

// Revision is what a read saw: the commit and the file's blob at that commit.
type Revision struct {
	Commit     string // the last commit before the read that changed the file
	Blob       string // the file's blob OID at Commit; empty when the file did not exist there
	Resolution string
}

// Git resolves revisions with read-only git commands in one repository folder.
type Git struct {
	Dir string // the repository (or one of its worktrees)
}

func (g Git) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", g.Dir}, args...)...) //nolint:gosec // G204: fixed read-only subcommands; paths after --
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("transcripts: git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// tip is the commit the session's branch points at now, else HEAD's; "" when the repository has no commits.
func (g Git) tip(ctx context.Context, branch string) string {
	if branch != "" && !strings.HasPrefix(branch, "-") {
		if out, err := g.run(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}"); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	out, err := g.run(ctx, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// pathCommit is one commit that changed a path: its committer time and the path's blob after it ("" if deleted,
// "?" when git did not say, a merge).
type pathCommit struct {
	commit string
	at     int64
	blob   string
}

// history is every commit on tip that changed path, newest first (git log order, as `git rev-list -1 --before`
// walks it), in one git process.
func (g Git) history(ctx context.Context, tip, path string) ([]pathCommit, error) {
	out, err := g.run(ctx, "log", "--format=%x00%H %ct", "--raw", "--no-abbrev", "--no-renames", tip, "--", path)
	if err != nil {
		return nil, err
	}
	var hs []pathCommit
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "\x00"):
			f := strings.Fields(line[1:])
			if len(f) != 2 {
				continue
			}
			at, _ := strconv.ParseInt(f[1], 10, 64)
			hs = append(hs, pathCommit{commit: f[0], at: at, blob: "?"})
		case strings.HasPrefix(line, ":") && len(hs) > 0:
			// :100644 100644 <old> <new> M\t<path>
			meta, _, _ := strings.Cut(line, "\t")
			f := strings.Fields(meta)
			if len(f) >= 5 {
				blob := f[3]
				if strings.Trim(blob, "0") == "" {
					blob = ""
				}
				hs[len(hs)-1].blob = blob
			}
		}
	}
	return hs, nil
}

// ResolveReads finds each read's revision at read time: `git rev-list -1 --before=<at> <branch> -- <path>` and the path's blob
// there. rel is the repository-relative path; branch the session's branch (HEAD when it no longer exists). A read
// with no time, or of a file with no commit before it, is ResolutionUnknown.
func (g Git) ResolveReads(ctx context.Context, branch string, reads []RelRead) ([]Revision, error) {
	out := make([]Revision, len(reads))
	for i := range out {
		out[i].Resolution = ResolutionUnknown
	}
	tip := g.tip(ctx, branch)
	if tip == "" {
		return out, nil
	}
	hist := map[string][]pathCommit{}
	for i, r := range reads {
		if r.Rel == "" || r.At.IsZero() {
			continue
		}
		hs, ok := hist[r.Rel]
		if !ok {
			var err error
			if hs, err = g.history(ctx, tip, r.Rel); err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				hs = nil
			}
			hist[r.Rel] = hs
		}
		for _, h := range hs {
			if h.at > r.At.Unix() {
				continue
			}
			blob := h.blob
			if blob == "?" {
				blob = g.blobAt(ctx, h.commit, r.Rel)
			}
			if blob != "" {
				out[i] = Revision{Commit: h.commit, Blob: blob, Resolution: ResolutionRevList}
			}
			break
		}
	}
	return out, nil
}

func (g Git) blobAt(ctx context.Context, commit, rel string) string {
	b, err := g.run(ctx, "rev-parse", "--verify", "--quiet", commit+":"+rel)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Current is the repository's HEAD now and the blob of each path at HEAD (missing when the path is not there): what
// a review compares each read against ("current: 9c11ab2").
func (g Git) Current(ctx context.Context, rels []string) (head string, blobs map[string]string, err error) {
	blobs = map[string]string{}
	b, err := g.run(ctx, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return "", blobs, errors.New("transcripts: the repository has no commits")
	}
	head = strings.TrimSpace(string(b))
	if len(rels) == 0 {
		return head, blobs, nil
	}
	out, err := g.run(ctx, append([]string{"ls-tree", "-z", head, "--"}, rels...)...)
	if err != nil {
		return head, blobs, err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if ok && len(f) == 3 && f[1] == "blob" {
			blobs[path] = f[2]
		}
	}
	return head, blobs, nil
}

// RelRead is a read with its repository-relative path ("" when the file is outside the repository).
type RelRead struct {
	Rel string
	At  time.Time
}

// RelPath is p relative to the repository: p as the agent wrote it, inside root (the repository now) or cwd (the
// folder the session ran in, which may be a path on another machine or a worktree). "" when p is outside both.
func RelPath(p, root, cwd string) string {
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		if cwd == "" && root == "" {
			return ""
		}
		p = filepath.Join(cmpOr(cwd, root), p)
	}
	p = filepath.Clean(p)
	for _, base := range []string{root, cwd} {
		if base == "" {
			continue
		}
		rel, err := filepath.Rel(filepath.Clean(base), p)
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, "../") {
			return filepath.ToSlash(rel)
		}
	}
	return ""
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Worktrees are the folders of the repository's other worktrees (`git worktree list`), where sessions may also
// have run.
func (g Git) Worktrees(ctx context.Context) ([]string, error) {
	out, err := g.run(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, f := range strings.Split(string(out), "\x00") {
		if p, ok := strings.CutPrefix(f, "worktree "); ok && filepath.Clean(p) != filepath.Clean(g.Dir) {
			dirs = append(dirs, p)
		}
	}
	return dirs, nil
}
