package transcripts

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// DiscoverLimit is the most files Discover returns.
const DiscoverLimit = 20

// Found is one session file on disk. Discover never opens it.
type Found struct {
	Path       string
	ModifiedAt time.Time
	Size       int64
}

// ProjectsDir is where Claude Code keeps its session files: $CLAUDE_CONFIG_DIR/projects, else ~/.claude/projects.
// "" when neither is known.
func ProjectsDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "projects")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

// ProjectDirName is the folder Claude Code files a session under: the session's working folder with every
// character other than a letter or digit replaced by '-' ("/Users/a/my.app" -> "-Users-a-my-app").
func ProjectDirName(cwd string) string {
	return strings.Map(func(r rune) rune {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, cwd)
}

// Discover lists the .jsonl session files Claude Code filed for any of folders (the repository and its worktrees)
// under projectsDir, newest first, at most limit. It reads directory entries only, never a file's content.
func Discover(projectsDir string, folders []string, limit int) []Found {
	if projectsDir == "" {
		return []Found{}
	}
	seen := map[string]bool{}
	out := []Found{}
	for _, f := range folders {
		dir := filepath.Join(projectsDir, ProjectDirName(filepath.Clean(f)))
		if seen[dir] {
			continue
		}
		seen[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // no sessions for this folder
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
				continue
			}
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			out = append(out, Found{Path: filepath.Join(dir, e.Name()), ModifiedAt: info.ModTime().UTC(), Size: info.Size()})
		}
	}
	slices.SortFunc(out, func(a, b Found) int {
		return cmp.Or(b.ModifiedAt.Compare(a.ModifiedAt), cmp.Compare(a.Path, b.Path))
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
