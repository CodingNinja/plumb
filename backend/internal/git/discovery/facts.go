package discovery

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

// factsTimeout bounds each facts command; they read refs and config only.
const factsTimeout = 15 * time.Second

// FactsReader reads the repository-wide git facts of §9.2 through a contract.Runner. It runs only rev-parse,
// config --get-regexp, symbolic-ref, show-ref and rev-list over commits: none of them reads a blob, so none can start
// a lazy fetch (and the runner sets GIT_NO_LAZY_FETCH=1 regardless).
type FactsReader struct {
	runner contract.Runner
}

// NewFactsReader returns a reader that runs git through r.
func NewFactsReader(r contract.Runner) *FactsReader { return &FactsReader{runner: r} }

// factsConfigPattern selects the config keys the facts need. git lower-cases section and variable names, not the
// remote name.
const factsConfigPattern = `^(extensions\.partialclone|remote\..*\.promisor|core\.sparsecheckout|core\.bare)$`

// Read returns the facts of the repository that dir (an absolute path to a worktree, or to a bare repository) belongs
// to. WorktreeRoot is the main worktree when there is one (the parent of a `.git` common dir), else dir's own top
// level, else the common dir of a bare repository. RootCommit is zero in a shallow repository (its boundary commit is
// not the root; decisions/m2-go-07-facts-choices.md), in an unborn one and when HEAD has no commit.
func (f *FactsReader) Read(ctx context.Context, dir string) (repo.Facts, error) {
	out, err := f.run(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir", "--show-object-format", "--is-shallow-repository")
	if err != nil {
		return repo.Facts{}, err
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 3 {
		return repo.Facts{}, fmt.Errorf("git rev-parse: expected 3 lines, got %d", len(lines))
	}
	facts := repo.Facts{CommonDir: filepath.Clean(lines[0]), ObjectFormat: repo.ObjectFormat(lines[1]), Shallow: lines[2] == "true"}
	if !facts.ObjectFormat.Valid() {
		return repo.Facts{}, fmt.Errorf("git rev-parse --show-object-format: unknown format %q", lines[1])
	}

	toplevel, err := f.toplevel(ctx, dir)
	if err != nil {
		return repo.Facts{}, err
	}
	switch {
	case filepath.Base(facts.CommonDir) == ".git":
		facts.WorktreeRoot = filepath.Dir(facts.CommonDir)
	case toplevel != "":
		facts.WorktreeRoot = toplevel
	default:
		facts.WorktreeRoot = facts.CommonDir
	}

	if err := f.config(ctx, dir, &facts); err != nil {
		return repo.Facts{}, err
	}
	if facts.DefaultRef, err = f.defaultRef(ctx, dir); err != nil {
		return repo.Facts{}, err
	}
	if !facts.Shallow {
		if facts.RootCommit, err = f.rootCommit(ctx, dir); err != nil {
			return repo.Facts{}, err
		}
	}
	return facts, nil
}

// run runs one read-only command and returns stdout.
func (f *FactsReader) run(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := f.runner.Run(ctx, contract.Invocation{Worktree: dir, Args: args, Timeout: factsTimeout, Lane: contract.P1})
	if err != nil {
		return "", err
	}
	return string(out.Stdout), nil
}

// exitCode returns the exit code of a git failure, or -1 when err is not one.
func exitCode(err error) int {
	if exit, ok := errors.AsType[*contract.ExitError](err); ok {
		return exit.Code
	}
	return -1
}

// toplevel is `rev-parse --show-toplevel`; "" inside a bare repository or a .git directory, where git refuses.
func (f *FactsReader) toplevel(ctx context.Context, dir string) (string, error) {
	out, err := f.run(ctx, dir, "rev-parse", "--path-format=absolute", "--show-toplevel")
	if err != nil {
		if exitCode(err) > 0 {
			return "", nil
		}
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(out)), nil
}

// config fills the partial-clone, promisor and sparse facts.
func (f *FactsReader) config(ctx context.Context, dir string, facts *repo.Facts) error {
	out, err := f.run(ctx, dir, "config", "--get-regexp", factsConfigPattern)
	if err != nil {
		if exitCode(err) == 1 { // no key matched
			return nil
		}
		return err
	}
	var promisors []string
	for line := range strings.Lines(out) {
		key, value, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		switch {
		case key == "extensions.partialclone":
			facts.PartialClone = true
			if value != "" {
				promisors = append(promisors, value)
			}
		case key == "core.sparsecheckout":
			facts.Sparse = configTrue(value)
		case strings.HasPrefix(key, "remote.") && strings.HasSuffix(key, ".promisor"):
			if configTrue(value) {
				promisors = append(promisors, strings.TrimSuffix(strings.TrimPrefix(key, "remote."), ".promisor"))
			}
		}
	}
	slices.Sort(promisors)
	facts.PromisorRemotes = slices.Compact(promisors)
	facts.PartialClone = facts.PartialClone || len(facts.PromisorRemotes) > 0
	return nil
}

// configTrue reads a git boolean as `config --get-regexp` prints it; a key without a value means true.
func configTrue(value string) bool {
	switch strings.ToLower(value) {
	case "", "true", "yes", "on", "1":
		return true
	default:
		return false
	}
}

// defaultRef is the target of refs/remotes/origin/HEAD when it exists locally, else the first of refs/heads/main,
// master and trunk that exists. show-ref --verify only reads the ref, never an object.
func (f *FactsReader) defaultRef(ctx context.Context, dir string) (string, error) {
	out, err := f.run(ctx, dir, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil && exitCode(err) <= 0 {
		return "", err
	}
	candidates := []string{"refs/heads/main", "refs/heads/master", "refs/heads/trunk"}
	if err == nil {
		candidates = slices.Insert(candidates, 0, strings.TrimSpace(out))
	}
	for _, ref := range candidates {
		ok, err := f.refExists(ctx, dir, ref)
		if err != nil {
			return "", err
		}
		if ok {
			return ref, nil
		}
	}
	return "", nil
}

func (f *FactsReader) refExists(ctx context.Context, dir, ref string) (bool, error) {
	_, err := f.run(ctx, dir, "show-ref", "--verify", "--quiet", ref)
	if err == nil {
		return true, nil
	}
	if exitCode(err) > 0 {
		return false, nil
	}
	return false, err
}

// rootCommit is the smallest object id among the root commits reachable from HEAD, so the answer does not change as
// more history appears. An unborn HEAD gives the zero value.
func (f *FactsReader) rootCommit(ctx context.Context, dir string) (core.ObjectID, error) {
	out, err := f.run(ctx, dir, "rev-list", "--max-parents=0", "HEAD")
	if err != nil {
		if exitCode(err) > 0 {
			return core.ObjectID{}, nil
		}
		return core.ObjectID{}, err
	}
	var root core.ObjectID
	for line := range strings.Lines(out) {
		oid, err := core.ParseObjectID(strings.TrimSpace(line))
		if err != nil {
			return core.ObjectID{}, fmt.Errorf("git rev-list: %w", err)
		}
		if root.IsZero() || oid.Compare(root) < 0 {
			root = oid
		}
	}
	return root, nil
}
