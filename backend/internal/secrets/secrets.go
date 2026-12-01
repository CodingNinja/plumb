// Package secrets is the secret scanner of APP_DESIGN §13.4, shared by doc findings (safety.secret_in_doc@1),
// excerpt redaction and, later, hosted sends. It is pure: no I/O, no logging, no state. It never returns the text
// of a secret, only where it is; callers replace that span with a placeholder ⟦REDACTED:<rule>#n⟧ before anything
// is stored or sent.
package secrets

import (
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Rule names (the <rule> of the placeholder and the secret_rule of a finding's detail).
const (
	RuleAWSAccessKey   = "aws_access_key"
	RuleGitHubToken    = "github_token"
	RuleAnthropicKey   = "anthropic_key"
	RuleOpenAIKey      = "openai_key"
	RuleSlackToken     = "slack_token"
	RuleGoogleAPIKey   = "google_api_key"
	RuleStripeKey      = "stripe_secret_key"
	RulePrivateKey     = "private_key"
	RuleJWT            = "jwt"
	RuleBearer         = "bearer_token"
	RuleURLCredentials = "url_password"
	RuleGeneric        = "secret_assignment"
)

// Thresholds of the generic assignment rule (§13.4).
const (
	// GenericMinEntropy is the Shannon entropy, in bits per character, a generic value must exceed.
	GenericMinEntropy = 3.5
	// GenericMinLength is the shortest generic value flagged, in bytes.
	GenericMinLength = 16
)

// Hit is one secret: the rule that found it and the byte span of the secret itself (not the name it is assigned
// to), so masking keeps "AWS_KEY=" and replaces only the value.
type Hit struct {
	Rule       string
	Start, End int
}

// pattern is one rule: re matches, group (0 for the whole match) is the secret's span, minEntropy rejects
// low-randomness values (0: none), and placeholderCheck rejects example values such as "<token>".
type pattern struct {
	rule             string
	re               *regexp.Regexp
	group            int
	minEntropy       float64
	placeholderCheck bool
}

// patterns, most specific first: where two hits start at the same byte, the earlier rule wins.
var patterns = []pattern{
	{rule: RulePrivateKey, re: regexp.MustCompile(`-----BEGIN (?:RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY(?: BLOCK)?-----[A-Za-z0-9+/=\s:,-]{40,}?-----END (?:RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY(?: BLOCK)?-----`)},
	{rule: RuleAWSAccessKey, re: regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{rule: RuleGitHubToken, re: regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36,}\b`)},
	{rule: RuleGitHubToken, re: regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{22,}\b`)},
	{rule: RuleAnthropicKey, re: regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}`)},
	{rule: RuleStripeKey, re: regexp.MustCompile(`\b[sr]k_live_[0-9A-Za-z]{16,}\b`)},
	{rule: RuleOpenAIKey, re: regexp.MustCompile(`\bsk-(?:proj-|svcacct-|admin-)?[A-Za-z0-9_-]{20,}`), minEntropy: 3.0},
	{rule: RuleSlackToken, re: regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}`), minEntropy: 3.0},
	{rule: RuleGoogleAPIKey, re: regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
	{rule: RuleJWT, re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)},
	{rule: RuleBearer, re: regexp.MustCompile(`(?i)\bbearer\s+([A-Za-z0-9._~+/-]{16,}=*)`), group: 1, minEntropy: 3.0, placeholderCheck: true},
	{rule: RuleURLCredentials, re: regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9+.-]*://[^\s:/@]+:([^\s/@]+)@`), group: 1, placeholderCheck: true},
	{rule: RuleGeneric, re: regexp.MustCompile(`(?i)[A-Za-z0-9_.-]*(?:secret|token|password|passwd|api[_-]?key)[A-Za-z0-9_.-]*["']?\s*[:=]\s*["']?([^\s"'` + "`" + `,;<>(){}\[\]]{16,})`), group: 1, minEntropy: GenericMinEntropy, placeholderCheck: true},
}

// Scan returns the secrets in text, in order, without overlaps.
func Scan(text string) []Hit {
	type cand struct {
		Hit
		prio int
	}
	var cs []cand
	for prio, p := range patterns {
		for _, m := range p.re.FindAllStringSubmatchIndex(text, -1) {
			s, e := m[2*p.group], m[2*p.group+1]
			if s < 0 {
				continue
			}
			v := text[s:e]
			if p.minEntropy > 0 && Entropy(v) <= p.minEntropy {
				continue
			}
			if p.placeholderCheck && placeholder(v) {
				continue
			}
			if p.rule == RuleGeneric && !mixed(v) {
				continue
			}
			cs = append(cs, cand{Hit{Rule: p.rule, Start: s, End: e}, prio})
		}
	}
	slices.SortFunc(cs, func(a, b cand) int {
		if a.Start != b.Start {
			return a.Start - b.Start
		}
		if a.prio != b.prio {
			return a.prio - b.prio
		}
		return b.End - a.End
	})
	var out []Hit
	end := 0
	for _, c := range cs {
		if c.Start < end {
			continue
		}
		out = append(out, c.Hit)
		end = c.End
	}
	return out
}

// Mask returns text with every secret replaced by its placeholder.
func Mask(text string) string {
	r := Redact(text)
	return r.Text(0, len(text))
}

// Placeholder is the text that stands in for the n-th distinct secret of a rule (n from 1).
func Placeholder(rule string, n int) string {
	return "⟦REDACTED:" + rule + "#" + strconv.Itoa(n) + "⟧"
}

// Redaction is a document's secrets with their placeholders. Numbering is stable per document: the same secret
// value gets the same number wherever it appears, and distinct values of a rule are numbered in order of first
// appearance.
type Redaction struct {
	text string
	Hits []Hit
	// Placeholders[i] stands in for Hits[i].
	Placeholders []string
}

// Redact scans text and numbers its secrets.
func Redact(text string) Redaction {
	hits := Scan(text)
	r := Redaction{text: text, Hits: hits, Placeholders: make([]string, len(hits))}
	seen := map[string]map[string]int{}
	for i, h := range hits {
		byValue := seen[h.Rule]
		if byValue == nil {
			byValue = map[string]int{}
			seen[h.Rule] = byValue
		}
		n, ok := byValue[text[h.Start:h.End]]
		if !ok {
			n = len(byValue) + 1
			byValue[text[h.Start:h.End]] = n
		}
		r.Placeholders[i] = Placeholder(h.Rule, n)
	}
	return r
}

// Text returns text[from:to] with every secret that overlaps the range replaced by its placeholder; a secret
// that crosses either edge is replaced whole, so no part of it leaks through a cut.
func (r *Redaction) Text(from, to int) string {
	from, to = max(0, from), min(len(r.text), to)
	if from >= to {
		return ""
	}
	var b strings.Builder
	cur := from
	for i, h := range r.Hits {
		if h.End <= from || h.Start >= to {
			continue
		}
		if h.Start > cur {
			b.WriteString(r.text[cur:h.Start])
		}
		b.WriteString(r.Placeholders[i])
		cur = max(cur, h.End)
	}
	if cur < to {
		b.WriteString(r.text[cur:to])
	}
	return b.String()
}

// Partial is the only partial form of a secret that may be stored: its first and last four characters with the
// rest as '*', and all '*' when it is shorter than 20 bytes (too short to show any of it).
func Partial(secret string) string {
	if len(secret) < 20 {
		return strings.Repeat("*", len(secret))
	}
	return secret[:4] + strings.Repeat("*", len(secret)-8) + secret[len(secret)-4:]
}

// Entropy is the Shannon entropy of s in bits per byte.
func Entropy(s string) float64 {
	if s == "" {
		return 0
	}
	var counts [256]int
	for i := 0; i < len(s); i++ {
		counts[s[i]]++
	}
	var h float64
	n := float64(len(s))
	for _, c := range counts {
		if c > 0 {
			p := float64(c) / n
			h -= p * math.Log2(p)
		}
	}
	return h
}

// NeverRead reports whether a file is one Plumb never reads or sends (§13.4): .env files except .env.example,
// key and certificate stores, and credentials files.
func NeverRead(p string) bool {
	b := strings.ToLower(path.Base(p))
	switch {
	case b == ".env.example":
		return false
	case b == ".env" || strings.HasPrefix(b, ".env."):
		return true
	case strings.HasPrefix(b, "id_rsa"):
		return true
	case strings.HasPrefix(b, "credentials") && strings.HasSuffix(b, ".json"):
		return true
	}
	switch path.Ext(b) {
	case ".pem", ".p12", ".key", ".keystore":
		return true
	}
	return false
}

// placeholderStarts begin values that stand for a secret in an example rather than being one; placeholderParts
// may appear anywhere in such a value.
var (
	placeholderStarts = []string{"$", "<", "{{", "%", "password", "passwd", "changeme", "your", "my", "secret", "token", "dummy", "sample", "fake", "test"}
	placeholderParts  = []string{"example", "redacted", "placeholder", "xxxx", "****", "...", "your_", "your-"}
)

// placeholder reports whether v is an example value (a placeholder word, a variable reference, one character
// repeated) or a path or URL rather than a secret.
func placeholder(v string) bool {
	l := strings.ToLower(v)
	if l == "" || strings.Trim(l, l[:1]) == "" || strings.HasPrefix(l, "/") || strings.HasPrefix(l, "./") ||
		strings.HasPrefix(l, "~/") || strings.Contains(l, "://") {
		return true
	}
	for _, w := range placeholderStarts {
		if strings.HasPrefix(l, w) {
			return true
		}
	}
	for _, w := range placeholderParts {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// mixed reports whether v has a digit, or both cases: real secrets do; words, paths and kebab-case names don't.
func mixed(v string) bool {
	var lower, upper, digit bool
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c >= 'a' && c <= 'z':
			lower = true
		case c >= 'A' && c <= 'Z':
			upper = true
		case c >= '0' && c <= '9':
			digit = true
		}
	}
	return digit && (lower || upper) || lower && upper
}
