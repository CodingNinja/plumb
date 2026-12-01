package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service"
)

// reposEnv is the environment variable behind -repo: a list of paths separated by os.PathListSeparator.
const reposEnv = "PLUMB_REPOS"

// repoList is the repeatable -repo flag.
type repoList []string

func (l *repoList) String() string { return strings.Join(*l, string(os.PathListSeparator)) }

func (l *repoList) Set(v string) error {
	if v == "" {
		return errors.New("empty repository path")
	}
	*l = append(*l, v)
	return nil
}

// repoPaths layers the repositories to register (AM1 §12 S32): any -repo flag replaces $PLUMB_REPOS entirely.
func repoPaths(flagged repoList, env string) []string {
	if len(flagged) > 0 {
		return flagged
	}
	var out []string
	for p := range strings.SplitSeq(env, string(os.PathListSeparator)) {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// resolvePath is path made absolute with symlinks resolved as far as it exists, so a directory that is not created
// yet (a fresh data directory) still compares correctly.
func resolvePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rest := ""
	for p := abs; ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(real, rest), nil
		}
		if filepath.Dir(p) == p {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

// within reports whether path is root or lies below it.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// checkDataDir refuses a repository that contains the data directory (the daemon's own databases would show up as
// changes in the repository) and a repository that lies inside the data directory.
func checkDataDir(dataDir string, repos []string) error {
	data, err := resolvePath(dataDir)
	if err != nil {
		return err
	}
	for _, r := range repos {
		root, err := resolvePath(r)
		if err != nil {
			return err
		}
		if within(root, data) {
			return fmt.Errorf("the data directory %s is inside the repository %s: choose a data directory outside it", data, root)
		}
		if within(data, root) {
			return fmt.Errorf("the repository %s is inside the data directory %s: choose a repository outside it", root, data)
		}
	}
	return nil
}

// standalone is the daemon runtime and service catalogue of -mode standalone.
type standalone struct {
	d *daemon.Daemon
}

// openStandalone opens the data directory, registers the repositories and returns the session config serving them.
// Registering starts each repository's indexing in the background; it does not wait for it.
func openStandalone(ctx context.Context, logger *slog.Logger, dataDir string, repos []string, base *session.Config, settings []string, level *slog.LevelVar) (*standalone, session.Config, error) {
	d, err := daemon.Open(ctx, daemon.Config{
		DataDir: dataDir, Logger: logger, Watch: daemon.Live(daemon.LiveOptions{}), SettingFlags: settings, LogLevel: level,
	})
	if err != nil {
		return nil, session.Config{}, err
	}
	s := &standalone{d: d}
	for _, r := range repos {
		if _, err := d.Register(ctx, r); err != nil {
			return nil, session.Config{}, errors.Join(fmt.Errorf("register %s: %w", r, err), d.Close())
		}
	}
	cat, err := service.Build(d)
	if err != nil {
		return nil, session.Config{}, errors.Join(fmt.Errorf("service catalogue: %w", err), d.Close())
	}
	return s, service.SessionConfig(base, cat), nil
}

// close stops the daemon: repositories first, then the stores.
func (s *standalone) close() error { return s.d.Close() }

// defineStandalone adds the standalone flags.
func defineStandalone(flags *flag.FlagSet, repos *repoList) {
	flags.Var(repos, "repo", "standalone: register this repository (repeatable; default $"+reposEnv+", a path list)")
}
