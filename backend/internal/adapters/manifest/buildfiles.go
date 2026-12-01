package manifest

import (
	"regexp"
	"strconv"
	"strings"

	srccontract "plumb.app/backend/internal/source/contract"
)

var (
	makeRule = regexp.MustCompile(`^([^\s:=#.$%(][^:=#$%(]*?)\s*:(?:[^=:]|$)`)
	makeSkip = map[string]bool{
		"ifeq": true, "ifneq": true, "ifdef": true, "ifndef": true, "else": true, "endif": true, "include": true,
		"define": true, "endef": true, "export": true, "override": true, "vpath": true, "unexport": true,
	}
)

// firstRecipe returns the first non-empty recipe line under line i (lines
// indented by a tab or spaces), with the silencing prefixes removed.
func firstRecipe(c *collector, i int, prefix string) string {
	for j := i + 1; j <= c.lineCount(); j++ {
		s := c.line(j)
		if strings.TrimSpace(s) == "" {
			continue
		}
		if s[0] != '\t' && s[0] != ' ' {
			return ""
		}
		t := strings.TrimSpace(s)
		if strings.HasPrefix(t, "#") {
			continue
		}
		return strings.TrimLeft(t, prefix)
	}
	return ""
}

// parseMakefile reads Makefile targets: "make:<target>" with the first recipe
// line (or the prerequisites when there is no recipe) as the value. Pattern
// rules, special targets (.PHONY) and variable assignments are skipped.
func parseMakefile(c *collector) {
	for i := 1; i <= c.lineCount(); i++ {
		s := c.line(i)
		if s == "" || s[0] == '\t' || s[0] == ' ' {
			continue
		}
		if w, _, _ := strings.Cut(s, " "); makeSkip[w] {
			continue
		}
		m := makeRule.FindStringSubmatchIndex(s)
		if m == nil {
			continue
		}
		names := strings.Fields(s[m[2]:m[3]])
		value := firstRecipe(c, i, "@-+ ")
		if value == "" {
			value = strings.TrimSpace(strings.SplitN(s[m[3]:], "#", 2)[0])
			value = strings.TrimSpace(strings.TrimPrefix(value, ":"))
		}
		for _, name := range names {
			addTarget(c, "make", name, value, i)
		}
	}
}

func addTarget(c *collector, prefix, name, value string, line int) {
	before := len(c.out.Facts)
	c.fact(prefix+":"+name, value, line)
	if len(c.out.Facts) > before {
		c.symbol(srccontract.SymbolMakeTarget, name, value, line)
	}
}

var (
	justRecipe = regexp.MustCompile(`^@?([A-Za-z_][A-Za-z0-9_-]*)((?:\s+[^:\s][^:]*?)?)\s*:([^=].*|)$`)
	justSkip   = map[string]bool{"set": true, "import": true, "alias": true, "mod": true, "export": true, "default": true}
)

// parseJustfile reads justfile recipes: "just:<recipe>" with the first body
// line (or the dependencies when the recipe has no body) as the value.
func parseJustfile(c *collector) {
	for i := 1; i <= c.lineCount(); i++ {
		s := c.line(i)
		if s == "" || s[0] == ' ' || s[0] == '\t' || s[0] == '#' {
			continue
		}
		m := justRecipe.FindStringSubmatch(s)
		if len(m) == 0 || justSkip[m[1]] {
			continue
		}
		value := firstRecipe(c, i, "@-")
		if value == "" {
			value = strings.TrimSpace(m[3])
		}
		addTarget(c, "just", m[1], value, i)
	}
}

var dockerFrom = regexp.MustCompile(`(?i)^FROM\s+(?:--\S+\s+)*(\S+)(?:\s+AS\s+(\S+))?`)

// parseDockerfile reads FROM lines. The first real base image is
// docker.base_image; later stages are docker.stage:<alias or number>.
// "scratch" and references to earlier stages are not images.
func parseDockerfile(c *collector) {
	stages := map[string]bool{}
	n := 0
	var logical strings.Builder
	startLine := 0
	flush := func() {
		s := strings.TrimSpace(logical.String())
		logical.Reset()
		m := dockerFrom.FindStringSubmatch(s)
		if m == nil {
			return
		}
		n++
		alias := strings.ToLower(m[2])
		image := m[1]
		real := !strings.EqualFold(image, "scratch") && !stages[strings.ToLower(image)]
		if alias != "" {
			stages[alias] = true
		}
		if !real {
			return
		}
		if _, first := c.seen["docker.base_image"]; !first {
			c.fact("docker.base_image", image, startLine)
			return
		}
		name := alias
		if name == "" {
			name = strconv.Itoa(n)
		}
		c.fact("docker.stage:"+name, image, startLine)
	}
	for i := 1; i <= c.lineCount(); i++ {
		s := strings.TrimSpace(c.line(i))
		if logical.Len() == 0 {
			if s == "" || strings.HasPrefix(s, "#") {
				continue
			}
			startLine = i
		} else if strings.HasPrefix(s, "#") {
			continue
		}
		if t, ok := strings.CutSuffix(s, "\\"); ok {
			logical.WriteString(t + " ")
			continue
		}
		logical.WriteString(s)
		flush()
	}
	if logical.Len() > 0 {
		flush()
	}
}
