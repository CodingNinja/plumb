package hook

import (
	"encoding/json/v2"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// maxBriefing bounds the context handed to the agent (the briefing is at most ~300 tokens; APP_DESIGN §12.7).
const maxBriefing = 4096

// writeBriefing prints the SessionStart hook output for cwd, or nothing when there is no briefing. It never touches
// git or a database: run/briefing/index.json maps each registered worktree root (realpath) to the current briefing
// file name, and the longest-prefix match of realpath(cwd) picks the file.
func writeBriefing(env *Env, cwd string) {
	text, root := briefingFor(env.DataDir, cwd)
	if text == "" {
		return
	}
	text = withNotes(text, env.DataDir, cwd, root)
	out := struct {
		Specific struct {
			Name    string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}{}
	out.Specific.Name = EventSessionStart
	out.Specific.Context = text
	if b, err := json.Marshal(&out); err == nil {
		_, _ = env.Stdout.Write(append(b, '\n'))
	}
}

// Briefing returns the pre-rendered briefing for cwd, or "" when none applies.
func Briefing(dataDir, cwd string) string {
	text, _ := briefingFor(dataDir, cwd)
	return text
}

// withNotes puts what the agent must know about the briefing itself in front of it. The briefing is a file written
// earlier, for one checked-out copy; it is handed over whether or not Plumb is running and whichever copy the
// session starts in. Two things make it misleading unless said:
//
//   - Plumb is not running: the tools the briefing tells the agent to use will not answer, and nothing has updated
//     the briefing since it stopped;
//   - the session starts in a copy Plumb has not read yet (a worktree created a moment ago): the nearest briefing
//     is the one of the copy around it, which describes other files.
func withNotes(text, dataDir, cwd, root string) string {
	var notes []string
	if !plumbRunning(dataDir) {
		when := ""
		if fi, err := os.Stat(filepath.Join(dataDir, "run", "briefing", "index.json")); err == nil {
			when = " (last updated " + fi.ModTime().Local().Format("15:04 on 2 Jan") + ")"
		}
		notes = append(notes, "Plumb is not running, so its tools will not answer and this briefing"+when+
			" may be out of date. Carry on without it; opening the Plumb app starts it again.")
	}
	if mine := copyRootOf(cwd); mine != "" && root != "" && !samePath(mine, root) {
		notes = append(notes, "Plumb has not read this copy ("+mine+") yet: the briefing below was written for "+root+
			" and may name files this copy does not have.")
	}
	if len(notes) == 0 {
		return text
	}
	if out := strings.Join(notes, "\n") + "\n" + text; len(out) <= maxBriefing {
		return out
	}
	return text
}

// plumbRunning reports whether plumbd answers on the data directory's socket. A connect to a local socket is all it
// does: no request is sent.
func plumbRunning(dataDir string) bool {
	c, err := net.DialTimeout("unix", filepath.Join(dataDir, "run", "plumb.sock"), 150*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// copyRootOf walks up from dir to the folder that holds a .git entry (a folder for the main checkout, a file for a
// linked worktree): the root of the copy dir is in, with symbolic links resolved. "" when there is none.
func copyRootOf(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	dir = filepath.Clean(dir)
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func samePath(a, b string) bool {
	if r, err := filepath.EvalSymlinks(b); err == nil {
		b = r
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// briefingFor returns the pre-rendered briefing for cwd and the registered root it was written for ("" and "" when
// none applies).
func briefingFor(dataDir, cwd string) (text, root string) {
	if cwd == "" {
		return "", ""
	}
	real, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", ""
	}
	dir := filepath.Join(dataDir, "run", "briefing")
	rootsJSON, err := os.ReadFile(filepath.Join(dir, "index.json")) //nolint:gosec // G304: a fixed name under the data directory
	if err != nil {
		return "", ""
	}
	var roots map[string]string
	if json.Unmarshal(rootsJSON, &roots) != nil {
		return "", ""
	}
	best, file := "", ""
	for root, name := range roots {
		if len(root) > len(best) && within(real, root) {
			best, file = root, name
		}
	}
	// The file name comes from a file on disk: only a plain name inside the briefing directory is read.
	if best == "" || file == "" || file != filepath.Base(file) || file == "index.json" || strings.HasPrefix(file, ".") {
		return "", ""
	}
	body, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // G304: file is a plain base name, checked above
	if err != nil || len(body) > maxBriefing || !utf8.Valid(body) {
		return "", ""
	}
	return strings.TrimSpace(string(body)), best
}

// within reports whether path is root or lies below it (whole path elements, not string prefixes).
func within(path, root string) bool {
	if path == root {
		return true
	}
	root = strings.TrimSuffix(root, string(filepath.Separator))
	return strings.HasPrefix(path, root+string(filepath.Separator))
}
