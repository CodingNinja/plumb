package proposals

import (
	"crypto/sha1" //nolint:gosec // git blob ids are SHA-1 by definition, not a security use
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// errNoFit reports a patch whose context or removed lines are not in the file: the change no longer fits.
var errNoFit = errors.New("the change no longer fits the file")

// blobID is the git blob id of content: SHA-1 for a 40-hex base, SHA-256 for a 64-hex one (sha256 repositories).
func blobID(content []byte, like string) string {
	header := "blob " + strconv.Itoa(len(content)) + "\x00"
	if len(like) == 64 {
		h := sha256.New()
		h.Write([]byte(header))
		h.Write(content)
		return hex.EncodeToString(h.Sum(nil))
	}
	h := sha1.New() //nolint:gosec // see the import
	h.Write([]byte(header))
	h.Write(content)
	return hex.EncodeToString(h.Sum(nil))
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// hunk is one @@ block of a unified diff.
type hunk struct {
	oldStart int // 1-based; 0 for an empty old side
	lines    []string
}

// maxHunks bounds the hunks of one patch (the payload is at most 200 KB anyway).
const maxHunks = 2000

// parsePatch reads the hunks of a unified diff for one file. File headers (diff --git, index, ---, +++) are
// skipped; a second file in the patch is refused.
func parsePatch(patch string) ([]hunk, error) {
	var hs []hunk
	files := 0
	for _, line := range strings.Split(strings.ReplaceAll(patch, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "--- "):
			files++
			if files > 1 {
				return nil, errors.New("the patch changes more than one file: send one propose_change per file")
			}
		case strings.HasPrefix(line, "+++ "), strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "index "),
			strings.HasPrefix(line, "new file mode"), strings.HasPrefix(line, "deleted file mode"):
		case strings.HasPrefix(line, "@@"):
			start, err := hunkStart(line)
			if err != nil {
				return nil, err
			}
			if len(hs) == maxHunks {
				return nil, errors.New("the patch has too many hunks")
			}
			hs = append(hs, hunk{oldStart: start})
		case len(hs) == 0:
			// text before the first hunk (a commit message, for example) is ignored
		case line == `\ No newline at end of file`:
		case line == "":
			// a blank context line whose leading space was trimmed by the sender, or the patch's last newline
			hs[len(hs)-1].lines = append(hs[len(hs)-1].lines, " ")
		case line[0] == ' ' || line[0] == '-' || line[0] == '+':
			hs[len(hs)-1].lines = append(hs[len(hs)-1].lines, line)
		default:
			return nil, fmt.Errorf("the patch has a line that is not part of a unified diff: %q", clip(line, 60))
		}
	}
	if len(hs) == 0 {
		return nil, errors.New("the patch has no @@ hunk: send a unified diff, or new_content")
	}
	// Drop trailing blank context: the patch's final newline produces one, and trailing context never changes where
	// a hunk applies.
	for i := range hs {
		h := &hs[i]
		for len(h.lines) > 0 && h.lines[len(h.lines)-1] == " " {
			h.lines = h.lines[:len(h.lines)-1]
		}
	}
	return hs, nil
}

func hunkStart(line string) (int, error) {
	// @@ -l,s +l,s @@
	f := strings.Fields(line)
	if len(f) < 3 || !strings.HasPrefix(f[1], "-") {
		return 0, fmt.Errorf("the patch has a malformed hunk header: %q", clip(line, 60))
	}
	n, _, _ := strings.Cut(f[1][1:], ",")
	v, err := strconv.Atoi(n)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("the patch has a malformed hunk header: %q", clip(line, 60))
	}
	return v, nil
}

// maxFuzz is how far from its stated line a hunk may be found (lines above or below).
const maxFuzz = 200

// applyPatch applies the hunks to content. Every context and removed line must match exactly; a hunk may sit up to
// maxFuzz lines from where its header says. errNoFit when one does not.
func applyPatch(content string, hs []hunk) (string, error) {
	trailingNL := content == "" || strings.HasSuffix(content, "\n")
	src := splitLines(content)
	var out []string
	pos := 0 // next unread line of src
	for _, h := range hs {
		var old, repl []string
		for _, l := range h.lines {
			switch l[0] {
			case ' ':
				old, repl = append(old, l[1:]), append(repl, l[1:])
			case '-':
				old = append(old, l[1:])
			case '+':
				repl = append(repl, l[1:])
			}
		}
		at := find(src, old, pos, max(h.oldStart-1, 0))
		if at < 0 {
			return "", errNoFit
		}
		out = append(out, src[pos:at]...)
		out = append(out, repl...)
		pos = at + len(old)
	}
	out = append(out, src[pos:]...)
	s := strings.Join(out, "\n")
	if trailingNL && len(out) > 0 {
		s += "\n"
	}
	return s, nil
}

// find is the index at or after from where old starts in src, nearest to want; -1 when nowhere within maxFuzz.
func find(src, old []string, from, want int) int {
	matches := func(i int) bool {
		if i < from || i+len(old) > len(src) {
			return false
		}
		for j := range old {
			if src[i+j] != old[j] {
				return false
			}
		}
		return true
	}
	for d := 0; d <= maxFuzz; d++ {
		if matches(want + d) {
			return want + d
		}
		if d > 0 && matches(want-d) {
			return want - d
		}
	}
	return -1
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// unifiedDiff is a one-hunk unified diff from old to new for path (the "Copy patch" of a new_content proposal):
// the common prefix and suffix are context (at most three lines each side), the middle is replaced.
func unifiedDiff(path, oldText, newText string) string {
	if oldText == newText {
		return ""
	}
	a, b := splitLines(oldText), splitLines(newText)
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	const ctx = 3
	lo := max(p-ctx, 0)
	hiA, hiB := min(len(a)-s+ctx, len(a)), min(len(b)-s+ctx, len(b))
	var w strings.Builder
	from, to := "a/"+path, "b/"+path
	if oldText == "" {
		from = "/dev/null"
	}
	fmt.Fprintf(&w, "--- %s\n+++ %s\n", from, to)
	fmt.Fprintf(&w, "@@ -%s +%s @@\n", span(lo, hiA-lo), span(lo, hiB-lo))
	for _, l := range a[lo:p] {
		w.WriteString(" " + l + "\n")
	}
	for _, l := range a[p : len(a)-s] {
		w.WriteString("-" + l + "\n")
	}
	for _, l := range b[p : len(b)-s] {
		w.WriteString("+" + l + "\n")
	}
	for _, l := range a[len(a)-s : hiA] {
		w.WriteString(" " + l + "\n")
	}
	return w.String()
}

func span(start, n int) string {
	if n == 0 {
		return strconv.Itoa(start) + ",0"
	}
	return strconv.Itoa(start+1) + "," + strconv.Itoa(n)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
