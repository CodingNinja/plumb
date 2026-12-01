package discovery

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/git/contract"
)

// xcodeGit is the git that ships with Xcode, probed too when it is new enough (V31).
const xcodeGit = "/Applications/Xcode.app/Contents/Developer/usr/bin/git"

func probeAndLog(t *testing.T, exe contract.Executable) ProbeResult {
	t.Helper()
	res := RunLazyFetchProbe(t.Context(), exe)
	t.Logf("V31 probe git %s at %s: cat-file=%v batch-check=%v batch-command=%v -> %s (err %q)",
		exe.Version, exe.Path, res.CatFile, res.BatchCheck, res.BatchCommand, res.Guard, res.Err)
	if res.Err != "" {
		t.Fatalf("probe did not complete: %s", res.Err)
	}
	if got := res.CatFile && res.BatchCheck && res.BatchCommand; got != (res.Guard == GuardEnvHonoured) {
		t.Errorf("guard %s does not follow the three forms: %+v", res.Guard, res)
	}
	return res
}

func TestLazyFetchProbeOnTheGitOnPath(t *testing.T) {
	t.Parallel()
	exe := gitOnPath(t)
	res := probeAndLog(t, exe)
	// V31 evidence: 2.40.1 does not honour GIT_NO_LAZY_FETCH, so the guard there is presence-only.
	if exe.Version.Major == 2 && exe.Version.Minor == 40 && res.Guard != GuardPresenceOnly {
		t.Errorf("git %s: guard = %s, want presence_only", exe.Version, res.Guard)
	}
	if exe.Version.Compare(contract.Version{Major: 2, Minor: 50}) >= 0 && res.Guard != GuardEnvHonoured {
		t.Errorf("git %s: guard = %s, want env_honoured", exe.Version, res.Guard)
	}
}

func TestLazyFetchProbeOnXcodeGit(t *testing.T) {
	t.Parallel()
	gitOnPath(t) // unix only
	out, err := ProcessCommands{}.Run(t.Context(), xcodeGit, "--version")
	if err != nil || out.ExitCode != 0 {
		t.Skip("no Xcode git")
	}
	v, err := contract.ParseVersion(out.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	exe := contract.Executable{Path: xcodeGit, Version: v}
	if !exe.MeetsRecommended() {
		t.Skipf("Xcode git %s is older than %s", v, contract.Recommended)
	}
	res := probeAndLog(t, exe)
	if v.Compare(contract.Version{Major: 2, Minor: 50}) >= 0 && res.Guard != GuardEnvHonoured {
		t.Errorf("git %s: guard = %s, want env_honoured", v, res.Guard)
	}
}

func TestLazyFetchProbeFailsSafe(t *testing.T) {
	t.Parallel()
	res := RunLazyFetchProbe(t.Context(), contract.Executable{Path: filepath.Join(t.TempDir(), "no-such-git"), Version: contract.Recommended})
	if res.Guard != GuardPresenceOnly || res.Err == "" || res.CatFile || res.BatchCheck || res.BatchCommand {
		t.Errorf("probe of a missing git = %+v, want presence_only with an error", res)
	}
}

func TestLazyFetchProbeLeavesNothingBehind(t *testing.T) {
	exe := gitOnPath(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	probeAndLog(t, exe)
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) != 0 {
		t.Errorf("temp directory after the probe: %v, %v", entries, err)
	}
}
