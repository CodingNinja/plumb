package discovery

import (
	"context"
	"path/filepath"
)

// Windows has no login-shell step: defaultShell is never run.
const (
	defaultShell  = "cmd.exe"
	useLoginShell = false
)

// editorNames are the editor CLIs of §10.2 on Windows.
var editorNames = []string{"cursor", "code", "zed", "subl"}

// steps is the §10.2 order after the user setting: the process PATH (git.exe), then Git for Windows' default folder.
// There is no login-shell step.
func (d *Discoverer) steps() []step {
	var fixed []string
	if pf := d.Getenv("ProgramFiles"); pf != "" {
		fixed = append(fixed, filepath.Join(pf, "Git", "cmd", "git.exe"))
	}
	return []step{d.lookPathStep("git.exe"), fixedStep(fixed...)}
}

// gate has nothing to refuse on Windows.
func (d *Discoverer) gate(context.Context, string) bool { return true }

// editorFallbacks are the per-user and per-machine install locations of the editor CLIs.
func editorFallbacks(getenv func(string) string) map[string][]string {
	local, pf := getenv("LOCALAPPDATA"), getenv("ProgramFiles")
	join := func(root string, rel ...string) []string {
		if root == "" {
			return nil
		}
		return []string{filepath.Join(append([]string{root}, rel...)...)}
	}
	return map[string][]string{
		"cursor": join(local, "Programs", "cursor", "resources", "app", "bin", "cursor.cmd"),
		"code": append(join(local, "Programs", "Microsoft VS Code", "bin", "code.cmd"),
			join(pf, "Microsoft VS Code", "bin", "code.cmd")...),
		"zed":  join(local, "Programs", "Zed", "zed.exe"),
		"subl": join(pf, "Sublime Text", "subl.exe"),
	}
}
