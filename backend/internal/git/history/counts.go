package history

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

// BigFileBytes is the size above which git treats a blob as binary for line counts (core.bigFileThreshold) and
// counts nothing, without reading it: the same 2 MiB past which the adapters read a file as source-only. The
// changed file is then listed with nil counts, like any binary file.
const BigFileBytes = 2 << 20

// Limits of one counting command. The attributes file lists one line per skipped path and git matches it linearly
// for every changed file, so a batch stops growing at maxSkipPaths distinct paths (a single commit may exceed it).
const (
	maxSkipPaths    = 3000
	maxBatchCommits = 500
)

// LineCounter counts the lines added and deleted by the files of chosen commits against their first parent, with
// `git log --no-walk --numstat -M50%`, but never reads the files the caller says are not used: those get `-diff`
// from an attributes file that git reads from its standard input (core.attributesFile=/dev/stdin; no file is
// written anywhere), so git reports them as binary (`-`) without diffing their content. A repository's own .gitattributes takes
// precedence over it, so a file it marks binary or -diff is also uncounted. It never fetches and never writes to
// the repository.
//
// Why attributes and not a pathspec: a pathspec of a few hundred literal paths made the same command 1.5 to 2 times
// slower on a 2,000-commit history (git matches every tree entry against it); the attributes file costs nothing
// measurable.
type LineCounter struct {
	runner   contract.Runner
	worktree string
	disabled bool
}

// NewLineCounter returns a counter for the repository at worktree (an absolute path). In a partial clone it counts nothing: numstat reads
// blobs, which git 2.40 would fetch lazily (V49).
func NewLineCounter(runner contract.Runner, worktree string, partialClone bool) *LineCounter {
	return &LineCounter{runner: runner, worktree: worktree, disabled: partialClone}
}

// CommitChanges names one commit to count and the paths changed by it whose content must not be read (their kind is
// not one the index keeps line counts for).
type CommitChanges struct {
	Commit core.ObjectID
	Skip   []core.RepoPath
}

// Count returns, for each commit, every change git reports with its LinesAdded and LinesDeleted (Path only; nil for
// a binary, oversized or skipped file). The caller picks the rows it wants. Pass the commits in history order, so
// that git finds neighbouring trees and their delta bases in its caches. A commit with no change is absent from the
// result.
func (c *LineCounter) Count(ctx context.Context, commits []CommitChanges) (map[core.ObjectID][]repo.FileChange, error) {
	if c.disabled || len(commits) == 0 {
		return nil, nil
	}
	found := map[core.ObjectID]map[string]counts{}
	for _, b := range batches(commits) {
		if err := c.run(ctx, &b, found); err != nil {
			return nil, err
		}
	}
	result := make(map[core.ObjectID][]repo.FileChange, len(found))
	for oid, byPath := range found {
		for _, path := range slices.Sorted(maps.Keys(byPath)) {
			p, err := core.ParseRepoPath(path)
			if err != nil {
				return nil, malformed("diff-tree", "numstat path: %v", err)
			}
			n := byPath[path]
			result[oid] = append(result[oid], repo.FileChange{Path: p, LinesAdded: n.added, LinesDeleted: n.deleted})
		}
	}
	return result, nil
}

// batch is one command: the commits it reads and the paths its attributes file skips.
type batch struct {
	commits []core.ObjectID
	skip    map[string]struct{}
}

// batches groups the commits, in order, so that no command skips more than maxSkipPaths distinct paths (unless one
// commit alone does) or reads more than maxBatchCommits commits.
func batches(commits []CommitChanges) []batch {
	var out []batch
	cur := batch{skip: map[string]struct{}{}}
	for _, w := range commits {
		fresh := 0
		for _, p := range w.Skip {
			if _, dup := cur.skip[p.String()]; !dup {
				fresh++
			}
		}
		if len(cur.commits) > 0 && (len(cur.commits) >= maxBatchCommits || len(cur.skip)+fresh > maxSkipPaths) {
			out = append(out, cur)
			cur = batch{skip: map[string]struct{}{}}
		}
		cur.commits = append(cur.commits, w.Commit)
		for _, p := range w.Skip {
			cur.skip[p.String()] = struct{}{}
		}
	}
	if len(cur.commits) > 0 {
		out = append(out, cur)
	}
	return out
}

// attributeLine is the attributes line that turns diffing off for exactly path, from the repository root: the path
// is escaped for glob syntax, then C-quoted, because attribute lines are split on white space.
func attributeLine(path string) string {
	var glob strings.Builder
	glob.WriteByte('/')
	for _, r := range path {
		if strings.ContainsRune(`*?[\`, r) {
			glob.WriteByte('\\')
		}
		glob.WriteRune(r)
	}
	var quoted strings.Builder
	quoted.WriteByte('"')
	for _, r := range glob.String() {
		switch r {
		case '"', '\\':
			quoted.WriteByte('\\')
			quoted.WriteRune(r)
		case '\n':
			quoted.WriteString(`\n`)
		case '\t':
			quoted.WriteString(`\t`)
		case '\r':
			quoted.WriteString(`\r`)
		default:
			quoted.WriteRune(r)
		}
	}
	quoted.WriteString(`" -diff`)
	return quoted.String()
}

// attributesFromStdin makes git read the attributes file from its standard input, so nothing is written to disk
// (rule 5: only the store, spool and datadir packages write files). The commits then go on the command line.
const attributesFromStdin = "/dev/stdin"

func (c *LineCounter) run(ctx context.Context, b *batch, found map[core.ObjectID]map[string]counts) error {
	config := map[string]string{"core.bigFileThreshold": strconv.Itoa(BigFileBytes)}
	var stdin bytes.Buffer
	if len(b.skip) > 0 {
		config["core.attributesFile"] = attributesFromStdin
		for _, p := range slices.Sorted(maps.Keys(b.skip)) {
			stdin.WriteString(attributeLine(p) + "\n")
		}
	}
	args := []string{
		"log", "--no-walk=unsorted", "-z", "--numstat", "-M50%", "--diff-merges=first-parent", "--no-ext-diff",
		"--no-textconv", "--format=%x01%H",
	}
	for _, oid := range b.commits {
		args = append(args, oid.String())
	}
	inv := contract.Invocation{Worktree: c.worktree, Args: append(args, "--"), Stdin: stdin.Bytes(), Lane: contract.P3, Config: config}
	var (
		commit  core.ObjectID
		section *diffSection
	)
	closeSection := func() error {
		if section == nil {
			return nil
		}
		if !section.atBoundary() {
			return malformed("log", "output ended inside an entry")
		}
		if len(section.lines) > 0 {
			if found[commit] == nil {
				found[commit] = map[string]counts{}
			}
			maps.Copy(found[commit], section.lines)
		}
		section = nil
		return nil
	}
	for record, err := range c.runner.Records(ctx, inv, 0) {
		if err != nil {
			return err
		}
		if section == nil || section.atBoundary() && len(record) > 0 && record[0] == 0x01 {
			if err := closeSection(); err != nil {
				return err
			}
			oid, err := core.ParseObjectID(string(bytes.TrimPrefix(record, []byte{0x01})))
			if err != nil {
				return malformed("log", "commit header %q: %v", clip(record), err)
			}
			commit, section = oid, newDiffSection("log")
			continue
		}
		if err := section.push(record); err != nil {
			return err
		}
	}
	return closeSection()
}
