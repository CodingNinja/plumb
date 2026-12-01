package objects

import (
	"bytes"
	"context"
	"iter"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
)

// StatusHeader is the `# branch.*` block of `status --porcelain=v2 --branch`.
type StatusHeader struct {
	OID      core.ObjectID // the commit HEAD points at; zero on an unborn branch
	Head     string        // branch name; "" when detached
	Detached bool
	Upstream string // "" when none
	HasAhead bool   // Ahead and Behind are only meaningful when the branch has an upstream
	Ahead    int
	Behind   int
}

// StatusReport is a whole status: the header (when asked for) and the entries.
type StatusReport struct {
	Header  StatusHeader
	Entries []repo.StatusEntry
}

// StatusReader runs `git status --porcelain=v2 -z --untracked-files=all --no-renames` (§10.2). Renames are not
// detected by git here; Plumb pairs them by blob id. Ignored files are never listed (the command has no
// --ignored), but a `!` record would be skipped.
type StatusReader struct{ target Target }

// NewStatusReader returns a reader for the repository in target.
func NewStatusReader(target Target) *StatusReader { return &StatusReader{target: target} }

// Entries yields the changed, unmerged and untracked paths. Stopping early ends the git process.
func (r *StatusReader) Entries(ctx context.Context) iter.Seq2[repo.StatusEntry, error] {
	return r.walk(ctx, false, nil)
}

// Read collects the entries and, with withHeader, parses the branch header too (`--branch` is added then).
func (r *StatusReader) Read(ctx context.Context, withHeader bool) (StatusReport, error) {
	var report StatusReport
	onHeader := func(line []byte) error { return parseHeaderLine(&report.Header, line) }
	for entry, err := range r.walk(ctx, withHeader, onHeader) {
		if err != nil {
			return StatusReport{}, err
		}
		report.Entries = append(report.Entries, entry)
	}
	return report, nil
}

func (r *StatusReader) walk(ctx context.Context, withHeader bool, onHeader func([]byte) error) iter.Seq2[repo.StatusEntry, error] {
	args := []string{"status", "--porcelain=v2", "-z", "--untracked-files=all", "--no-renames"}
	if withHeader {
		args = append(args, "--branch")
	}
	return func(yield func(repo.StatusEntry, error) bool) {
		for record, err := range r.target.Runner.Records(ctx, r.target.invocation(args...), 0) {
			if err != nil {
				yield(repo.StatusEntry{}, err)
				return
			}
			if len(record) >= 2 && record[0] == '#' && record[1] == ' ' {
				if onHeader != nil {
					if err := onHeader(record[2:]); err != nil {
						yield(repo.StatusEntry{}, err)
						return
					}
				}
				continue
			}
			entry, keep, err := parseStatusRecord(record)
			if err != nil {
				yield(repo.StatusEntry{}, err)
				return
			}
			if keep && !yield(entry, nil) {
				return
			}
		}
	}
}

// parseHeaderLine reads `branch.oid <oid>|(initial)`, `branch.head <name>|(detached)`, `branch.upstream <name>`
// and `branch.ab +<n> -<m>`; other header lines are ignored.
func parseHeaderLine(h *StatusHeader, line []byte) error {
	key, value, _ := cut(line, ' ')
	switch string(key) {
	case "branch.oid":
		if string(value) == "(initial)" {
			h.OID = core.ObjectID{}
			return nil
		}
		oid, err := parseObjectID(value)
		h.OID = oid
		return err
	case "branch.head":
		h.Detached = string(value) == "(detached)"
		h.Head = ""
		if !h.Detached {
			h.Head = string(value)
		}
	case "branch.upstream":
		h.Upstream = string(value)
	case "branch.ab":
		plus, minus, ok := cut(value, ' ')
		ahead, okA := parseDecimal(bytes.TrimPrefix(plus, []byte("+")))
		behind, okB := parseDecimal(bytes.TrimPrefix(minus, []byte("-")))
		if !ok || !okA || !okB || len(plus) == 0 || plus[0] != '+' || len(minus) == 0 || minus[0] != '-' {
			return malformed("branch.ab", line)
		}
		h.HasAhead, h.Ahead, h.Behind = true, int(ahead), int(behind)
	}
	return nil
}

// parseStatusRecord parses a `1`, `u`, `?` or `!` record. keep is false for `!`. Paths come last, so they may hold
// spaces; a path that is a nested repository or directory keeps no trailing slash.
func parseStatusRecord(record []byte) (entry repo.StatusEntry, keep bool, err error) {
	if len(record) < 3 || record[1] != ' ' {
		return entry, false, malformed("status record", record)
	}
	switch record[0] {
	case '?', '!':
		path, err := parseRepoPath(record[2:])
		if err != nil || record[0] == '!' {
			return entry, false, err
		}
		return repo.StatusEntry{Kind: repo.StatusUntracked, Path: path}, true, nil
	case '1':
		return parseChanged(record)
	case 'u':
		return parseUnmerged(record)
	default:
		return entry, false, malformed("status record type", record)
	}
}

// parseChanged: `1 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <path>`.
func parseChanged(record []byte) (repo.StatusEntry, bool, error) {
	f := bytes.SplitN(record, []byte(" "), 9)
	if len(f) != 9 || len(f[1]) != 2 {
		return repo.StatusEntry{}, false, malformed("status record 1", record)
	}
	entry := repo.StatusEntry{Kind: repo.StatusTracked}
	var err error
	if entry.Staged, err = changeLetter(f[1][0], record); err != nil {
		return entry, false, err
	}
	if entry.Unstaged, err = changeLetter(f[1][1], record); err != nil {
		return entry, false, err
	}
	for i, dst := range []*repo.Mode{&entry.HeadMode, &entry.IndexMode, &entry.FileMode} {
		m, ok := parseOctal(f[3+i])
		if !ok {
			return entry, false, malformed("status mode", record)
		}
		*dst = repo.Mode(m)
	}
	if entry.HeadBlob, err = parseBlobID(f[6]); err != nil {
		return entry, false, err
	}
	if entry.IndexBlob, err = parseBlobID(f[7]); err != nil {
		return entry, false, err
	}
	entry.Path, err = parseRepoPath(f[8])
	return entry, err == nil, err
}

// parseUnmerged: `u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>`. A conflict has no single HEAD or index
// side, so only the worktree mode is kept (decisions/m2-go-08-status-unmerged.md).
func parseUnmerged(record []byte) (repo.StatusEntry, bool, error) {
	f := bytes.SplitN(record, []byte(" "), 11)
	if len(f) != 11 || len(f[1]) != 2 {
		return repo.StatusEntry{}, false, malformed("status record u", record)
	}
	entry := repo.StatusEntry{Kind: repo.StatusUnmerged}
	m, ok := parseOctal(f[6])
	if !ok {
		return entry, false, malformed("status mode", record)
	}
	entry.FileMode = repo.Mode(m)
	var err error
	entry.Path, err = parseRepoPath(f[10])
	return entry, err == nil, err
}

// changeLetter maps one XY letter: `.` is no change.
func changeLetter(c byte, record []byte) (repo.ChangeStatus, error) {
	if c == '.' {
		return 0, nil
	}
	if s := repo.ChangeStatus(c); s.Valid() {
		return s, nil
	}
	return 0, malformed("status letter", record)
}
