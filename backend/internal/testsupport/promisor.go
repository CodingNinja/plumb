package testsupport

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// InstallLoggingPromisor points the promisor remote of clone (a sandbox copy)
// at origin (also a copy) and sets remote.<name>.uploadpack, in the COPY, to a
// script that appends one line to the returned log and exits 1. Any lazy fetch
// or other contact with the promisor therefore fails and leaves a line in the
// log: the zero-access audit (APP_DESIGN §15.3 #11) asserts the log is absent
// or empty. The log and script live next to clone, in the sandbox.
func InstallLoggingPromisor(t testing.TB, clone, origin string) (logPath string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("logging promisor needs sh")
	}
	listing := ScratchGitRun(t, clone, "config", "--get-regexp", `^remote\..*\.promisor$`)
	var remotes []string
	for line := range strings.SplitSeq(listing.Stdout, "\n") {
		key, value, ok := strings.Cut(line, " ")
		if ok && value == "true" {
			remotes = append(remotes, strings.TrimSuffix(strings.TrimPrefix(key, "remote."), ".promisor"))
		}
	}
	if len(remotes) == 0 {
		t.Fatalf("%s has no remote.<name>.promisor=true", clone)
	}
	sort.Strings(remotes)
	remote := remotes[0]

	dir := filepath.Dir(clone)
	logPath = filepath.Join(dir, fmt.Sprintf("promisor-%s-access.log", remote))
	script := filepath.Join(dir, fmt.Sprintf("promisor-%s-uploadpack.sh", remote))
	body := fmt.Sprintf("#!/bin/sh\necho \"upload-pack $*\" >> '%s'\nexit 1\n", logPath)
	writeExecutable(t, script, body)
	ScratchGit(t, clone, "config", "remote."+remote+".url", "file://"+filepath.ToSlash(origin))
	ScratchGit(t, clone, "config", "remote."+remote+".uploadpack", script)
	return logPath
}
