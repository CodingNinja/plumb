// Package config is the "config" knowledge adapter (APP_DESIGN §10.4): for
// *.yaml, *.yml, *.json, *.toml and .env.example it emits every key path down
// to three levels as a config_key symbol (and a config_key entity carrying
// the value as written) with its source lines. ".env" and every other
// ".env.*" never match: they may hold secrets, and ".env.example" yields keys
// only, never values. Decisions are in decisions/m3a-19-config-keys.md.
package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
	srccontract "plumb.app/backend/internal/source/contract"
)

// Version is bumped whenever the Output for some Input can change; upgrading
// the YAML library (goccy/go-yaml) or the TOML reader counts.
const Version = 1

// MatchScore is the Match score of a config file: below the source adapter,
// and below manifest files, which the manifest adapter claims higher.
const MatchScore = 10

// MaxDepth is how many key levels are emitted.
const MaxDepth = 3

// RuleKey is the rule id of the config_key entities; maxValueLen bounds Value.
const (
	RuleKey     = "rule:config-key@1"
	maxValueLen = 200
)

// Adapter is the config adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.Config.
func (Adapter) ID() contract.ID { return contract.Config }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Match claims files FormatOf knows.
func (Adapter) Match(path core.RepoPath, _ contract.Sniff) (int, bool) {
	if _, ok := FormatOf(path); ok {
		return MatchScore, true
	}
	return 0, false
}

// Extract reads one config file. A file over text.SourceOnlyThreshold gives a
// Content and no keys; malformed input never fails: it gives a Content and no
// keys, because a half-read file would report a wrong key set.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	if err := ctx.Err(); err != nil {
		return contract.Output{}, err
	}
	n := text.Normalise(in.Bytes)
	out := NewOutput(in, n)
	format, ok := FormatOf(in.Path)
	if !ok {
		return out, nil
	}
	if len(in.Bytes) > text.SourceOnlyThreshold {
		out.Content.ParseStatus = doc.ParseSourceOnly
		return out, nil
	}
	root, err := Parse(format, n.Text, MaxDepth)
	if err != nil {
		if errors.Is(err, ErrSyntax) {
			return out, nil
		}
		return contract.Output{}, err
	}
	AddKeys(&out, root, n, format != Env)
	return out, nil
}

// NewOutput is an Output with the Content summary of in and empty collections.
func NewOutput(in contract.Input, n *text.Normalised) contract.Output {
	title := in.Path.Base()
	if i := strings.LastIndexByte(title, '.'); i > 0 {
		title = title[:i]
	}
	return contract.Output{
		Content: contract.Content{
			ByteSize:    len(in.Bytes),
			LineCount:   n.Map.LineCount(),
			WordCount:   len(bytes.Fields(n.Text)),
			Title:       title,
			TitleSource: doc.TitleFromFilename,
			Encoding:    n.Encoding,
			LineEndings: n.LineEndings,
			ParseStatus: doc.ParseComplete,
		},
		Sections:    []contract.SectionRecord{},
		Links:       []contract.LinkRecord{},
		Symbols:     []contract.SymbolRecord{},
		Entities:    []contract.EntityRecord{},
		Claims:      []contract.ClaimCandidate{},
		Directives:  []contract.DirectiveRecord{},
		Decisions:   []contract.DecisionRecord{},
		Ideas:       []contract.IdeaRecord{},
		Facts:       []contract.Fact{},
		Edges:       []contract.Edge{},
		IntentHints: []contract.IntentHint{},
		Extractors:  []contract.Ref{},
	}
}

// secretKey matches key names whose value is never copied into an entity.
var secretKey = regexp.MustCompile(`(?i)pass(word|wd)?|secret|token|credential|private[_-]?key|api[_-]?key|auth`)

// AddKeys appends a config_key symbol and entity for every key of root, down
// to MaxDepth levels, in source order. Repeated paths keep their first
// occurrence. values says whether entities carry scalar values.
func AddKeys(out *contract.Output, root *Node, n *text.Normalised, values bool) {
	seen := map[string]bool{}
	var walk func(node *Node, prefix string, depth int)
	walk = func(node *Node, prefix string, depth int) {
		for i := range node.Entries {
			e := &node.Entries[i]
			path := e.Key
			if prefix != "" {
				path = prefix + "." + e.Key
			}
			if e.Key == "" || seen[path] {
				continue
			}
			seen[path] = true
			rng := n.Map.Range(e.Start, e.End)
			sum := sha256.Sum256([]byte(path))
			body := sha256.Sum256(n.Text[min(e.Start, len(n.Text)):min(e.End, len(n.Text))])
			out.Symbols = append(out.Symbols, srccontract.Symbol{
				Name: e.Key, QualifiedName: path, Kind: srccontract.SymbolConfigKey, Container: prefix,
				Range: rng, Signature: path,
				SignatureHash: hex.EncodeToString(sum[:]), BodyHash: hex.EncodeToString(body[:]),
			})
			value := ""
			if values && e.Value.Kind == Scalar && !secretKey.MatchString(e.Key) {
				value = truncate(e.Value.Text, maxValueLen)
			}
			out.Entities = append(out.Entities, contract.EntityRecord{
				Kind: contract.EntityConfigKey, Key: path, Name: path, Value: value,
				Range: rng, RuleID: RuleKey, Basis: doc.BasisObserved,
			})
			if depth < MaxDepth {
				walk(e.Value, path, depth+1)
			}
		}
	}
	walk(root, "", 1)
}

// truncate cuts s to at most n bytes without splitting a rune.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
