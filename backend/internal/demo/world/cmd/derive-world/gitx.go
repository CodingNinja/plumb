package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

// gitRepo runs read-only git commands in one repository. The only subcommands it accepts are log, ls-tree,
// show and `worktree list`; the environment forbids optional locks and lazy fetches, so git never writes and
// never touches the network.
type gitRepo struct {
	dir string
}

var errGitForbidden = errors.New("git subcommand is not allowed (read-only tool)")

func (g gitRepo) run(ctx context.Context, args ...string) ([]byte, error) {
	if len(args) == 0 {
		return nil, errGitForbidden
	}
	switch args[0] {
	case "log", "ls-tree", "show":
	case "worktree":
		if len(args) < 2 || args[1] != "list" {
			return nil, fmt.Errorf("%w: %v", errGitForbidden, args)
		}
	default:
		return nil, fmt.Errorf("%w: %v", errGitForbidden, args)
	}
	full := append([]string{"-C", g.dir, "-c", "core.quotepath=off", "-c", "core.pager=cat", "--no-pager"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...) //nolint:gosec // G204: the subcommand is checked against a read-only allowlist above
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.Bytes(), nil
}

// commit is one parsed commit with the files it changed.
type commit struct {
	Hash    string
	Parents []string
	At      time.Time
	Author  string
	Subject string
	Agent   string // the Co-Authored-By agent, if any
	Refs    []string
	Changes []fileChange
}

type fileChange struct {
	Status string // A, M, D, R
	Path   string
	From   string
}

const (
	fieldSep  = "\x1f"
	recordSep = "\x01"
)

// readLog returns every commit of every ref, newest first, with name-status changes (renames detected).
func (g gitRepo) readLog(ctx context.Context) ([]commit, error) {
	format := recordSep + "%H" + fieldSep + "%P" + fieldSep + "%aI" + fieldSep + "%an" + fieldSep + "%s" + fieldSep +
		"%(trailers:key=Co-Authored-By,valueonly,separator=%x2c)" + fieldSep + "%D"
	out, err := g.run(ctx, "log", "--all", "--date-order", "-M50%", "--name-status", "--format="+format)
	if err != nil {
		return nil, err
	}
	var commits []commit
	for _, rec := range strings.Split(string(out), recordSep)[1:] {
		head, body, _ := strings.Cut(rec, "\n")
		f := strings.Split(head, fieldSep)
		if len(f) != 7 {
			return nil, fmt.Errorf("unexpected log record %q", head)
		}
		at, err := time.Parse(time.RFC3339, f[2])
		if err != nil {
			return nil, fmt.Errorf("commit %s date: %w", f[0], err)
		}
		c := commit{Hash: f[0], At: at.UTC(), Author: f[3], Subject: f[4]}
		if f[1] != "" {
			c.Parents = strings.Split(f[1], " ")
		}
		if t := strings.TrimSpace(f[5]); t != "" {
			c.Agent = agentName(t)
		}
		for r := range strings.SplitSeq(f[6], ", ") {
			if r = strings.TrimSpace(r); r != "" {
				c.Refs = append(c.Refs, r)
			}
		}
		for line := range strings.SplitSeq(strings.TrimSpace(body), "\n") {
			if line == "" {
				continue
			}
			cols := strings.Split(line, "\t")
			switch {
			case strings.HasPrefix(cols[0], "R") && len(cols) == 3:
				c.Changes = append(c.Changes, fileChange{Status: "R", From: cols[1], Path: cols[2]})
			case len(cols) == 2:
				c.Changes = append(c.Changes, fileChange{Status: cols[0][:1], Path: cols[1]})
			}
		}
		commits = append(commits, c)
	}
	return commits, nil
}

func agentName(trailer string) string {
	t := strings.ToLower(trailer)
	switch {
	case strings.Contains(t, "claude"):
		return "Claude Code"
	case strings.Contains(t, "codex"):
		return "Codex"
	case strings.Contains(t, "cursor"):
		return "Cursor"
	}
	return "agent"
}

// treeFiles lists the files of a revision, sorted.
func (g gitRepo) treeFiles(ctx context.Context, rev string) ([]string, error) {
	out, err := g.run(ctx, "ls-tree", "-r", "--name-only", rev)
	if err != nil {
		return nil, err
	}
	var files []string
	for l := range strings.SplitSeq(string(out), "\n") {
		if l != "" {
			files = append(files, l)
		}
	}
	sort.Strings(files)
	return files, nil
}

// show returns the content of path at rev.
func (g gitRepo) show(ctx context.Context, rev, path string) ([]byte, error) {
	return g.run(ctx, "show", rev+":"+path)
}

type worktreeInfo struct {
	Dir    string // base name of the worktree directory
	Head   string
	Branch string
}

// worktrees lists the linked worktrees (not the main one).
func (g gitRepo) worktrees(ctx context.Context) ([]worktreeInfo, error) {
	out, err := g.run(ctx, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var all []worktreeInfo
	for block := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n\n") {
		var w worktreeInfo
		for l := range strings.SplitSeq(block, "\n") {
			k, v, _ := strings.Cut(l, " ")
			switch k {
			case "worktree":
				w.Dir = v[strings.LastIndex(v, "/")+1:]
			case "HEAD":
				w.Head = v
			case "branch":
				w.Branch = strings.TrimPrefix(v, "refs/heads/")
			}
		}
		all = append(all, w)
	}
	if len(all) > 0 {
		all = all[1:]
	}
	return all, nil
}

// reachable returns the set of commits reachable from rev.
func (g gitRepo) reachable(ctx context.Context, rev string) (map[string]bool, error) {
	out, err := g.run(ctx, "log", "--format=%H", rev)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for l := range strings.SplitSeq(string(out), "\n") {
		if l != "" {
			set[l] = true
		}
	}
	return set, nil
}

// showMany returns the content of every path at rev, reading with a few git processes at once. The result does
// not depend on the order they finish in.
func (g gitRepo) showMany(ctx context.Context, rev string, paths []string) (map[string][]byte, error) {
	const workers = 8
	out := make([][]byte, len(paths))
	errs := make([]error, len(paths))
	next := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range next {
				out[i], errs[i] = g.show(ctx, rev, paths[i])
			}
		})
	}
	for i := range paths {
		next <- i
	}
	close(next)
	wg.Wait()
	res := make(map[string][]byte, len(paths))
	for i, p := range paths {
		if errs[i] != nil {
			return nil, errs[i]
		}
		res[p] = out[i]
	}
	return res, nil
}
