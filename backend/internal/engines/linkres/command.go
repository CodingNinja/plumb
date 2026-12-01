package linkres

import (
	"iter"
	"slices"
	"strings"
)

// relocating are the flags that point make or just at another directory or file.
var relocating = []string{"-C", "-f", "--directory", "--file", "--justfile", "--working-directory"}

var packageManagers = []string{"npm", "pnpm", "yarn", "bun"}

// builtinSubcommands are package-manager subcommands that need no script.
var builtinSubcommands = []string{
	"install", "i", "ci", "add", "remove", "rm", "uninstall", "test", "t", "start", "stop", "restart",
	"publish", "pack", "init", "update", "up", "upgrade", "link", "unlink", "audit", "outdated", "exec", "dlx", "x",
	"create", "config", "cache", "version", "help", "ls", "list", "why", "rebuild", "prune", "dedupe", "view", "info",
	"login", "logout", "whoami", "pkg", "store", "workspace", "workspaces", "run", "run-script", "bin", "root", "set",
	"get", "fund", "doctor", "explain", "diff", "search", "patch", "node", "global", "import",
}

// resolveCommand checks a command mention against the command facts. Only the
// commands the facts can speak for (package managers, make, just, ./scripts)
// can be missing; any other tool is taken as present.
func resolveCommand(l *Link, o Oracle) Resolution {
	line := strings.TrimSpace(firstNonEmpty(l.Destination, l.Raw))
	line = strings.TrimSpace(strings.TrimPrefix(line, "$ "))
	var facts *Commands
	for seg := range splitCommands(line) {
		if facts == nil {
			c := o.Commands()
			facts = &c
		}
		if !commandExists(strings.Fields(seg), facts, o) {
			return Resolution{Status: MissingCommand}
		}
	}
	return Resolution{Status: OK}
}

// splitCommands splits a command line at &&, ||, ; and |.
func splitCommands(line string) iter.Seq[string] {
	r := strings.NewReplacer("&&", "\x00", "||", "\x00", ";", "\x00", "|", "\x00")
	return func(yield func(string) bool) {
		for s := range strings.SplitSeq(r.Replace(line), "\x00") {
			if s = strings.TrimSpace(s); s != "" && !yield(s) {
				return
			}
		}
	}
}

func commandExists(f []string, facts *Commands, o Oracle) bool {
	for len(f) > 0 && isAssignment(f[0]) { // FOO=1 npm test
		f = f[1:]
	}
	if len(f) == 0 {
		return true
	}
	tool, args := f[0], f[1:]
	switch {
	case slices.Contains(packageManagers, tool):
		return packageManagerOK(tool, args, facts)
	case tool == "make":
		return targetsOK(args, facts.MakeTargets, false)
	case tool == "just":
		return targetsOK(args, facts.JustTargets, true)
	case strings.HasPrefix(tool, "./") && len(tool) > 2:
		p := strings.TrimPrefix(tool, "./")
		if _, ok := o.InTree(p); ok {
			return true
		}
		return o.IsDir(p)
	}
	return true
}

func isAssignment(s string) bool {
	i := strings.IndexByte(s, '=')
	return i > 0 && !strings.ContainsAny(s[:i], "/-.")
}

func packageManagerOK(pm string, args []string, facts *Commands) bool {
	if facts.PackageManager != "" && facts.PackageManager != pm {
		return false // the repo uses another package manager
	}
	args = nonFlags(args)
	if len(args) == 0 {
		return true
	}
	sub := args[0]
	if sub == "run" || sub == "run-script" {
		if len(args) == 1 {
			return true
		}
		return slices.Contains(facts.Scripts, args[1])
	}
	if slices.Contains(builtinSubcommands, sub) {
		return true
	}
	return slices.Contains(facts.Scripts, sub) // yarn x, pnpm x, bun x run scripts
}

// targetsOK checks make targets (every non-flag word) or the just recipe (the
// first non-flag word). A directory or file flag moves the lookup elsewhere,
// so the command is taken as present.
func targetsOK(args []string, known []string, firstOnly bool) bool {
	for _, a := range args {
		if slices.Contains(relocating, a) || strings.HasPrefix(a, "--directory=") || strings.HasPrefix(a, "--file=") {
			return true
		}
	}
	words := nonFlags(args)
	if firstOnly && len(words) > 1 {
		words = words[:1]
	}
	for _, w := range words {
		if strings.Contains(w, "=") {
			continue // make VAR=value
		}
		if !slices.Contains(known, w) {
			return false
		}
	}
	return true
}

// valueFlags are flags that take the next word as their value.
var valueFlags = []string{"--filter", "-F", "--prefix", "-w", "--workspace", "-C", "--directory", "-f", "--file", "--cwd", "--dir"}

// nonFlags drops flags and the values of flags that take a separate value.
// -j/--jobs take a value only when the next word is a number (GNU make).
func nonFlags(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case !strings.HasPrefix(a, "-"):
			out = append(out, a)
		case slices.Contains(valueFlags, a):
			i++
		case (a == "-j" || a == "--jobs") && i+1 < len(args) && isNumber(args[i+1]):
			i++
		}
	}
	return out
}

func isNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
