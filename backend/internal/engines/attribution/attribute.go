package attribution

import (
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core/agentkind"
)

// Rule values written to commits.agent_rule.
const (
	RuleTrailers   = "trailers"
	RuleSignatures = "signatures"
)

const claudeBodyMarker = "Generated with [Claude Code]"

//go:embed AgentSignatures.json
var signaturesJSON []byte

// Meta is what attribution reads of one commit.
type Meta struct {
	// Trailers are the parsed kept trailers by canonical key (Co-Authored-By matters here).
	Trailers map[string][]string
	// Body is the whole message (subject and body); body markers are searched in it.
	Body                          string
	AuthorName, AuthorEmail       string
	CommitterName, CommitterEmail string
}

// Signature is one agent's entry in AgentSignatures.json. Every match is case-insensitive and exact (the suffix
// and marker fields match a suffix and a substring); an empty entry matches nothing.
type Signature struct {
	Kind                  agentkind.Kind `json:"kind"`
	CoAuthorEmails        []string       `json:"coAuthorEmails"`
	IdentityNames         []string       `json:"identityNames"`
	IdentityEmails        []string       `json:"identityEmails"`
	IdentityEmailSuffixes []string       `json:"identityEmailSuffixes"`
	BodyMarkers           []string       `json:"bodyMarkers"`
}

// Signatures is the parsed AgentSignatures.json.
type Signatures struct {
	Version int         `json:"version"`
	Updated string      `json:"updated"`
	Agents  []Signature `json:"agents"`
}

// ParseSignatures reads a signatures document and rejects unknown kinds, so a typo cannot silently match nothing.
func ParseSignatures(data []byte) (Signatures, error) {
	var s Signatures
	if err := json.Unmarshal(data, &s); err != nil {
		return Signatures{}, fmt.Errorf("attribution: signatures: %w", err)
	}
	for i := range s.Agents {
		if a := &s.Agents[i]; !a.Kind.Valid() {
			return Signatures{}, fmt.Errorf("attribution: signatures: unknown kind %q", a.Kind)
		}
	}
	return s, nil
}

var builtin = mustBuiltin()

func mustBuiltin() Signatures {
	s, err := ParseSignatures(signaturesJSON)
	if err != nil {
		panic(err) // the embedded file is checked by the tests
	}
	return s
}

// Builtin returns the embedded signatures.
func Builtin() Signatures { return builtin }

// Attribute applies the embedded signatures: rule 2, then rule 3, else ("", "").
func Attribute(m *Meta) (agentkind.Kind, string) { return builtin.Attribute(m) }

// Attribute applies rule 2 then rule 3 from s.
func (s Signatures) Attribute(m *Meta) (agentkind.Kind, string) {
	if rule2(m) {
		return agentkind.ClaudeCode, RuleTrailers
	}
	for i := range s.Agents {
		if a := &s.Agents[i]; a.matches(m) {
			return a.Kind, RuleSignatures
		}
	}
	return "", ""
}

// rule2 is the M2 rule, moved here unchanged: a Co-Authored-By value naming Claude or noreply@anthropic.com, or the
// Claude Code marker in the message.
func rule2(m *Meta) bool {
	for _, value := range m.Trailers["Co-Authored-By"] {
		lowered := strings.ToLower(value)
		name, _, _ := strings.Cut(lowered, " ")
		name, _, _ = strings.Cut(name, "<")
		name, _, _ = strings.Cut(name, "\t")
		if name == "claude" || strings.Contains(lowered, "noreply@anthropic.com") {
			return true
		}
	}
	return strings.Contains(m.Body, claudeBodyMarker)
}

func (a *Signature) matches(m *Meta) bool {
	for _, value := range m.Trailers["Co-Authored-By"] {
		if email := angleEmail(value); email != "" && containsFold(a.CoAuthorEmails, email) {
			return true
		}
	}
	for _, id := range [2][2]string{{m.AuthorName, m.AuthorEmail}, {m.CommitterName, m.CommitterEmail}} {
		name, email := strings.TrimSpace(id[0]), strings.ToLower(strings.TrimSpace(id[1]))
		if name != "" && containsFold(a.IdentityNames, name) {
			return true
		}
		if email == "" {
			continue
		}
		if containsFold(a.IdentityEmails, email) {
			return true
		}
		for _, suffix := range a.IdentityEmailSuffixes {
			if suffix != "" && strings.HasSuffix(email, strings.ToLower(suffix)) {
				return true
			}
		}
	}
	for _, marker := range a.BodyMarkers {
		if marker != "" && hasLine(m.Body, marker) {
			return true
		}
	}
	return false
}

// hasLine reports whether some whole line of body (surrounding space and CR ignored) equals marker.
// Markers are trailers, so prose that merely quotes the text does not count.
func hasLine(body, marker string) bool {
	for line := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}
	return false
}

// angleEmail returns the lowercased address in the last <...> of a trailer value, or "".
func angleEmail(value string) string {
	end := strings.LastIndexByte(value, '>')
	if end < 0 {
		return ""
	}
	start := strings.LastIndexByte(value[:end], '<')
	if start < 0 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(value[start+1 : end]))
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}
