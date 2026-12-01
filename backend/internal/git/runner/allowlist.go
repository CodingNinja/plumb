package runner

import (
	"slices"
	"strings"
)

// readOnly are subcommands that never write to the repository or the network, whatever their arguments (apart from
// the global --output check in permitted). Porcelain `diff` is not here: on git 2.40.1 any `git diff` that compares
// the worktree rewrites .git/index even with GIT_OPTIONAL_LOCKS=0, so readers use diff-tree, diff-index and
// diff-files (decisions/m2-go-04-readonly-allowlist.md).
var readOnly = []string{
	"status", "ls-files", "ls-tree", "rev-parse", "rev-list", "log", "show", "diff-tree", "diff-index", "diff-files",
	"cat-file", "for-each-ref", "show-ref", "merge-base", "blame", "check-ignore", "check-attr", "name-rev",
	"shortlog", "count-objects", "var", "version", "--version", "check-ref-format", "cherry", "range-diff",
	"whatchanged", "verify-commit",
}

// configReads are the `git config` actions that only read; configWrites are refused even next to one of them.
// --show-origin and --show-scope are modifiers, not actions: without a real action git treats `config --show-scope k v`
// as a write. With a real read action present git refuses a second action, abbreviated or not.
var (
	configReads = []string{
		"--get", "--get-all", "--get-regexp", "--list", "-l", "--get-urlmatch",
	}
	configWrites = []string{
		"--add", "--unset", "--unset-all", "--replace-all", "--edit", "-e", "--rename-section", "--remove-section",
	}
)

// permitted reports whether args (subcommand first) is a read-only git command the runner may start. It is the one
// chokepoint for the §10.2 "Never" list (fetch including lazy fetch, gc, commit-graph writes, maintenance, anything
// writing .git/index; rule 5), so it holds even when a caller is wrong. Unknown subcommands, global options in front
// of the subcommand and any --output (which writes a file) are refused.
func permitted(args []string) bool {
	if len(args) == 0 {
		return false
	}
	command, rest := args[0], args[1:]
	if slices.ContainsFunc(rest, func(a string) bool { return a == "--output" || strings.HasPrefix(a, "--output=") }) {
		return false
	}
	first := ""
	if len(rest) > 0 {
		first = rest[0]
	}
	switch command {
	case "config":
		return slices.ContainsFunc(rest, isIn(configReads)) && !slices.ContainsFunc(rest, isIn(configWrites))
	case "fsmonitor--daemon":
		return first == "status"
	case "worktree":
		return first == "list"
	case "stash":
		return first == "list" || first == "show"
	case "reflog":
		return first == "" || first == "show"
	case "hash-object":
		return hashObjectReads(rest)
	case "describe":
		// --dirty refreshes and rewrites .git/index (measured on git 2.40.1; --broken does not). git accepts unique
		// abbreviations of long options, so refuse every prefix that could still name them.
		return !slices.ContainsFunc(rest, func(a string) bool {
			return abbreviates(a, "--dirty", 4)
		})
	case "symbolic-ref":
		// Reading takes one ref name and these options; anything else (-d, --del, -qd, -m) can rewrite or delete a ref.
		return symbolicRefReads(rest)
	case "grep":
		// -O / --open-files-in-pager starts a program: refuse its abbreviations and any short cluster holding O.
		return !slices.ContainsFunc(rest, func(a string) bool {
			if abbreviates(a, "--open-files-in-pager", 4) {
				return true
			}
			return len(a) > 1 && a[0] == '-' && a[1] != '-' && strings.Contains(a, "O")
		})
	default:
		return slices.Contains(readOnly, command)
	}
}

func isIn(set []string) func(string) bool {
	return func(a string) bool { return slices.Contains(set, a) }
}

// abbreviates reports whether arg (before any '=') is a prefix of the long option full that is at least minLen long.
// git's parse-options accepts any unique prefix, so a deny rule on the full name alone is not enough.
func abbreviates(arg, full string, minLen int) bool {
	name, _, _ := strings.Cut(arg, "=")
	return len(name) >= minLen && strings.HasPrefix(full, name)
}

// hashObjectReads allows only options that cannot write: -t <type>, --stdin, --no-filters, --literally and --path.
// Short clusters such as -wtblob and abbreviations are not in the list, so they are refused.
func hashObjectReads(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return true
		case a == "-t" || a == "--path":
			i++ // its value
			if i >= len(args) {
				return false
			}
		case a == "--stdin" || a == "--no-filters" || a == "--literally" || strings.HasPrefix(a, "--path="):
		case strings.HasPrefix(a, "-t") && !strings.HasPrefix(a, "--") && !strings.Contains(a, "w"):
			// -tblob: the value is attached; a 'w' in it would be a type name git rejects anyway.
		case strings.HasPrefix(a, "-"):
			return false
		}
	}
	return true
}

// symbolicRefReads allows -q, --quiet, --short, --recurse, --no-recurse and exactly one ref name.
func symbolicRefReads(args []string) bool {
	names := 0
	for _, a := range args {
		switch {
		case a == "-q" || a == "--quiet" || a == "--short" || a == "--recurse" || a == "--no-recurse":
		case strings.HasPrefix(a, "-"):
			return false
		default:
			names++
		}
	}
	return names == 1
}
