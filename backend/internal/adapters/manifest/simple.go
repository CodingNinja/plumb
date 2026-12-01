package manifest

import (
	"regexp"
	"strings"
)

// lockfile makes the parser of a lock file that only says which package
// manager the repository uses: its presence is the fact (line 0).
func lockfile(manager string) func(*collector) {
	return func(c *collector) { c.fact("package_manager", manager, 0) }
}

var pnpmLockVersion = regexp.MustCompile(`^lockfileVersion:\s*['"]?([0-9][0-9.]*)`)

func parsePnpmLock(c *collector) {
	c.fact("package_manager", "pnpm", 0)
	for i := 1; i <= c.lineCount(); i++ {
		if m := pnpmLockVersion.FindStringSubmatch(c.line(i)); m != nil {
			c.fact("pnpm.lockfile_version", m[1], i)
			return
		}
	}
}

// versionPin makes the parser of a one-version file (.nvmrc, .node-version,
// .python-version): the first line that is not blank or a comment, without a
// leading "v".
func versionPin(key string) func(*collector) {
	return func(c *collector) {
		for i := 1; i <= c.lineCount(); i++ {
			s := strings.TrimSpace(c.line(i))
			if s == "" || strings.HasPrefix(s, "#") {
				continue
			}
			s, _, _ = strings.Cut(s, "#")
			s = strings.TrimSpace(s)
			if key == "node.version" {
				s = strings.TrimPrefix(s, "v")
			}
			c.fact(key, s, i)
			return
		}
	}
}

var toolVersionKeys = map[string]string{
	"nodejs": "node.version", "node": "node.version", "python": "python.version", "ruby": "ruby.version",
	"golang": "go.version", "rust": "rust.version", "java": "java.version",
}

// parseToolVersions reads asdf/mise .tool-versions: "<tool> <version>…" lines.
func parseToolVersions(c *collector) {
	for i := 1; i <= c.lineCount(); i++ {
		s, _, _ := strings.Cut(c.line(i), "#")
		f := strings.Fields(s)
		if len(f) < 2 {
			continue
		}
		key, ok := toolVersionKeys[f[0]]
		if !ok {
			key = f[0] + ".version"
		}
		c.fact(key, strings.TrimPrefix(f[1], "v"), i)
	}
}

var (
	pepName   = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*(.*)$`)
	pepNormal = regexp.MustCompile(`[-_.]+`)
)

// pythonDep adds a dependency from a PEP 508 requirement string.
func pythonDep(c *collector, req string, line int) {
	req, _, _ = strings.Cut(req, ";")
	if i := strings.Index(req, " #"); i >= 0 {
		req = req[:i]
	}
	m := pepName.FindStringSubmatch(req)
	if m == nil || (strings.Contains(req, "://") && !strings.Contains(req, " @ ")) {
		return
	}
	constraint := strings.TrimSpace(m[2])
	if after, ok := strings.CutPrefix(constraint, "@"); ok {
		constraint = strings.TrimSpace(after)
	}
	c.dep("pypi", strings.ToLower(pepNormal.ReplaceAllString(m[1], "-")), strings.ReplaceAll(strings.Trim(constraint, "()"), " ", ""), line)
}

// parseRequirements reads requirements*.txt: one requirement per line;
// options (-r, -e, --index-url) and URLs are skipped.
func parseRequirements(c *collector) {
	for i := 1; i <= c.lineCount(); i++ {
		s := strings.TrimSpace(c.line(i))
		if s == "" || strings.ContainsAny(s[:1], "#-./") {
			continue
		}
		pythonDep(c, s, i)
	}
}

var (
	gemRuby = regexp.MustCompile(`^\s*ruby\s+["']([^"']+)["']`)
	gemLine = regexp.MustCompile(`^\s*gem\s+["']([^"']+)["']((?:\s*,\s*["'][^"']*["'])*)`)
	quoted  = regexp.MustCompile(`["']([^"']*)["']`)
)

// parseGemfile reads a Gemfile: the ruby version and the gem lines.
func parseGemfile(c *collector) {
	c.fact("package_manager", "bundler", 0)
	for i := 1; i <= c.lineCount(); i++ {
		s := c.line(i)
		if m := gemRuby.FindStringSubmatch(s); m != nil {
			c.fact("ruby.version", m[1], i)
			continue
		}
		m := gemLine.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		var parts []string
		for _, q := range quoted.FindAllStringSubmatch(m[2], -1) {
			parts = append(parts, q[1])
		}
		c.dep("gem", m[1], strings.Join(parts, ", "), i)
	}
}
