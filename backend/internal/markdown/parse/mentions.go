package parse

import (
	"strings"
)

// commandTools is the lexicon of command mentions: the first word of a code
// span or a shell-block line that makes it a command (one table, extend here).
var commandTools = setOf(
	"npm", "npx", "pnpm", "yarn", "bun", "bunx", "node", "deno",
	"make", "cmake", "ninja", "just", "task", "rake", "bundle", "gem", "ruby",
	"swift", "xcodebuild", "xcrun", "brew",
	"go", "cargo", "rustc", "rustup",
	"python", "python3", "pip", "pip3", "pipx", "uv", "poetry", "pytest", "tox",
	"docker", "docker-compose", "kubectl", "helm", "terraform",
	"git", "gh",
	"mvn", "gradle", "java", "dotnet",
	"bash", "sh", "zsh",
)

// shellLanguages are the info-string languages of fenced blocks whose lines
// are read as shell commands ("" is a fence without a language).
var shellLanguages = setOf("", "sh", "shell", "bash", "zsh", "fish", "console", "shell-session", "shellsession", "terminal")

// fileExtensions are the extensions that make a bare word a path candidate.
var fileExtensions = setOf(
	"md", "markdown", "mdx", "txt", "rst", "adoc",
	"go", "mod", "sum", "swift", "m", "mm", "h", "c", "cc", "cpp", "hpp", "rs", "java", "kt", "rb", "php", "cs",
	"py", "js", "jsx", "mjs", "cjs", "ts", "tsx", "sh", "bash", "zsh", "sql", "lua", "pl",
	"json", "yaml", "yml", "toml", "xml", "plist", "ini", "cfg", "conf", "env", "lock", "proto", "xcconfig", "entitlements",
	"html", "htm", "css", "scss", "svg", "png", "jpg", "jpeg", "gif", "pdf", "csv", "log", "mmd",
)

// supersedesWords matches the sentence of a link that says it replaces or is
// replaced (links.context_supersedes, APP_DESIGN §9.1).
var supersedesWords = []string{"supersed", "replac", "obsolet", "deprecat", "see instead"}

func setOf(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isIdent(c byte) bool  { return isLetter(c) || isDigit(c) || c == '_' }

// isURL reports whether s is a bare http(s), ftp or www. URL with no spaces.
func isURL(s string) bool {
	low := strings.ToLower(s)
	for _, p := range []string{"http://", "https://", "ftp://", "www."} {
		if strings.HasPrefix(low, p) && len(s) > len(p) {
			return !strings.ContainsAny(s, " \t\n<>\"")
		}
	}
	return false
}

// commandLine reports whether s (trimmed, one line) is a command: its first
// word is in the lexicon, or is a "./script" path, and, unless alone is true,
// at least one more word follows ("`go`" in prose is a word, not a command).
func commandLine(s string, alone bool) bool {
	first, rest, hasRest := strings.Cut(s, " ")
	if !commandTools[first] && (!strings.HasPrefix(first, "./") || len(first) <= 2) {
		return false
	}
	return alone || (hasRest && strings.TrimSpace(rest) != "")
}

// stripLineSuffix strips a trailing ":12" or ":12:5" (a line and column) off a
// path mention.
func stripLineSuffix(s string) string {
	for range 2 {
		i := strings.LastIndexByte(s, ':')
		if i <= 0 || i == len(s)-1 {
			return s
		}
		for j := i + 1; j < len(s); j++ {
			if !isDigit(s[j]) {
				return s
			}
		}
		s = s[:i]
	}
	return s
}

// pathCandidate reports whether s looks like a repo path: no spaces, only path
// characters, a letter somewhere, and a "/" or a known file extension. In
// prose (strict) it must end in a known extension, so that "and/or" and
// "TCP/IP" stay words. A URL is not a path.
func pathCandidate(s string, strict bool) bool {
	if s == "" || s[0] == '-' || s[0] == '~' || isURL(s) || strings.Contains(s, "//") {
		return false
	}
	letter := false
	for i := range len(s) {
		c := s[i]
		switch {
		case isLetter(c):
			letter = true
		case isDigit(c), c == '.', c == '_', c == '-', c == '/', c == '@', c == '+':
		default:
			return false
		}
	}
	if !letter {
		return false
	}
	ext := hasKnownExt(s)
	if strict {
		return ext
	}
	return ext || strings.Contains(strings.Trim(s, "/"), "/")
}

// hasKnownExt reports whether the last element of s has a known extension and
// a non-empty stem.
func hasKnownExt(s string) bool {
	base := s[strings.LastIndexByte(s, '/')+1:]
	i := strings.LastIndexByte(base, '.')
	return i > 0 && fileExtensions[strings.ToLower(base[i+1:])]
}

// symbolCandidate returns the symbol name when s is a call (`parse_packet_v2()`,
// `decode(frame, 2)`) or a dotted member (`CanFrame.decode`, `a::b`), else "".
func symbolCandidate(s string) string {
	if i := strings.IndexByte(s, '('); i > 0 {
		if !strings.HasSuffix(s, ")") || strings.ContainsAny(s[i+1:len(s)-1], "()\n") {
			return ""
		}
		return identPath(s[:i], true)
	}
	if !strings.ContainsAny(s, ".:#") || strings.Contains(s, "/") || hasKnownExt(s) {
		return ""
	}
	return identPath(s, false)
}

// identPath checks that name is identifiers joined by ".", "::" or "#" (at
// least one joint unless call is true) and returns it, else "".
func identPath(name string, call bool) string {
	if ForeignDotted(name) {
		return ""
	}
	parts := 0
	for i := 0; i < len(name); {
		if !isLetter(name[i]) && name[i] != '_' {
			return ""
		}
		for i < len(name) && isIdent(name[i]) {
			i++
		}
		parts++
		switch {
		case i == len(name):
			continue
		case name[i] == '.' || name[i] == '#':
			i++
		case strings.HasPrefix(name[i:], "::"):
			i += 2
		default:
			return ""
		}
		if i == len(name) {
			return "" // dangling joint
		}
	}
	if parts == 0 || (parts == 1 && !call) {
		return ""
	}
	return name
}

// platformGlobals are the objects of browser and runtime platforms: a dotted
// word that starts with one ("navigator.standalone", "window.location") names
// that platform's API, not a symbol of this repository.
var platformGlobals = map[string]bool{
	"navigator": true, "window": true, "document": true, "console": true, "location": true,
	"history": true, "localstorage": true, "sessionstorage": true, "screen": true,
	"performance": true, "globalthis": true, "process": true, "self": true, "crypto": true,
	"indexeddb": true, "serviceworker": true, "caches": true,
}

// hostSuffixes are the last labels of a host name ("fish.local", "example.com").
var hostSuffixes = map[string]bool{
	"local": true, "localhost": true, "internal": true, "lan": true, "home": true, "test": true,
	"example": true, "invalid": true, "com": true, "org": true, "net": true, "io": true,
	"dev": true, "app": true, "edu": true, "gov": true, "co": true, "ai": true, "cloud": true,
}

// ForeignDotted reports whether name (a dotted word from prose or a code span) is a URL, a host name
// (optionally with a port) or a platform API, so it must never be matched to a symbol of the repository.
func ForeignDotted(name string) bool {
	low := strings.Trim(strings.TrimSpace(name), "`") // case matters: History.Add is code, navigator.x is not
	if low == "" {
		return false
	}
	if strings.Contains(low, "://") || strings.HasPrefix(strings.ToLower(low), "www.") {
		return true
	}
	if i := strings.IndexAny(low, ".["); i > 0 && platformGlobals[low[:i]] {
		return true
	}
	host := low
	if i := strings.LastIndexByte(host, ':'); i > 0 && i < len(host)-1 && allDigits(host[i+1:]) {
		host = host[:i] // a port
	}
	if i := strings.LastIndexByte(host, '.'); i > 0 && i < len(host)-1 {
		// Only an all-lowercase word looks like a host (fish.local), not an Exported.Name.
		if hostSuffixes[host[i+1:]] && host == strings.ToLower(host) && !strings.ContainsAny(host, "()#:_") {
			return true
		}
	}
	return false
}

func allDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
