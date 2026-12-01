package parse

import (
	"path"
	"strings"
)

// Target is a link destination split and cleaned, the pure half of the
// resolver of APP_DESIGN §10.5: percent-decode, strip the query, pick the base
// directory, collapse "./" and "../". Looking the path up in a snapshot's tree
// is M3b's job.
type Target struct {
	// External is set for a destination with a URL scheme (http:, mailto:,
	// tel:, ...) or a scheme-relative "//host/..." one. Path and Anchor are
	// then empty: an external link is never inspected.
	External bool
	// Path is the repo-relative path, without a leading "/" or a trailing
	// "/" ("." is the repository root), or "" when the destination has no
	// path (a pure "#fragment", or an empty destination). When the path
	// climbs out of the repository it keeps its leading "../" so that
	// OutsideRepo reports it.
	Path string
	// Anchor is the percent-decoded fragment without "#", or "".
	Anchor string
}

// OutsideRepo reports whether a Target.Path (or links.target_path) escapes the
// repository: the cleaned path starts with "..".
func OutsideRepo(p string) bool { return p == ".." || strings.HasPrefix(p, "../") }

// NormalizeTarget splits dest, the destination of a link written in the
// document at docPath (repo-relative, "/" separated), the way GitHub resolves
// it: a destination starting with "/" is relative to the repository root,
// every other one to the document's directory.
func NormalizeTarget(docPath, dest string) Target {
	dest = strings.TrimSpace(dest)
	if hasScheme(dest) || strings.HasPrefix(dest, "//") {
		return Target{External: true}
	}
	var t Target
	if i := strings.IndexByte(dest, '#'); i >= 0 {
		t.Anchor = percentDecode(dest[i+1:])
		dest = dest[:i]
	}
	if dest == "" {
		return t
	}
	dest = percentDecode(stripQuery(dest))
	if dest == "" {
		return t
	}
	base := path.Dir(strings.TrimPrefix(docPath, "/"))
	if strings.HasPrefix(dest, "/") {
		base = "."
	}
	t.Path = path.Join(base, dest) // Join cleans: "./" and "../" are collapsed
	if t.Path == "" {
		t.Path = "."
	}
	return t
}

// stripQuery removes a "?query" suffix (the fragment is already cut off).
func stripQuery(s string) string {
	path, _, _ := strings.Cut(s, "?")
	return path
}

// percentDecode decodes %XX escapes; a "%" not followed by two hex digits is
// kept as written ("+" is not a space in a path).
func percentDecode(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b.WriteByte(unhex(s[i+1])<<4 | unhex(s[i+2]))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

// hasScheme reports whether s starts with a URL scheme ("https:", "mailto:").
func hasScheme(s string) bool {
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		case c == ':':
			return i > 1 // "C:" is a drive letter, not a scheme
		default:
			return false
		}
	}
	return false
}
