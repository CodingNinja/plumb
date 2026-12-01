package discovery

import (
	"context"
	"path/filepath"
)

// defaultShell is used when $SHELL is unset (a GUI app launched by launchd).
const (
	defaultShell  = "/bin/zsh"
	useLoginShell = true
)

// editorNames are the editor CLIs of §10.2 on macOS (xed ships with Xcode).
var editorNames = []string{"cursor", "code", "zed", "xed", "subl"}

// steps is the §10.2 order after the user setting: the login shell, Homebrew (Apple silicon, then Intel), and
// /usr/bin/git only when the command line tools are installed (gate).
func (d *Discoverer) steps() []step {
	return []step{
		d.shellStep(),
		fixedStep("/opt/homebrew/bin/git", "/usr/local/bin/git"),
		fixedStep("/usr/bin/git"),
	}
}

// gate refuses the /usr/bin shims (git, xed) unless `xcode-select -p` exits 0: running one without the command line
// tools opens the installer dialog, which discovery must never trigger.
func (d *Discoverer) gate(ctx context.Context, path string) bool {
	if filepath.Dir(path) != "/usr/bin" {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, d.VersionTimeout)
	defer cancel()
	res, err := d.Commands.Run(ctx, "xcode-select", "-p")
	return err == nil && res.ExitCode == 0
}

// editorFallbacks are the app-bundle locations of the editor CLIs.
func editorFallbacks(getenv func(string) string) map[string][]string {
	home := getenv("HOME")
	paths := func(rel ...string) []string {
		var out []string
		for _, r := range rel {
			out = append(out, "/Applications/"+r)
			if home != "" {
				out = append(out, filepath.Join(home, "Applications", r))
			}
		}
		return out
	}
	return map[string][]string{
		"cursor": paths("Cursor.app/Contents/Resources/app/bin/cursor"),
		"code":   paths("Visual Studio Code.app/Contents/Resources/app/bin/code"),
		"zed":    paths("Zed.app/Contents/MacOS/cli"),
		"xed":    {"/usr/bin/xed"},
		"subl":   paths("Sublime Text.app/Contents/SharedSupport/bin/subl"),
	}
}
