package instructions

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// DirectiveKey is directive_key: sha256(doc uid + normalised text), hex (§9.1.1).
func DirectiveKey(doc, normalisedText string) string {
	h := sha256.Sum256([]byte(doc + normalisedText))
	return hex.EncodeToString(h[:])
}

// Commit is what Origin needs of the commit that last changed a directive's line.
type Commit struct {
	// AgentKind is the commit's L1 attribution ("" for none).
	AgentKind string
	// CoAuthors are the values of the commit's Co-Authored-By trailers.
	CoAuthors []string
}

// agentNames are the names that make a Co-Authored-By trailer an agent's.
var agentNames = []string{"claude", "anthropic", "codex", "openai", "cursor", "copilot", "gemini", "windsurf", "cline"}

// Origin is the origin of a directive: agent when its commit has an L1 agent kind or a Co-Authored-By trailer that
// names an agent, human otherwise. known is false when no commit could be found (no Blamer, the blob is not local,
// an uncommitted line): the origin is then unknown.
func Origin(c Commit, known bool) string {
	if !known {
		return OriginUnknown
	}
	if c.AgentKind != "" {
		return OriginAgent
	}
	for _, a := range c.CoAuthors {
		l := strings.ToLower(a)
		for _, n := range agentNames {
			if strings.Contains(l, n) {
				return OriginAgent
			}
		}
	}
	return OriginHuman
}
