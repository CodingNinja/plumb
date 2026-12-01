package discovery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/runner"
)

// Guard is how Plumb protects a partial clone from lazy fetch, decided by the probe (§10.2, V31).
type Guard string

// The guard modes.
const (
	// GuardEnvHonoured: GIT_NO_LAZY_FETCH=1 keeps git away from the promisor for every form Plumb uses, so historical
	// blobs may be asked for and a missing one fails locally.
	GuardEnvHonoured Guard = "env_honoured"
	// GuardPresenceOnly: the flag is not (fully) honoured; in partial clones Plumb reads only blobs that
	// `cat-file --batch-check --batch-all-objects` lists as present (and working-tree files).
	GuardPresenceOnly Guard = "presence_only"
)

// ProbeResult is the V31 probe's answer for one git binary. A form is true when git left the promisor alone.
type ProbeResult struct {
	Version      contract.Version
	CatFile      bool // cat-file -p <oid>
	BatchCheck   bool // cat-file --batch-check
	BatchCommand bool // cat-file --batch-command
	Guard        Guard
	// Err is set when the probe could not complete; Guard is then GuardPresenceOnly.
	Err string
}

// probeSetupTimeout bounds each setup command; probeAskTimeout bounds each request that goes through the runner.
const (
	probeSetupTimeout = 30 * time.Second
	probeAskTimeout   = 30 * time.Second
)

// RunLazyFetchProbe measures whether exe honours GIT_NO_LAZY_FETCH (V31). In a temp directory of its own it builds a
// two-commit origin and a `--filter=blob:none` file:// clone whose promisor upload-pack writes a marker file, then asks
// the clone, through the runner with its full contract (the env var set), for the blob that only commit 1 had. A form
// is honoured when the marker stays untouched. Everything stays on this machine: no network. Any failure gives
// GuardPresenceOnly with Err set, the safe default.
func RunLazyFetchProbe(ctx context.Context, exe contract.Executable) ProbeResult {
	res := ProbeResult{Version: exe.Version, Guard: GuardPresenceOnly}
	if err := probe(ctx, exe, &res); err != nil {
		res.CatFile, res.BatchCheck, res.BatchCommand = false, false, false
		res.Guard = GuardPresenceOnly
		res.Err = err.Error()
		return res
	}
	if res.CatFile && res.BatchCheck && res.BatchCommand {
		res.Guard = GuardEnvHonoured
	}
	return res
}

func probe(ctx context.Context, exe contract.Executable, res *ProbeResult) error {
	//plumblint:ignore repowrite the probe works only in its own os.MkdirTemp directory, never in a user repository
	dir, err := os.MkdirTemp("", "plumb-v31-probe-")
	if err != nil {
		return err
	}
	defer func() {
		//plumblint:ignore repowrite removes the probe's own temp directory
		_ = os.RemoveAll(dir)
	}()
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return err
	}
	env := probeEnv(dir)
	pg := probeGit{exe: exe.Path, env: env, root: dir}

	origin, clone := filepath.Join(dir, "origin"), filepath.Join(dir, "clone")
	marker := filepath.Join(dir, "marker")
	script := filepath.Join(dir, "uploadpack.sh")
	if err := pg.run(ctx, dir, "init", "-q", "-b", "main", origin); err != nil {
		return err
	}
	if err := pg.run(ctx, origin, "config", "uploadpack.allowFilter", "true"); err != nil {
		return err
	}
	blob, err := pg.commitFile(ctx, origin, "first\n")
	if err != nil {
		return err
	}
	if _, err := pg.commitFile(ctx, origin, "second\n"); err != nil {
		return err
	}
	if err := pg.run(ctx, dir, "clone", "-q", "--no-checkout", "--filter=blob:none", "file://"+filepath.ToSlash(origin), clone); err != nil {
		return err
	}
	// Setup done: the blob must be absent from the clone, or the probe would measure nothing.
	listing, err := pg.output(ctx, clone, "cat-file", "--batch-all-objects", "--batch-check")
	if err != nil {
		return err
	}
	if strings.Contains(listing, blob) {
		return errors.New("probe clone already holds the historical blob")
	}
	body := "#!/bin/sh\necho touched >> '" + filepath.ToSlash(marker) + "'\nexit 1\n"
	//plumblint:ignore repowrite writes the probe's uploadpack stub inside its own temp directory
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil { //nolint:gosec // G306: the stub must be executable; it lives in the probe's temp directory.
		return err
	}
	if err := pg.run(ctx, clone, "config", "remote.origin.uploadpack", "'"+filepath.ToSlash(script)+"'"); err != nil {
		return err
	}

	pool, err := runner.NewPool(runner.Config{Git: exe, Environ: func() []string { return env }})
	if err != nil {
		return err
	}
	rn := pool.ForRepo()
	ask := func(args []string, stdin string) (touched bool, err error) {
		//plumblint:ignore repowrite resets the marker inside the probe's temp directory
		if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		inv := contract.Invocation{Worktree: clone, Args: args, Timeout: probeAskTimeout, Lane: contract.P3}
		if stdin != "" {
			inv.Stdin = []byte(stdin)
		}
		_, runErr := rn.Run(ctx, inv)
		var exit *contract.ExitError
		if runErr != nil && !errors.As(runErr, &exit) {
			return false, fmt.Errorf("git %s: %w", strings.Join(args, " "), runErr)
		}
		if _, err := os.Stat(marker); err == nil {
			return true, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		return false, nil
	}
	touched, err := ask([]string{"cat-file", "-p", blob}, "")
	if err != nil {
		return err
	}
	res.CatFile = !touched
	if touched, err = ask([]string{"cat-file", "--batch-check"}, blob+"\n"); err != nil {
		return err
	}
	res.BatchCheck = !touched
	if touched, err = ask([]string{"cat-file", "--batch-command"}, "info "+blob+"\n"); err != nil {
		return err
	}
	res.BatchCommand = !touched
	return nil
}

// probeEnv isolates the probe's git from the user's config: no system or global config, a private HOME.
func probeEnv(dir string) []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0",
	}
}

// probeGit is the probe-only exec path for the setup commands (init, commit, clone, config), which are not read-only
// and so cannot go through the runner's allowlist. It runs git only with the working directory inside the probe's own
// temp directory root and writes nothing anywhere else.
type probeGit struct {
	exe  string
	env  []string
	root string
}

func (p probeGit) output(ctx context.Context, dir string, args ...string) (string, error) {
	if rel, err := filepath.Rel(p.root, dir); err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("probe command outside its temp directory: %s", dir)
	}
	ctx, cancel := context.WithTimeout(ctx, probeSetupTimeout)
	defer cancel()
	identity := []string{"-c", "user.name=probe", "-c", "user.email=probe@example.invalid", "-c", "commit.gpgsign=false"}
	cmd := exec.CommandContext(ctx, p.exe, append(identity, args...)...) //nolint:gosec // G204: the discovered git, probe-controlled arguments
	cmd.Dir, cmd.Env = dir, p.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func (p probeGit) run(ctx context.Context, dir string, args ...string) error {
	_, err := p.output(ctx, dir, args...)
	return err
}

// commitFile writes content to a.txt in the repository at dir, commits it and returns the blob's object id.
func (p probeGit) commitFile(ctx context.Context, dir, content string) (string, error) {
	//plumblint:ignore repowrite writes a file in the probe's own origin repository
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(content), 0o600); err != nil {
		return "", err
	}
	if err := p.run(ctx, dir, "add", "a.txt"); err != nil {
		return "", err
	}
	if err := p.run(ctx, dir, "commit", "-q", "-m", "probe"); err != nil {
		return "", err
	}
	out, err := p.output(ctx, dir, "rev-parse", "HEAD:a.txt")
	return strings.TrimSpace(out), err
}
