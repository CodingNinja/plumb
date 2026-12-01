package claims

import (
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/markdown/doc"
)

// token is a checkable token found in a sentence, with its place in the sentence text.
type token struct {
	kind       doc.TokenKind
	value      string
	start, end int // byte offsets in the sentence
	// maskStart..maskEnd is the part the claim key masks; mask is the placeholder, or ""
	// for the kinds that stay in the key.
	maskStart, maskEnd int
	mask               string
}

const (
	maskNum = "<num>"
	maskHex = "<hex>"
	maskID  = "<id>"
)

const unitAlt = `ms|µs|us|ns|s|sec|secs|seconds|second|min|mins|minutes|hours|hour|hrs|days|day|` +
	`Hz|kHz|MHz|GHz|KB|MB|GB|TB|KiB|MiB|GiB|bytes|byte|bits|px|pt|fps|rps|qps|rpm|mV|mA|kW|mm|cm|km|kg`

// tightUnits are single capital letters, which count as units only when written straight after
// the number (5A, 3V), so prose such as "Option 2 A" is not a measurement.
const tightUnits = `B|V|A|W`

const fileExts = `go|md|swift|ts|tsx|js|jsx|json|yaml|yml|toml|sh|py|rs|c|h|cpp|sql|txt|html|css|mod|sum|lock|xml|proto|plist|cfg|ini|env|mjs|rb|java|kt`

var (
	reEndpointFull = regexp.MustCompile(`^(?:(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) )?/[A-Za-z0-9_\-./{}:]*$`)
	reEndpoint     = regexp.MustCompile(`\b(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) /[A-Za-z0-9_\-./{}:]*|(?:^|\s)(/(?:api|v\d+)/[A-Za-z0-9_\-./{}:]*)`)
	reVersion      = regexp.MustCompile(`\bv\d+(?:\.\d+)+(?:-[0-9A-Za-z.]+)?\b|\b\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?\b`)
	reVersionFull  = regexp.MustCompile(`^(?:v\d+(?:\.\d+)+|\d+\.\d+\.\d+)(?:-[0-9A-Za-z.]+)?$`)
	reHexFull      = regexp.MustCompile(`^(?:0x[0-9a-fA-F]+|[0-9a-f]{7,40})$`)
	reHex          = regexp.MustCompile(`\b0x[0-9a-fA-F]+\b|\b[0-9a-f]{7,40}\b`)
	reFlagFull     = regexp.MustCompile(`^(?:--[A-Za-z][\w-]*(?:=\S*)?|-[A-Za-z])$`)
	reFlag         = regexp.MustCompile(`(?:^|\s)(--[A-Za-z][\w-]*(?:=[^\s,;)]+)?|-[A-Za-z])\b`)
	reNumUnitFull  = regexp.MustCompile(`^(\d[\d,]*(?:\.\d+)?)(?:\s?(?:` + unitAlt + `|%)|(?:` + tightUnits + `))$`)
	reNumUnit      = regexp.MustCompile(`\b(\d[\d,]*(?:\.\d+)?)(?:\s?(?:` + unitAlt + `)|(?:` + tightUnits + `))\b|\b(\d+(?:\.\d+)?)\s?%`)
	rePathPlain    = regexp.MustCompile(`(?:\.{0,2}/|~/)?(?:[\w.\-]+/)+[\w.\-]*|\b[\w\-]+(?:\.[\w\-]+)*\.(?:` + fileExts + `)\b`)
	reDotted       = regexp.MustCompile(`^[A-Za-z_][\w-]*(?:\.[A-Za-z_][\w-]*)+$`)
	reUpperSnake   = regexp.MustCompile(`\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b`)
	reUpperSnakeF  = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`)
	reIdentPlain   = regexp.MustCompile(`\b[A-Za-z_]\w*(?:[.:]{1,2}[A-Za-z_]\w*)*\(\)|\b[a-z]+(?:[A-Z][a-z0-9]*)+\b|\b(?:[A-Z][a-z0-9]+){2,}\b|\b[a-z][a-z0-9]*(?:_[a-z0-9]+)+\b`)
	reIdentCode    = regexp.MustCompile(`^[A-Za-z_$@#][\w$.:<>\[\]()*&,-]*$`)
	// rePartCode is a part, model or chip code written in plain prose: upper-case letters and digits, starting
	// with a letter, with at least one digit and three characters (S12X, MC9S12XEP100, ARM64). §10.9 counts it as
	// a code identifier, and §10.19 keeps it verbatim, so "Our binnacle is S12X" is a claim (fp-27c).
	rePartCode = regexp.MustCompile(`\b[A-Z][A-Z0-9]*[0-9][A-Z0-9]*\b`)
	reNumber   = regexp.MustCompile(`\b\d[\d,]*(?:\.\d+)?\b`)
)

var commandWords = map[string]bool{
	"go": true, "make": true, "npm": true, "npx": true, "yarn": true, "pnpm": true, "git": true, "docker": true,
	"swift": true, "xcodebuild": true, "cargo": true, "pip": true, "python": true, "python3": true, "curl": true,
	"brew": true, "kubectl": true, "sqlite3": true, "gh": true, "bash": true, "sh": true, "node": true,
}

// brandNames look like identifiers (CamelCase) but are names of products.
var brandNames = map[string]bool{
	"GitHub": true, "GitLab": true, "JavaScript": true, "TypeScript": true, "YouTube": true, "LinkedIn": true,
	"OpenAPI": true, "PostgreSQL": true, "MacBook": true, "DevOps": true, "OpenAI": true, "iPhone": true,
	"iPad": true, "macOS": true, "iOS": true, "watchOS": true, "tvOS": true, "visionOS": true, "SwiftUI": true,
	"WebSocket": true, "MySQL": true, "FreeBSD": true,
}

var extSet = func() map[string]bool {
	m := map[string]bool{}
	for e := range strings.SplitSeq(fileExts, "|") {
		m[e] = true
	}
	return m
}()

// findTokens returns the checkable tokens of sentence in order of position. code lists the
// byte ranges of the sentence that came from code spans.
func findTokens(sentence string, code []seg) []token {
	var toks []token
	for _, c := range code {
		if t, ok := classifyCode(sentence[c.start:c.end], c.start); ok {
			t.start, t.end = c.start, c.end
			toks = append(toks, t)
		}
	}
	blocked := func(s, e int) bool {
		for _, c := range code {
			if s < c.end && c.start < e {
				return true
			}
		}
		for _, t := range toks {
			if s < t.end && t.start < e {
				return true
			}
		}
		return false
	}
	add := func(kind doc.TokenKind, s, e, ms, me int, mask string) {
		if e > s && !blocked(s, e) {
			toks = append(toks, token{kind: kind, value: sentence[s:e], start: s, end: e, maskStart: ms, maskEnd: me, mask: mask})
		}
	}
	for _, m := range reEndpoint.FindAllStringSubmatchIndex(sentence, -1) {
		s, e := m[0], m[1]
		if m[2] >= 0 {
			s = m[2]
		}
		add(doc.TokenEndpoint, s, trimTrailing(sentence, s, e), 0, 0, "")
	}
	for _, m := range reVersion.FindAllStringIndex(sentence, -1) {
		add(doc.TokenVersion, m[0], m[1], m[0], m[1], maskNum)
	}
	for _, m := range reHex.FindAllStringIndex(sentence, -1) {
		if v := sentence[m[0]:m[1]]; strings.HasPrefix(v, "0x") || hexLooksReal(v) {
			add(doc.TokenHex, m[0], m[1], m[0], m[1], maskHex)
		}
	}
	for _, m := range reFlag.FindAllStringSubmatchIndex(sentence, -1) {
		add(doc.TokenFlag, m[2], m[3], 0, 0, "")
	}
	for _, m := range reNumUnit.FindAllStringSubmatchIndex(sentence, -1) {
		ns, ne := m[2], m[3]
		if ns < 0 {
			ns, ne = m[4], m[5]
		}
		add(doc.TokenNumberUnit, m[0], m[1], ns, ne, maskNum)
	}
	for _, m := range rePathPlain.FindAllStringIndex(sentence, -1) {
		e := trimTrailing(sentence, m[0], m[1])
		if plainPathOK(sentence[m[0]:e]) {
			add(doc.TokenPath, m[0], e, 0, 0, "")
		}
	}
	for _, m := range reUpperSnake.FindAllStringIndex(sentence, -1) {
		add(doc.TokenConfigKey, m[0], m[1], 0, 0, "")
	}
	for _, m := range reIdentPlain.FindAllStringIndex(sentence, -1) {
		if !brandNames[sentence[m[0]:m[1]]] {
			add(doc.TokenIdentifier, m[0], m[1], m[0], m[1], maskID)
		}
	}
	for _, m := range rePartCode.FindAllStringIndex(sentence, -1) {
		if m[1]-m[0] >= 3 {
			add(doc.TokenIdentifier, m[0], m[1], m[0], m[1], maskID)
		}
	}
	slices.SortFunc(toks, func(a, b token) int { return a.start - b.start })
	return toks
}

func trimTrailing(s string, start, end int) int {
	for end > start && strings.IndexByte(".,;:)", s[end-1]) >= 0 {
		end--
	}
	return end
}

func hexLooksReal(v string) bool {
	digit, letter := false, false
	for i := range len(v) {
		if v[i] >= '0' && v[i] <= '9' {
			digit = true
		} else {
			letter = true
		}
	}
	return digit && letter
}

func plainPathOK(p string) bool {
	if strings.Contains(p, "://") || strings.HasPrefix(p, "//") {
		return false
	}
	if !strings.Contains(p, "/") {
		return true // a file name with a known extension
	}
	trimmed := strings.TrimRight(p, "/")
	last := trimmed[strings.LastIndexByte(trimmed, '/')+1:]
	if i := strings.LastIndexByte(last, '.'); i > 0 && extSet[last[i+1:]] {
		return true
	}
	return strings.Count(p, "/") >= 2 || strings.HasSuffix(p, "/") || strings.HasPrefix(p, "./") ||
		strings.HasPrefix(p, "../") || strings.HasPrefix(p, "~/")
}

// classifyCode classifies the whole text of a code span that starts at base in the sentence.
func classifyCode(raw string, base int) (token, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return token{}, false
	}
	lead := base + strings.Index(raw, s)
	mk := func(kind doc.TokenKind, mask string) (token, bool) {
		t := token{kind: kind, value: s}
		if mask != "" {
			t.mask, t.maskStart, t.maskEnd = mask, lead, lead+len(s)
		}
		return t, true
	}
	if m := reNumUnitFull.FindStringSubmatch(s); m != nil {
		t, _ := mk(doc.TokenNumberUnit, maskNum)
		t.maskEnd = lead + len(m[1])
		return t, true
	}
	if first, _, hasSpace := strings.Cut(strings.TrimPrefix(s, "$ "), " "); hasSpace && (commandWords[first] || strings.HasPrefix(s, "$ ")) {
		return mk(doc.TokenCommand, "")
	}
	switch {
	case strings.Contains(s, " "), strings.Contains(s, "://"):
		return token{}, false
	case reEndpointFull.MatchString(s) && (strings.HasPrefix(s, "/api") || strings.HasPrefix(s, "/v") || strings.ContainsAny(s, "{:")):
		return mk(doc.TokenEndpoint, "")
	case reFlagFull.MatchString(s):
		return mk(doc.TokenFlag, "")
	case reVersionFull.MatchString(s):
		return mk(doc.TokenVersion, maskNum)
	case reHexFull.MatchString(s) && (strings.HasPrefix(s, "0x") || hexLooksReal(s)):
		return mk(doc.TokenHex, maskHex)
	case strings.Contains(s, "/") && !strings.ContainsAny(s, "<>()"):
		return mk(doc.TokenPath, "")
	case reUpperSnakeF.MatchString(s):
		return mk(doc.TokenConfigKey, "")
	case reDotted.MatchString(s):
		if extSet[s[strings.LastIndexByte(s, '.')+1:]] {
			return mk(doc.TokenPath, "")
		}
		if s != strings.ToLower(s) {
			return mk(doc.TokenIdentifier, maskID)
		}
		return mk(doc.TokenConfigKey, "")
	case reIdentCode.MatchString(s):
		return mk(doc.TokenIdentifier, maskID)
	}
	return token{}, false
}
