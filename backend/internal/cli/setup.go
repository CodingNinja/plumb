package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const (
	hookBinary   = "plumb-hook"
	prePushMark  = "# Installed by Plumb. `plumb integrations remove pre-push` removes it."
	hookTimeoutS = 2
)

// The Claude Code events Plumb listens to (APP_DESIGN 12.7, v1). PostToolUse is limited to tools that touch files, plus Plumb's own MCP tools (so receipts list them).
var hookEvents = []struct{ name, matcher string }{
	{"SessionStart", ""},
	{"PostToolUse", "Read|Write|Edit|MultiEdit|NotebookEdit|mcp__plumb__.*"},
	{"Stop", ""},
	{"SessionEnd", ""},
}

func (a *app) binDir() string       { return filepath.Join(a.Home, ".local", "bin") }
func (a *app) hookPath() string     { return filepath.Join(a.binDir(), hookBinary) }
func (a *app) settingsPath() string { return filepath.Join(a.Home, ".claude", "settings.json") } // the user-wide file: only with --user

// strictStopFlag is added to the Stop hook's command in strict mode (APP_DESIGN 12.7): plumb-hook then blocks once per session.
const strictStopFlag = "--strict"

// repoRoot is the folder holding .git (a folder, or a file in a linked copy) at or above dir, or "".
func repoRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// repoSettingsPath is the per-repository Claude Code settings file Plumb writes to (never committed: Claude Code git-ignores it).
func repoSettingsPath(root string) string {
	return filepath.Join(root, ".claude", "settings.local.json")
}

// hookTarget is the settings file a hooks command works on: this repository's, or the user-wide one with --user.
func (a *app) hookTarget(user bool) (path, label string, err error) {
	if user {
		return a.settingsPath(), "your Claude Code settings for every project", nil
	}
	cwd, err := a.Cwd()
	if err != nil {
		return "", "", err
	}
	root := repoRoot(cwd)
	if root == "" {
		return "", "", &ExitError{Code: ExitUsage, Msg: "This folder isn't inside a git repository, so there's nothing to set up. Run this inside the project, or add --user to change the settings for every project."}
	}
	return repoSettingsPath(root), "this project's Claude Code settings", nil
}

// hookSelection turns --only / --skip into the set of events to change. Empty --only means all.
func hookSelection(only, skip []string) (map[string]bool, error) {
	canon := func(list []string) (map[string]bool, error) {
		out := map[string]bool{}
		for _, raw := range list {
			for _, n := range strings.Split(raw, ",") {
				n = strings.TrimSpace(n)
				if n == "" {
					continue
				}
				found := false
				for _, ev := range hookEvents {
					if strings.EqualFold(ev.name, n) {
						out[ev.name], found = true, true
					}
				}
				if !found {
					return nil, usageErr("%s isn't a hook Plumb has. Choose from SessionStart, PostToolUse, Stop, SessionEnd.", n)
				}
			}
		}
		return out, nil
	}
	o, err := canon(only)
	if err != nil {
		return nil, err
	}
	sk, err := canon(skip)
	if err != nil {
		return nil, err
	}
	sel := map[string]bool{}
	for _, ev := range hookEvents {
		if (len(o) == 0 || o[ev.name]) && !sk[ev.name] {
			sel[ev.name] = true
		}
	}
	if len(sel) == 0 {
		return nil, usageErr("--only and --skip leave no hooks to change.")
	}
	return sel, nil
}

// --- JSON settings edits ---------------------------------------------------------------------------------------

func readSettings(path string) (map[string]any, error) {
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
		return nil, &ExitError{Code: ExitUnavailable, Msg: path + " isn't valid JSON, so Plumb won't touch it. Fix or remove it, then try again."}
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
	return filepath.Base(strings.TrimSuffix(cmd, " "+strictStopFlag)) == hookBinary
}

// withHooks returns m with Plumb's hooks added (add) or removed, for the events in sel only. m is changed in place.
func withHooks(m map[string]any, command string, add bool, sel map[string]bool, strict bool) {
	hooks, _ := m["hooks"].(map[string]any)
	if hooks == nil {
		if !add {
			return
		}
		hooks = map[string]any{}
	}
	for _, ev := range hookEvents {
		if !sel[ev.name] {
			continue
		}
		entries, _ := hooks[ev.name].([]any)
		var kept []any
		for _, e := range entries {
			em, _ := e.(map[string]any)
			inner, _ := em["hooks"].([]any)
			var rest []any
			for _, h := range inner {
				if !isPlumbHook(h) {
					rest = append(rest, h)
				}
			}
			if len(rest) > 0 {
				em["hooks"] = rest
				kept = append(kept, em)
			}
		}
		if add {
			cmd := command
			if strict && ev.name == "Stop" {
				cmd += " " + strictStopFlag
			}
			entry := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": cmd, "timeout": hookTimeoutS}}}
			if ev.matcher != "" {
				entry["matcher"] = ev.matcher
			}
			kept = append(kept, entry)
		}
		if len(kept) > 0 {
			hooks[ev.name] = kept
		} else {
			delete(hooks, ev.name)
		}
	}
	if len(hooks) > 0 {
		m["hooks"] = hooks
	} else {
		delete(m, "hooks")
	}
}

// installedHooks lists the Plumb hooks present in m, as event names ("Stop (strict)" when the Stop hook is strict).
func installedHooks(m map[string]any) []string {
	var out []string
	hooks, _ := m["hooks"].(map[string]any)
	for _, ev := range hookEvents {
		entries, _ := hooks[ev.name].([]any)
		found, strict := false, false
		for _, e := range entries {
			em, _ := e.(map[string]any)
			inner, _ := em["hooks"].([]any)
			for _, h := range inner {
				if isPlumbHook(h) {
					found = true
					c, _ := h.(map[string]any)["command"].(string)
					strict = strict || strings.HasSuffix(c, " "+strictStopFlag)
				}
			}
		}
		if found {
			name := ev.name
			if strict {
				name += " (strict)"
			}
			out = append(out, name)
		}
	}
	return out
}

func hooksInstalled(m map[string]any) bool { return len(installedHooks(m)) > 0 }

// diffLines is a line diff (longest common subsequence) with two lines of context.
func diffLines(before, after string) string {
	x, y := strings.Split(strings.TrimRight(before, "\n"), "\n"), strings.Split(strings.TrimRight(after, "\n"), "\n")
	if before == "" {
		x = nil
	}
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var lines []string
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			lines = append(lines, "  "+x[i])
			i++
			j++
		case j < len(y) && (i == len(x) || lcs[i][j+1] >= lcs[i+1][j]):
			lines = append(lines, "+ "+y[j])
			j++
		default:
			lines = append(lines, "- "+x[i])
			i++
		}
	}
	keep := make([]bool, len(lines))
	for k, l := range lines {
		if l[0] != ' ' {
			for d := -2; d <= 2; d++ {
				if k+d >= 0 && k+d < len(lines) {
					keep[k+d] = true
				}
			}
		}
	}
	var out []string
	gap := false
	for k, l := range lines {
		if keep[k] {
			out = append(out, l)
			gap = false
		} else if !gap {
			out = append(out, "  ...")
			gap = true
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// confirm shows the question and reads y/n from the input; --yes answers it.
func (a *app) confirm(yes bool, question string) bool {
	if yes {
		return true
	}
	fmt.Fprintf(a.Out, "%s [y/N] ", question)
	line, _ := bufio.NewReader(a.In).ReadString('\n')
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "y")
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".plumb-tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

type hookFlags struct {
	user, strict bool
	only, skip   []string
}

// editHooks previews and applies the hook change to this project's Claude Code settings (or the user-wide ones with --user).
func (a *app) editHooks(add, yes bool, f hookFlags) error {
	path, label, err := a.hookTarget(f.user)
	if err != nil {
		return err
	}
	sel, err := hookSelection(f.only, f.skip)
	if err != nil {
		return err
	}
	m, err := readSettings(path)
	if err != nil {
		return err
	}
	if add && !hooksInstalled(m) {
		if _, err := os.Stat(a.hookPath()); err != nil {
			fmt.Fprintf(a.Out, "Note: %s doesn't exist yet. Run `plumb install` (or open the Plumb app) to create it; until then Claude Code will skip the hook.\n", a.hookPath())
		}
	}
	before := pretty(m)
	if len(m) == 0 {
		before = ""
	}
	withHooks(m, a.hookPath(), add, sel, f.strict)
	after := pretty(m)
	if len(m) == 0 {
		after = "{}\n"
	}
	if before == after || (before == "" && after == "{}\n") {
		if add {
			fmt.Fprintf(a.Out, "Claude Code is already set up to tell Plumb what it does in %s. Nothing changed.\n", label)
		} else {
			fmt.Fprintf(a.Out, "Plumb isn't in %s. Nothing changed.\n", label)
		}
		return nil
	}
	verb := "Add Plumb to"
	if !add {
		verb = "Remove Plumb from"
	}
	fmt.Fprintf(a.Out, "%s %s. This changes only the file %s:\n\n%s\n", verb, label, path, diffLines(before, after))
	if !a.confirm(yes, "Make this change?") {
		fmt.Fprintln(a.Out, "Nothing changed.")
		return nil
	}
	if err := writeAtomic(path, []byte(after), 0o600); err != nil {
		return &ExitError{Code: ExitUnavailable, Msg: "Couldn't write " + path + ": " + err.Error()}
	}
	undo := "plumb hooks uninstall"
	if f.user {
		undo += " --user"
	}
	fmt.Fprintf(a.Out, "Done. Restart Claude Code sessions that are already open. To undo this, run `%s`.\n", undo)
	return nil
}

// --- pre-push --------------------------------------------------------------------------------------------------

func gitRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if fi, err := os.Stat(filepath.Join(d, ".git")); err == nil && fi.IsDir() {
			return d
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

func (a *app) prePushScript() string {
	return "#!/bin/sh\n" + prePushMark + "\n" +
		"P=\"$HOME/.local/bin/plumb\"\n" +
		"[ -x \"$P\" ] || { echo \"Plumb isn't installed; skipping its documentation check.\"; exit 0; }\n" +
		"\"$P\" check --fail-on never --format text || true\n"
}

func (a *app) editPrePush(add, yes bool) error {
	cwd, err := a.Cwd()
	if err != nil {
		return err
	}
	root := gitRoot(cwd)
	if root == "" {
		return &ExitError{Code: ExitUsage, Msg: "This folder isn't inside a git repository."}
	}
	hook := filepath.Join(root, ".git", "hooks", "pre-push")
	existing, rerr := os.ReadFile(hook)
	ours := rerr == nil && bytes.Contains(existing, []byte(prePushMark))
	if !add {
		if !ours {
			fmt.Fprintln(a.Out, "Plumb has no pre-push hook in this repository. Nothing changed.")
			return nil
		}
		fmt.Fprintf(a.Out, "Remove %s:\n\n%s\n", hook, diffLines(string(existing), ""))
		if !a.confirm(yes, "Remove it?") {
			fmt.Fprintln(a.Out, "Nothing changed.")
			return nil
		}
		return os.Remove(hook)
	}
	if ours {
		fmt.Fprintln(a.Out, "The pre-push hook is already installed. Nothing changed.")
		return nil
	}
	out, _ := exec.Command("git", "-C", root, "config", "core.hooksPath").Output()
	if p := strings.TrimSpace(string(out)); rerr == nil || p != "" {
		why := "this repository already has a pre-push hook"
		if p != "" {
			why = "this repository sets core.hooksPath to " + p
		}
		fmt.Fprintf(a.Out, "Plumb won't change git hooks you already have: %s.\nTo run Plumb before every push, add this line to your hook yourself:\n\n  \"$HOME/.local/bin/plumb\" check --fail-on never --format text || true\n", why)
		return &ExitError{Code: ExitUsage}
	}
	fmt.Fprintf(a.Out, "Add a git hook that lists open findings before each push (it never blocks the push):\n%s\n\n%s\n", hook, diffLines("", a.prePushScript()))
	if !a.confirm(yes, "Create this hook?") {
		fmt.Fprintln(a.Out, "Nothing changed.")
		return nil
	}
	return writeAtomic(hook, []byte(a.prePushScript()), 0o755)
}

func (a *app) hooksCmd() *cobra.Command {
	var yes, prePush bool
	var f hookFlags
	c := &cobra.Command{Use: "hooks", Short: "Let Claude Code tell Plumb what it does in this project (shows the change first)",
		Long: "Run inside a project. Plumb shows the change, asks, then edits only that project's .claude/settings.local.json\n(a private file Claude Code keeps out of git). `plumb hooks uninstall` takes Plumb's entries out again."}
	mk := func(use, short string, add bool) *cobra.Command {
		return &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error {
			if prePush {
				return a.editPrePush(add, yes)
			}
			return a.editHooks(add, yes, f)
		}}
	}
	inst := mk("install", "Add Plumb's hooks to this project's Claude Code settings", true)
	inst.Flags().BoolVar(&f.strict, "strict-stop", false, "when Claude is about to finish with documents out of date, ask it once per session to update them first (off by default: Plumb only mentions it)")
	un := mk("uninstall", "Remove Plumb's hooks from this project again", false)
	for _, cc := range []*cobra.Command{inst, un} {
		cc.Flags().StringSliceVar(&f.only, "only", nil, "change only these hooks: SessionStart, PostToolUse, Stop, SessionEnd (comma-separated)")
		cc.Flags().StringSliceVar(&f.skip, "skip", nil, "leave these hooks alone: SessionStart, PostToolUse, Stop, SessionEnd (comma-separated)")
	}
	c.AddCommand(inst, un)
	c.PersistentFlags().BoolVar(&f.user, "user", false, "change your settings for every project instead of this project's (the old behaviour)")
	c.PersistentFlags().BoolVarP(&yes, "yes", "y", false, "make the change without asking")
	c.PersistentFlags().BoolVar(&prePush, "pre-push", false, "work on this repository's git pre-push hook instead")
	return c
}

// --- links, integrations, doctor ------------------------------------------------------------------------------

func (a *app) links() [][2]string { // name, target next to the running plumb
	dir := filepath.Dir(a.Exe)
	return [][2]string{{"plumb", filepath.Join(dir, "plumb")}, {hookBinary, filepath.Join(dir, hookBinary)}}
}

func (a *app) installCmd() *cobra.Command {
	return &cobra.Command{
		Use: "install", Short: "Put plumb and plumb-hook in ~/.local/bin", Args: cobra.NoArgs,
		Long: "Creates ~/.local/bin/plumb and ~/.local/bin/plumb-hook as links to the copies next to this program " +
			"(inside the Plumb app: Contents/Helpers). The links stay put when you move the app.",
		RunE: func(*cobra.Command, []string) error {
			if err := os.MkdirAll(a.binDir(), 0o755); err != nil {
				return err
			}
			for _, l := range a.links() {
				dst := filepath.Join(a.binDir(), l[0])
				if _, err := os.Stat(l[1]); err != nil {
					fmt.Fprintf(a.Out, "Skipped %s: there is no %s next to this program.\n", l[0], l[0])
					continue
				}
				if fi, err := os.Lstat(dst); err == nil {
					if fi.Mode()&os.ModeSymlink == 0 {
						fmt.Fprintf(a.Out, "Left %s alone: it is a real file, not a link Plumb made.\n", dst)
						continue
					}
					if cur, _ := os.Readlink(dst); cur == l[1] {
						fmt.Fprintf(a.Out, "%s is already in place.\n", dst)
						continue
					}
					_ = os.Remove(dst)
				}
				if err := os.Symlink(l[1], dst); err != nil {
					return err
				}
				fmt.Fprintf(a.Out, "Linked %s -> %s\n", dst, l[1])
			}
			if !pathHas(a.Getenv("PATH"), a.binDir()) {
				fmt.Fprintf(a.Out, "%s isn't on your PATH yet. Add this to your shell profile:\n  export PATH=\"$HOME/.local/bin:$PATH\"\n", a.binDir())
			}
			return nil
		},
	}
}

func pathHas(path, dir string) bool {
	for _, p := range filepath.SplitList(path) {
		if p == dir {
			return true
		}
	}
	return false
}

type integration struct {
	Name      string `json:"name"`
	Where     string `json:"where"`
	Installed bool   `json:"installed"`
	Detail    string `json:"detail"`
}

func (a *app) integrations() []integration {
	var out []integration
	const hookWhat = "Claude Code tells Plumb which documents it reads and changes"
	if cwd, err := a.Cwd(); err == nil {
		if root := repoRoot(cwd); root != "" {
			m, _ := readSettings(repoSettingsPath(root))
			have := installedHooks(m)
			detail := hookWhat + " in this project"
			if len(have) > 0 {
				detail += " (" + strings.Join(have, ", ") + ")"
			}
			out = append(out, integration{"hooks", repoSettingsPath(root), len(have) > 0, detail})
		}
	}
	if m, _ := readSettings(a.settingsPath()); hooksInstalled(m) { // an older Plumb set this up for every project: show it so it can be removed
		out = append(out, integration{"hooks (all projects)", a.settingsPath(), true, hookWhat + " in every project. `plumb integrations remove hooks --user` takes it out"})
	}
	for _, l := range a.links() {
		p := filepath.Join(a.binDir(), l[0])
		fi, err := os.Lstat(p)
		out = append(out, integration{"link " + l[0], p, err == nil && fi.Mode()&os.ModeSymlink != 0, "lets Claude Code and your terminal find " + l[0]})
	}
	mcp := false
	if b, err := os.ReadFile(filepath.Join(a.Home, ".claude.json")); err == nil {
		var cj struct {
			Servers map[string]json.RawMessage `json:"mcpServers"`
		}
		_ = json.Unmarshal(b, &cj)
		_, mcp = cj.Servers["plumb"]
	}
	out = append(out, integration{"mcp", filepath.Join(a.Home, ".claude.json"), mcp, "Claude Code can ask Plumb questions"})
	if cwd, err := a.Cwd(); err == nil {
		if root := gitRoot(cwd); root != "" {
			p := filepath.Join(root, ".git", "hooks", "pre-push")
			b, _ := os.ReadFile(p)
			out = append(out, integration{"pre-push", p, bytes.Contains(b, []byte(prePushMark)), "lists open findings before each push in this repository"})
		}
	}
	return out
}

func (a *app) integrationsCmd() *cobra.Command {
	var yes, all, user bool
	c := &cobra.Command{Use: "integrations", Short: "See and remove what Plumb has set up on this Mac"}
	c.AddCommand(&cobra.Command{Use: "list", Short: "List what Plumb has set up", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error {
		list := a.integrations()
		if a.asJSON {
			return a.printJSON(list)
		}
		for _, i := range list {
			state := "not set up"
			if i.Installed {
				state = "set up"
			}
			fmt.Fprintf(a.Out, "%-16s %-10s %s\n%27s%s\n", i.Name, state, i.Where, "", i.Detail)
		}
		return nil
	}})
	c.AddCommand(&cobra.Command{
		Use: "remove [hooks|links|pre-push|mcp]...", Short: "Remove things Plumb set up (shows each change first)",
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 && !all {
				return usageErr("say what to remove (hooks, links, pre-push, mcp) or pass --all")
			}
			want := map[string]bool{}
			for _, n := range args {
				want[n] = true
			}
			if all {
				for _, n := range []string{"hooks", "links", "pre-push", "mcp"} {
					want[n] = true
				}
			}
			if want["hooks"] {
				if err := a.editHooks(false, yes, hookFlags{user: user}); err != nil {
					return err
				}
			}
			if want["pre-push"] {
				if err := a.editPrePush(false, yes); err != nil {
					return err
				}
			}
			if want["links"] {
				for _, l := range a.links() {
					p := filepath.Join(a.binDir(), l[0])
					if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeSymlink == 0 {
						continue
					}
					if a.confirm(yes, "Remove the link "+p+"?") {
						_ = os.Remove(p)
						fmt.Fprintf(a.Out, "Removed %s\n", p)
					}
				}
			}
			if want["mcp"] {
				fmt.Fprintln(a.Out, "Plumb doesn't edit Claude Code's own settings file. To remove the Plumb connection, run:\n  claude mcp remove plumb --scope user")
			}
			return nil
		},
	})
	c.PersistentFlags().BoolVarP(&yes, "yes", "y", false, "make the changes without asking")
	c.PersistentFlags().BoolVar(&all, "all", false, "remove everything Plumb set up")
	c.PersistentFlags().BoolVar(&user, "user", false, "remove the hooks from your settings for every project, not this project's")
	return c
}

func (a *app) doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use: "doctor", Short: "Check that Plumb is set up and reachable", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			problems := 0
			say := func(ok bool, what, fix string) {
				if ok {
					fmt.Fprintf(a.Out, "ok       %s\n", what)
					return
				}
				problems++
				fmt.Fprintf(a.Out, "PROBLEM  %s\n         %s\n", what, fix)
			}
			if out, err := exec.Command("git", "--version").Output(); err == nil {
				say(true, strings.TrimSpace(string(out)), "")
			} else {
				say(false, "git isn't installed", "Install the Xcode command line tools: xcode-select --install")
			}
			for _, l := range a.links() {
				p := filepath.Join(a.binDir(), l[0])
				_, err := os.Stat(p) // follows the link: a broken link fails
				say(err == nil, p+" is in place", "Run `plumb install`, or open the Plumb app once.")
			}
			say(pathHas(a.Getenv("PATH"), a.binDir()), a.binDir()+" is on your PATH", "Add `export PATH=\"$HOME/.local/bin:$PATH\"` to your shell profile.")
			if cwd, err := a.Cwd(); err == nil && repoRoot(cwd) != "" {
				m, _ := readSettings(repoSettingsPath(repoRoot(cwd)))
				if have := installedHooks(m); len(have) > 0 {
					say(true, "Claude Code is set up to tell Plumb what it does in this project ("+strings.Join(have, ", ")+")", "")
				} else {
					fmt.Fprintln(a.Out, "optional Claude Code isn't set up to tell Plumb what it does in this project. `plumb hooks install` does that.")
				}
			}
			d, err := a.dial(cmd.Context())
			if err == nil {
				d.Close()
			}
			say(err == nil, "the Plumb app is running and answering", "Open the Plumb app.")
			if problems > 0 {
				return &ExitError{Code: ExitFindings}
			}
			return nil
		},
	}
}
