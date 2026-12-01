package runner

import (
	"strings"

	"plumb.app/backend/internal/git/contract"
)

// dubiousOwnershipPrefix is git's stable message (under LC_ALL=C); the path follows in single quotes up to the
// line's last quote (decisions/verify/V48.md).
const (
	dubiousOwnershipPrefix = "fatal: detected dubious ownership in repository at '"
	notARepositoryPrefix   = "fatal: not a git repository"
)

// classify turns a non-zero exit into the contract's error (decisions/m2-02-nonzero-exit-throws.md).
func classify(code int, stderr []byte) error {
	text := string(stderr)
	if path, ok := dubiousOwnershipPath(text); ok {
		return &contract.DubiousOwnershipError{Path: path, FixLine: SafeDirectoryFixLine(path)}
	}
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, notARepositoryPrefix) {
			return contract.ErrNotARepository
		}
	}
	return &contract.ExitError{Code: code, Stderr: text}
}

// dubiousOwnershipPath is the repository path of a `fatal: detected dubious ownership in repository at '<path>'`
// line: everything between the opening quote and the line's last quote (git does not escape quotes in it).
func dubiousOwnershipPath(stderr string) (string, bool) {
	for line := range strings.Lines(stderr) {
		rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), dubiousOwnershipPrefix)
		if !ok {
			continue
		}
		end := strings.LastIndexByte(rest, '\'')
		if end <= 0 {
			return "", false
		}
		return rest[:end], true
	}
	return "", false
}

// SafeDirectoryFixLine is the exact line the user can run to trust path (§4.5.1). Plumb never runs it. The path is
// shell-quoted only when a shell would interpret one of its characters (decisions/m2-02-fix-line-quoting.md).
func SafeDirectoryFixLine(path string) string {
	return "git config --global --add safe.directory " + shellQuote(path)
}

func shellQuote(s string) string {
	plain := s != "" && strings.IndexFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("/._-+@%:,=", r)
	}) < 0
	if plain {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
