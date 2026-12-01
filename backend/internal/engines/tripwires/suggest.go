package tripwires

import (
	"encoding/json/v2"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Option is the part of a decision option Suggest reads.
type Option struct {
	DecisionKey string
	Title       string
	// Outcome is the option outcome; only "rejected" and "deferred" options get suggestions.
	Outcome string
	// SubjectTokens is the decision_options.subject_tokens JSON: an array of strings, or an object whose values are
	// arrays of strings. Empty means none; the option title is then the only source.
	SubjectTokens string
}

// Suggestion is one tripwire pattern Plumb suggests for a rejected or deferred option. Derive turns it into a
// suggested watch, which is on until a person switches it off (decisions/dw-01-watches.md).
type Suggestion struct {
	DecisionKey string
	Kind        string
	Pattern     string
}

// lexicon is the dependency lexicon: well-known package names a rejected option is likely to be about. A token that
// is in it becomes a package tripwire; any other token shaped like a package name does not (precision first).
var lexicon = toSet(
	"ioredis", "redis", "memcached", "mongodb", "mongoose", "postgres", "postgresql", "mysql", "sqlite", "sqlite3",
	"kafka", "rabbitmq", "amqplib", "graphql", "grpc", "protobuf", "express", "fastify", "koa", "django", "flask",
	"fastapi", "rails", "sidekiq", "celery", "react", "redux", "mobx", "vue", "angular", "svelte", "jquery", "lodash",
	"moment", "axios", "webpack", "rollup", "esbuild", "vite", "jest", "mocha", "pytest", "sqlalchemy", "prisma",
	"typeorm", "sequelize", "gorm", "cobra", "viper", "zap", "logrus", "testify", "elasticsearch", "opensearch",
	"memcache", "nats", "zeromq", "tokio", "serde", "diesel", "alamofire", "realm", "firebase", "supabase",
	"kubernetes", "docker", "terraform", "ansible", "celery", "bullmq", "bull", "knex", "pg", "uuid",
)

var (
	importShape = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(/[A-Za-z0-9._@~-]+)+$`)
	wordShape   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
	pkgShape    = regexp.MustCompile(`^(@[a-z0-9._-]+/)?[a-z0-9][a-z0-9._-]*$`)
)

// stopwords are common words that are never a distinctive keyword.
var stopwords = toSet(
	"about", "above", "after", "again", "against", "because", "before", "being", "between", "cache", "caching",
	"could", "does", "doing", "during", "every", "first", "going", "great", "having", "issue", "layer", "later",
	"might", "never", "other", "option", "options", "should", "since", "still", "their", "there", "these", "thing",
	"those", "through", "under", "until", "using", "where", "which", "while", "would", "service", "system", "server",
	"client", "library", "framework", "database", "storage", "queue", "default", "simple", "manual", "approach",
	"instead", "rewrite", "migrate", "support", "feature", "single", "multiple", "custom", "module", "package",
)

func toSet(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// Suggest returns up to MaxSuggestions tripwire patterns for a rejected or deferred option, best first: package
// names from the lexicon, then import paths, then file globs, then distinctive keywords. The order inside a kind is
// the token order, so the result is deterministic. Other outcomes yield none.
//
// Keywords from the option's subject tokens need at least MinKeywordLen letters. When there are no subject tokens
// the title is the only source, and a title word becomes a keyword only when it is a distinctive term (see
// titleKeyword, decisions/gf-04-watches.md): an ordinary word such as "files" or "another" is dropped.
func Suggest(o Option) []Suggestion {
	if o.Outcome != "rejected" && o.Outcome != "deferred" {
		return nil
	}
	var tokens []titleToken
	if raw := tokensOf(o.SubjectTokens); len(raw) > 0 {
		tokens = make([]titleToken, len(raw))
		for i, t := range raw {
			tokens[i] = titleToken{text: t, index: -1}
		}
	} else {
		tokens = titleTokens(o.Title)
	}
	var pkgs, imports, globs, kws []string
	seen := map[string]bool{}
	for _, tok := range tokens {
		t := strings.Trim(strings.TrimSpace(tok.text), ".")
		if t == "" || len(t) > MaxPatternLen {
			continue
		}
		low := strings.ToLower(t)
		if seen[low] {
			continue
		}
		seen[low] = true
		switch {
		case strings.ContainsAny(t, "*?"):
			if strings.Contains(t, "/") || strings.Contains(t, ".") {
				globs = append(globs, t)
			}
		case lexicon[low]:
			pkgs = append(pkgs, low)
		case importShape.MatchString(t) && !strings.HasSuffix(t, "/"):
			if looksLikeFile(t) {
				globs = append(globs, t)
			} else {
				imports = append(imports, t)
			}
		case strings.HasSuffix(t, "/") && strings.Count(t, "/") >= 1 && len(t) > 2:
			globs = append(globs, t+"**")
		case !wordShape.MatchString(t) || stopwords[low]:
		case tok.index < 0 && len([]rune(t)) >= MinKeywordLen:
			kws = append(kws, low)
		case tok.index >= 0 && titleKeyword(t, tok, len(tokens)):
			kws = append(kws, low)
		}
	}
	var out []Suggestion
	add := func(kind string, ps []string) {
		for _, p := range ps {
			if len(out) == MaxSuggestions {
				return
			}
			out = append(out, Suggestion{DecisionKey: o.DecisionKey, Kind: kind, Pattern: p})
		}
	}
	add(KindPackage, pkgs)
	add(KindImport, imports)
	add(KindPathGlob, globs)
	add(KindKeyword, kws)
	return out
}

// titleToken is one token of an option title. index is its place in the title (0 for the first token; -1 for a
// subject token, which has no title around it); afterStop reports that the raw text before it ends a sentence or a
// label (".", ":", "?" or "!"), so a capital letter there says nothing about the word.
type titleToken struct {
	text      string
	index     int
	afterStop bool
}

// titleSeparators split a title into tokens, besides white space.
const titleSeparators = ",;:()[]\"'`"

// titleTokens splits a title on white space and titleSeparators, keeping the order and what came before each token.
func titleTokens(title string) []titleToken {
	var out []titleToken
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		before := strings.TrimRight(title[:start], " \t\r\n([\"'`")
		out = append(out, titleToken{
			text: title[start:end], index: len(out),
			afterStop: before != "" && strings.ContainsRune(".:?!", lastRune(before)),
		})
		start = -1
	}
	for i, r := range title {
		if unicode.IsSpace(r) || strings.ContainsRune(titleSeparators, r) {
			flush(i)
		} else if start < 0 {
			start = i
		}
	}
	flush(len(title))
	return out
}

// titleKeyword reports whether t, a word-shaped title token that is not a stop word, is distinctive enough to watch
// for (rules 2 to 5 of decisions/gf-04-watches.md; rule 1, the lexicon, is a package watch and is decided before):
//
//  2. it has a digit, a hyphen or an underscore, and at least MinTermLen characters ("gap-filler", "issued_time");
//  3. it has a capital letter after its first character, and at least MinTermLen characters ("TimescaleDB", "VPS");
//  4. it starts with a capital letter, is not the title's first token nor the first after a sentence or label end,
//     and has at least MinNameLen characters ("Rust" in "Another language (Rust, for example)");
//  5. the title has at most MaxShortTitleTokens tokens and t has at least MinNameLen characters ("Dagster").
func titleKeyword(t string, tok titleToken, titleLen int) bool {
	n := len([]rune(t))
	switch {
	case strings.ContainsAny(t, "0123456789-_"):
		return n >= MinTermLen
	case strings.ContainsFunc(t[1:], unicode.IsUpper) && n >= MinTermLen:
		return true
	case unicode.IsUpper(firstRune(t)) && tok.index > 0 && !tok.afterStop && n >= MinNameLen:
		return true
	}
	return titleLen <= MaxShortTitleTokens && n >= MinNameLen
}

// looksLikeFile reports whether the last path element has a known source or config extension.
func looksLikeFile(t string) bool {
	i := strings.LastIndex(t, "/")
	base := t[i+1:]
	j := strings.LastIndex(base, ".")
	if j <= 0 {
		return false
	}
	switch strings.ToLower(base[j+1:]) {
	case "go", "js", "ts", "tsx", "jsx", "py", "rb", "rs", "swift", "java", "kt", "c", "cc", "cpp", "h", "hpp",
		"yaml", "yml", "json", "toml", "sql", "md", "sh", "gradle":
		return true
	}
	return false
}

// tokensOf decodes subject_tokens (a list of strings, a list of kind/value objects or an object of string lists); malformed JSON yields no tokens (the caller falls back to the title).
func tokensOf(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var arr []string
	if json.Unmarshal([]byte(s), &arr) == nil {
		return arr
	}
	// What the decisions engine stores: the adapter's doc.SubjectToken list, [{"kind": "...", "value": "..."}].
	var objs []struct {
		Value string `json:"value"`
	}
	if json.Unmarshal([]byte(s), &objs) == nil {
		out := make([]string, 0, len(objs))
		for _, o := range objs {
			out = append(out, o.Value)
		}
		return out
	}
	var obj map[string][]string
	if json.Unmarshal([]byte(s), &obj) == nil {
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		var out []string
		for _, k := range keys {
			out = append(out, obj[k]...)
		}
		return out
	}
	return nil
}
