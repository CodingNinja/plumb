package agentinstr

import (
	"bytes"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// scopeGlob is the scope of the directives of one file for one entry: a
// directory subtree for dir-scoped files, "**" for the whole repository, and
// for front matter scopes the listed globs joined by "," ("**" when the key
// named by AlwaysKey is true, "" when the file names no scope: the tool
// attaches it by hand or when the model asks for it).
func scopeGlob(e *Entry, path core.RepoPath, fm frontmatterView) string {
	switch e.Scope {
	case ScopeDir:
		dir := strings.TrimSuffix(strings.TrimSuffix(path.String(), path.Base()), "/")
		if dir == "" {
			return "**"
		}
		return dir + "/**"
	case ScopeFrontmatter:
		if e.AlwaysKey != "" && fm.bool(e.AlwaysKey) {
			return "**"
		}
		return strings.Join(fm.list(e.GlobsKey), ",")
	default:
		return "**"
	}
}

// frontmatterView reads a few keys of a file's front matter, from the parsed
// block when there is one and otherwise from a lenient line scan: Cursor
// writes "globs: **/*.ts" unquoted, which YAML reads as an alias and rejects.
type frontmatterView struct {
	parsed *doc.Frontmatter
	lines  map[string]string
}

func newFrontmatterView(c *doc.Frontmatter, src []byte) frontmatterView {
	if c != nil {
		return frontmatterView{parsed: c}
	}
	return frontmatterView{lines: scanFrontmatter(src)}
}

// scanFrontmatter reads "key: value" lines between the leading "---" fences.
func scanFrontmatter(src []byte) map[string]string {
	src = bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	out := map[string]string{}
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return out
	}
	for _, l := range lines[1:] {
		if strings.TrimRight(l, " \t") == "---" {
			return out
		}
		if k, v, ok := strings.Cut(l, ":"); ok && !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return map[string]string{} // unterminated block: no front matter
}

func (f frontmatterView) bool(key string) bool {
	if f.parsed != nil {
		v, ok := f.parsed.Lookup(key)
		return ok && strings.EqualFold(v.Text, "true")
	}
	return strings.EqualFold(unquote(f.lines[key]), "true")
}

// list returns the globs under key: a YAML list, or a string split at commas.
func (f frontmatterView) list(key string) []string {
	var raw []string
	if f.parsed != nil {
		v, ok := f.parsed.Lookup(key)
		switch {
		case !ok:
		case v.Kind == doc.ValueList:
			for _, it := range v.Items {
				raw = append(raw, it.Text)
			}
		default:
			raw = []string{v.Text}
		}
	} else if s, ok := f.lines[key]; ok {
		raw = []string{strings.Trim(s, "[]")}
	}
	out := []string{}
	for _, r := range raw {
		for g := range strings.SplitSeq(r, ",") {
			if g = unquote(strings.TrimSpace(g)); g != "" {
				out = append(out, g)
			}
		}
	}
	return out
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
