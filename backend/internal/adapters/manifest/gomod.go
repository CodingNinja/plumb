package manifest

import (
	"regexp"
	"strings"
)

var goDirective = regexp.MustCompile(`^(module|go|toolchain|require)\s+(.*)$`)

// parseGoMod reads go.mod: module path, go version, toolchain and the
// require lines (single and block form).
func parseGoMod(c *collector) {
	inRequire := false
	for i := 1; i <= c.lineCount(); i++ {
		s, _, _ := strings.Cut(c.line(i), "//")
		s = strings.TrimSpace(s)
		switch {
		case s == "":
			continue
		case inRequire:
			if s == ")" {
				inRequire = false
				continue
			}
			goRequire(c, s, i)
			continue
		}
		m := goDirective.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		arg := strings.TrimSpace(m[2])
		switch m[1] {
		case "module":
			name := unquote(arg)
			c.fact("go.module", name, i)
			c.root(name, "", i)
		case "go":
			c.fact("go.version", arg, i)
		case "toolchain":
			c.fact("go.toolchain", strings.TrimPrefix(arg, "go"), i)
		case "require":
			if arg == "(" {
				inRequire = true
			} else if after, ok := strings.CutPrefix(arg, "("); ok {
				goRequire(c, strings.TrimSpace(strings.TrimSuffix(after, ")")), i)
			} else {
				goRequire(c, arg, i)
			}
		}
	}
}

func goRequire(c *collector, s string, line int) {
	f := strings.Fields(s)
	if len(f) >= 2 {
		c.dep("go", unquote(f[0]), f[1], line)
	}
}
