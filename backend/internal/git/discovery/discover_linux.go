package discovery

import "context"

// defaultShell is used when $SHELL is unset.
const (
	defaultShell  = "/bin/sh"
	useLoginShell = true
)

// editorNames are the editor CLIs of §10.2 on Linux (xed is Xcode's, macOS only).
var editorNames = []string{"cursor", "code", "zed", "subl"}

// steps is the §10.2 order after the user setting: the login shell, the process PATH, /usr/bin/git.
func (d *Discoverer) steps() []step {
	return []step{d.shellStep(), d.lookPathStep("git"), fixedStep("/usr/bin/git")}
}

// gate has nothing to refuse on Linux.
func (d *Discoverer) gate(context.Context, string) bool { return true }

// editorFallbacks are the usual install locations of the editor CLIs.
func editorFallbacks(func(string) string) map[string][]string {
	return map[string][]string{
		"cursor": {"/usr/bin/cursor", "/usr/local/bin/cursor", "/opt/Cursor/cursor"},
		"code":   {"/usr/bin/code", "/usr/local/bin/code", "/snap/bin/code", "/usr/share/code/bin/code"},
		"zed":    {"/usr/bin/zed", "/usr/local/bin/zed", "/usr/bin/zeditor"},
		"subl":   {"/usr/bin/subl", "/usr/local/bin/subl", "/snap/bin/subl", "/opt/sublime_text/sublime_text"},
	}
}
