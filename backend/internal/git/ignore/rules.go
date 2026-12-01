package ignore

import (
	"bytes"
	"path"
	"strings"
)

// rule is one parsed gitignore line.
type rule struct {
	g        *glob
	negate   bool
	dirOnly  bool
	anchored bool // the pattern had a slash: match the path relative to the file's directory, not the basename
}

// parseFile parses the content of one ignore file. Lines that are blank or comments yield no rule.
func parseFile(data []byte) []rule {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var rules []rule
	for line := range strings.SplitSeq(string(data), "\n") {
		if r, ok := parseLine(line); ok {
			rules = append(rules, r)
		}
	}
	return rules
}

func parseLine(line string) (rule, bool) {
	line = strings.TrimSuffix(line, "\r")
	if line == "" || line[0] == '#' {
		return rule{}, false
	}
	line = trimTrailingSpaces(line)
	var r rule
	if line != "" && line[0] == '!' {
		r.negate = true
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = line[:len(line)-1]
	}
	if line == "" {
		return rule{}, false
	}
	r.anchored = strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	r.g = compileGlob(line)
	return r, true
}

// trimTrailingSpaces removes trailing spaces that are not escaped by a backslash (git's trim_trailing_spaces).
func trimTrailingSpaces(s string) string {
	end := len(s)
	for end > 0 && s[end-1] == ' ' {
		backslashes := 0
		for k := end - 2; k >= 0 && s[k] == '\\'; k-- {
			backslashes++
		}
		if backslashes%2 == 1 {
			break
		}
		end--
	}
	return s[:end]
}

// matches reports whether the rule's pattern matches rel, a slash-separated path relative to the directory of the
// ignore file that holds the rule.
func (r *rule) matches(rel string, isDir, fold bool) bool {
	if r.dirOnly && !isDir {
		return false
	}
	if !r.anchored {
		rel = path.Base(rel)
	}
	return r.g.match(rel, fold)
}
