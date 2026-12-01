// Package integrations lists and removes what Plumb set up in one repository folder: Claude Code hooks, the tool
// connection file, and the git push check. It reads and writes only inside the repository folder it is given (the
// command-line link is reported from the home folder, never changed). The plumb command in internal/cli does the same
// for the current folder; it can delegate here later.
package integrations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	hookBinary  = "plumb-hook"
	prePushMark = "# Installed by Plumb. `plumb integrations remove pre-push` removes it."
	hookPrefix  = "hook:"
	idMCP       = "mcp:.mcp.json"
	idCLI       = "cli"
	idPrePush   = "pre_push"
)

// The settings files Claude Code reads inside a repository.
var hookFiles = []string{".claude/settings.local.json", ".claude/settings.json"}

// Kinds, as the protocol names them.
const (
	KindHook    = "hook"
	KindMCP     = "mcp"
	KindCLI     = "cli"
	KindPrePush = "pre_push"
)

// Item is one connection between Plumb and the repository.
type Item struct {
	ID               string
	Kind             string
	Title            string
	Where            string
	Status           string
	InstalledByPlumb bool
	Removable        bool
}

// ErrUnknown is returned for an id List did not give, and ErrNotRemovable for a connection Plumb did not put there
// (or that is shared with other repositories).
var (
	ErrUnknown      = errors.New("integrations: unknown item")
	ErrNotRemovable = errors.New("integrations: not removable")
)

// List reports every connection for the repository folder root. home is the person's home folder (for the
// command-line link). Files that cannot be read count as not set up; a settings file that is not valid JSON is
// reported and left alone.
func List(root, home string) []Item {
	var out []Item
	foundHooks := false
	for _, rel := range hookFiles {
		m, err := readJSON(filepath.Join(root, rel))
		switch {
		case err != nil:
			out = append(out, Item{ID: hookPrefix + rel, Kind: KindHook, Title: "Claude Code activity", Where: rel,
				Status: "This file can't be read as settings, so Plumb leaves it alone."})
		case hasPlumbHooks(m):
			foundHooks = true
			out = append(out, Item{ID: hookPrefix + rel, Kind: KindHook, Title: "Claude Code activity", Where: rel,
				Status: "On. Claude Code tells Plumb which documents it reads and changes here.", InstalledByPlumb: true, Removable: true})
		}
	}
	if !foundHooks && !containsID(out, hookPrefix+hookFiles[0]) {
		out = append(out, Item{ID: hookPrefix + hookFiles[0], Kind: KindHook, Title: "Claude Code activity", Where: hookFiles[0],
			Status: "Off. Claude Code doesn't tell Plumb what it does in this repository."})
	}

	mcp := Item{ID: idMCP, Kind: KindMCP, Title: "Questions from AI agents", Where: ".mcp.json",
		Status: "Off. AI agents in this repository can't ask Plumb questions."}
	if m, err := readJSON(filepath.Join(root, ".mcp.json")); err != nil {
		mcp.Status = "This file can't be read as settings, so Plumb leaves it alone."
	} else if servers, _ := m["mcpServers"].(map[string]any); servers != nil {
		if _, ok := servers["plumb"]; ok {
			mcp.Status, mcp.InstalledByPlumb, mcp.Removable = "On. AI agents in this repository can ask Plumb questions.", true, true
		}
	}
	out = append(out, mcp)

	cli := Item{ID: idCLI, Kind: KindCLI, Title: "The plumb command in Terminal", Where: filepath.Join("~", ".local", "bin", "plumb"),
		Status: "Off. Terminal can't find the plumb command."}
	if home != "" {
		if fi, err := os.Lstat(filepath.Join(home, ".local", "bin", "plumb")); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			cli.Status, cli.InstalledByPlumb = "On. It is shared by every repository, so it is removed in Settings, not here.", true
		}
	}
	out = append(out, cli)

	pp := Item{ID: idPrePush, Kind: KindPrePush, Title: "Check before each push", Where: filepath.Join(".git", "hooks", "pre-push"),
		Status: "Off. Plumb doesn't check anything before you push."}
	if b, err := os.ReadFile(prePushPath(root)); err == nil {
		if bytes.Contains(b, []byte(prePushMark)) {
			pp.Status, pp.InstalledByPlumb, pp.Removable = "On. Plumb lists open problems before each push and never blocks it.", true, true
		} else {
			pp.Status = "You have your own push check here. Plumb leaves it alone."
		}
	}
	return append(out, pp)
}

// Remove takes item id out of the repository folder root and returns the change as text. With preview true nothing is
// written. Only items List marks removable can be removed.
func Remove(root, home, id string, preview bool) (diff string, err error) {
	var item *Item
	for _, it := range List(root, home) {
		if it.ID == id {
			item = &it
			break
		}
	}
	if item == nil {
		return "", fmt.Errorf("%w: %s", ErrUnknown, id)
	}
	if !item.Removable {
		return "", fmt.Errorf("%w: %s", ErrNotRemovable, id)
	}
	switch item.Kind {
	case KindHook:
		return editJSON(filepath.Join(root, strings.TrimPrefix(id, hookPrefix)), preview, dropHooks)
	case KindMCP:
		return editJSON(filepath.Join(root, ".mcp.json"), preview, func(m map[string]any) {
			servers, _ := m["mcpServers"].(map[string]any)
			delete(servers, "plumb")
			if len(servers) == 0 {
				delete(m, "mcpServers")
			}
		})
	case KindPrePush:
		p := prePushPath(root)
		b, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		diff = lineDiff(string(b), "")
		if !preview {
			err = os.Remove(p)
		}
		return diff, err
	}
	return "", fmt.Errorf("%w: %s", ErrNotRemovable, id)
}

func prePushPath(root string) string { return filepath.Join(root, ".git", "hooks", "pre-push") }

func containsID(items []Item, id string) bool {
	for _, it := range items {
		if it.ID == id {
			return true
		}
	}
	return false
}

func readJSON(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	if len(bytes.TrimSpace(b)) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func pretty(m map[string]any) string {
	b, _ := json.MarshalIndent(m, "", "  ")
	return string(b) + "\n"
}

func isPlumbHook(v any) bool {
	h, _ := v.(map[string]any)
	cmd, _ := h["command"].(string)
	return filepath.Base(cmd) == hookBinary
}

// plumbHookEntries calls fn for every hook command of m's "hooks" in every event.
func hasPlumbHooks(m map[string]any) bool {
	hooks, _ := m["hooks"].(map[string]any)
	for _, v := range hooks {
		entries, _ := v.([]any)
		for _, e := range entries {
			em, _ := e.(map[string]any)
			inner, _ := em["hooks"].([]any)
			for _, h := range inner {
				if isPlumbHook(h) {
					return true
				}
			}
		}
	}
	return false
}

// dropHooks removes Plumb's hook commands from every event and everything that is left empty by it; other keys and
// other tools' hooks stay.
func dropHooks(m map[string]any) {
	hooks, _ := m["hooks"].(map[string]any)
	for name, v := range hooks {
		entries, _ := v.([]any)
		var kept []any
		for _, e := range entries {
			em, ok := e.(map[string]any)
			if !ok {
				kept = append(kept, e)
				continue
			}
			inner, _ := em["hooks"].([]any)
			var rest []any
			for _, h := range inner {
				if !isPlumbHook(h) {
					rest = append(rest, h)
				}
			}
			if len(rest) == len(inner) {
				kept = append(kept, e)
			} else if len(rest) > 0 {
				em["hooks"] = rest
				kept = append(kept, em)
			}
		}
		if len(kept) > 0 {
			hooks[name] = kept
		} else {
			delete(hooks, name)
		}
	}
	if len(hooks) == 0 {
		delete(m, "hooks")
	}
}

// editJSON applies change to the JSON object in path and writes it back (unless preview), keeping every other key.
func editJSON(path string, preview bool, change func(map[string]any)) (string, error) {
	m, err := readJSON(path)
	if err != nil {
		return "", err
	}
	before := pretty(m)
	change(m)
	after := pretty(m)
	diff := lineDiff(before, after)
	if preview {
		return diff, nil
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp := path + ".plumb-tmp"
	if err := os.WriteFile(tmp, []byte(after), mode); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return diff, nil
}

// lineDiff is a line diff (longest common subsequence): "- " for what goes, "+ " for what comes, "  " for the rest
// next to a change.
func lineDiff(before, after string) string {
	a, b := splitLines(before), splitLines(after)
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	type line struct {
		op, text string
	}
	var all []line
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			all = append(all, line{"  ", a[i]})
			i++
			j++
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			all = append(all, line{"- ", a[i]})
			i++
		default:
			all = append(all, line{"+ ", b[j]})
			j++
		}
	}
	keep := make([]bool, len(all))
	for k, l := range all {
		if l.op != "  " {
			for c := max(0, k-2); c <= min(len(all)-1, k+2); c++ {
				keep[c] = true
			}
		}
	}
	var sb strings.Builder
	for k, l := range all {
		if keep[k] {
			sb.WriteString(l.op + l.text + "\n")
		}
	}
	return sb.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
