package manifest

import (
	"regexp"
	"strings"
)

var (
	swiftTools   = regexp.MustCompile(`(?m)^//\s*swift-tools-version\s*:?\s*([0-9][0-9.]*)`)
	swiftPackage = regexp.MustCompile(`\bPackage\s*\(`)
	swiftTarget  = regexp.MustCompile(`\.(target|executableTarget|testTarget|plugin|macro|systemLibrary)\s*\(`)
	swiftDep     = regexp.MustCompile(`\.package\s*\(`)
	swiftLabel   = regexp.MustCompile(`(?s)^([A-Za-z_]\w*)\s*:\s*(.*)$`)
)

// swiftArg is one top-level argument of a call: its label ("" if none) and text.
type swiftArg struct{ label, text string }

// swiftCall returns the top-level arguments of the call whose "(" is at open
// in src (comments already masked),. Strings,
// nested parentheses, brackets and braces are respected.
func swiftCall(src []byte, open int) []swiftArg {
	var args []swiftArg
	depth, start := 0, open+1
	flush := func(end int) {
		t := strings.TrimSpace(string(src[start:end]))
		if t == "" {
			return
		}
		if m := swiftLabel.FindStringSubmatch(t); m != nil {
			args = append(args, swiftArg{m[1], strings.TrimSpace(m[2])})
			return
		}
		args = append(args, swiftArg{"", t})
	}
	for i := open; i < len(src); i++ {
		switch src[i] {
		case '"':
			for i++; i < len(src) && src[i] != '"' && src[i] != '\n'; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				flush(i)
				return args
			}
		case ',':
			if depth == 1 {
				flush(i)
				start = i + 1
			}
		}
	}
	return args
}

func swiftString(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1], true
	}
	return "", false
}

func swiftArgOf(args []swiftArg, label string) (string, bool) {
	for _, a := range args {
		if a.label == label {
			return a.text, true
		}
	}
	return "", false
}

// parsePackageSwift reads Package.swift by pattern (it is never executed):
// the swift-tools-version comment, the package name, the targets (module
// roots: path: or Sources/<name>, Tests/<name> for test targets) and the
// .package dependencies.
func parsePackageSwift(c *collector) {
	if m := swiftTools.FindSubmatchIndex(c.n.Text); m != nil {
		c.fact("swift.tools", string(c.n.Text[m[2]:m[3]]), c.lineAt(m[0]))
	}
	src := maskComments(c.n.Text, "//", true)
	if loc := swiftPackage.FindIndex(src); loc != nil {
		args := swiftCall(src, loc[1]-1)
		if name, ok := swiftArgOf(args, "name"); ok {
			if s, ok := swiftString(name); ok {
				c.fact("package.name", s, c.lineAt(loc[0]))
			}
		}
	}
	for _, m := range swiftTarget.FindAllSubmatchIndex(src, -1) {
		kind := string(src[m[2]:m[3]])
		args := swiftCall(src, m[1]-1)
		name, ok := swiftArgOf(args, "name")
		if !ok && len(args) > 0 && args[0].label == "" {
			name, ok = args[0].text, true
		}
		n, isStr := swiftString(name)
		if !ok || !isStr {
			continue
		}
		dir := "Sources/" + n
		if kind == "testTarget" {
			dir = "Tests/" + n
		}
		if p, ok := swiftArgOf(args, "path"); ok {
			if s, ok := swiftString(p); ok {
				dir = s
			}
		}
		c.root(n, dir, c.lineAt(m[0]))
	}
	for _, m := range swiftDep.FindAllIndex(src, -1) {
		args := swiftCall(src, m[1]-1)
		key, line := "", c.lineAt(m[0])
		var rest []string
		for _, a := range args {
			if s, ok := swiftString(a.text); ok && (a.label == "url" || a.label == "path") {
				key = s
				continue
			}
			if a.label == "name" {
				continue
			}
			if a.label != "" {
				rest = append(rest, a.label+": "+a.text)
			} else {
				rest = append(rest, a.text)
			}
		}
		if key != "" {
			c.dep("swiftpm", key, strings.Join(rest, ", "), line)
		}
	}
}
