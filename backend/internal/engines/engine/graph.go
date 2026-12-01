package engine

import (
	"encoding/json/jsontext"
	"fmt"
)

// Tier is how strong an edge is (relationships.tier). Tiers are ordered by increasing weakness:
// Direct < Structural < Semantic (§10.11). Engine code never takes min or max of tiers itself: a path is only as
// strong as its weakest edge, which is Weakest. The zero Tier is not a valid tier.
type Tier int

// The tiers, strongest first.
const (
	Direct Tier = iota + 1
	Structural
	Semantic
)

// ParseTier parses the relationships.tier value.
func ParseTier(s string) (Tier, error) {
	switch s {
	case "direct":
		return Direct, nil
	case "structural":
		return Structural, nil
	case "semantic":
		return Semantic, nil
	default:
		return 0, fmt.Errorf("engine: unknown tier %q", s)
	}
}

// String returns the relationships.tier value, or "" for an invalid tier.
func (t Tier) String() string {
	switch t {
	case Direct:
		return "direct"
	case Structural:
		return "structural"
	case Semantic:
		return "semantic"
	default:
		return ""
	}
}

// Valid reports whether t is a known tier.
func (t Tier) Valid() bool { return t >= Direct && t <= Semantic }

// Weakest returns the weaker of a and b (the greater in tier order): the tier of a path through both.
func Weakest(a, b Tier) Tier {
	if a > b {
		return a
	}
	return b
}

// MarshalText encodes t as its relationships.tier value.
func (t Tier) MarshalText() ([]byte, error) {
	if !t.Valid() {
		return nil, fmt.Errorf("engine: invalid tier %d", int(t))
	}
	return []byte(t.String()), nil
}

// UnmarshalText decodes a relationships.tier value.
func (t *Tier) UnmarshalText(text []byte) error {
	v, err := ParseTier(string(text))
	if err != nil {
		return err
	}
	*t = v
	return nil
}

// EvidenceKind is an evidence row's kind (the evidence.kind CHECK).
type EvidenceKind string

// The evidence kinds. Verification and AgentEvent evidence is L2.
const (
	EvidenceLink          EvidenceKind = "link"
	EvidencePathMention   EvidenceKind = "path_mention"
	EvidenceSymbolMatch   EvidenceKind = "symbol_match"
	EvidenceLiteralMatch  EvidenceKind = "literal_match"
	EvidenceFrontmatter   EvidenceKind = "frontmatter"
	EvidenceCommitMessage EvidenceKind = "commit_message"
	EvidenceBlame         EvidenceKind = "blame"
	EvidenceTest          EvidenceKind = "test"
	EvidenceCoChange      EvidenceKind = "co_change"
	EvidenceLocation      EvidenceKind = "location"
	EvidenceVerification  EvidenceKind = "verification"
	EvidenceFact          EvidenceKind = "fact"
	EvidenceAgentEvent    EvidenceKind = "agent_event"
	EvidenceAICitation    EvidenceKind = "ai_citation"
)

// Valid reports whether k is a known evidence kind.
func (k EvidenceKind) Valid() bool {
	switch k {
	case EvidenceLink, EvidencePathMention, EvidenceSymbolMatch, EvidenceLiteralMatch, EvidenceFrontmatter,
		EvidenceCommitMessage, EvidenceBlame, EvidenceTest, EvidenceCoChange, EvidenceLocation, EvidenceVerification,
		EvidenceFact, EvidenceAgentEvent, EvidenceAICitation:
		return true
	default:
		return false
	}
}

// MaxExcerpt is the longest evidence excerpt, in characters (evidence.excerpt).
const MaxExcerpt = 300

// Evidence is one evidence row without its database id, snapshot, layer and owning rule, which the writer adds
// (§9.2 evidence). Empty strings and zero lines stand for NULL columns.
type Evidence struct {
	Kind       EvidenceKind
	Path       string
	ContentOID string
	CommitOID  string
	SymbolKey  string
	StartLine  int
	EndLine    int
	// Excerpt is at most MaxExcerpt characters.
	Excerpt string
	// Detail is the evidence.detail JSON value; nil means NULL.
	Detail jsontext.Value
}

// NodeKind is the kind of a graph node (relationships.src_kind and dst_kind) and of a finding subject.
type NodeKind string

// The node kinds.
const (
	NodeDoc          NodeKind = "doc"
	NodeFile         NodeKind = "file"
	NodeSymbol       NodeKind = "symbol"
	NodeSubsystem    NodeKind = "subsystem"
	NodeDecision     NodeKind = "decision"
	NodeIdea         NodeKind = "idea"
	NodeClaim        NodeKind = "claim"
	NodeDirective    NodeKind = "directive"
	NodeCommit       NodeKind = "commit"
	NodeAPIOp        NodeKind = "api_op"
	NodeConfigKey    NodeKind = "config_key"
	NodeDependency   NodeKind = "dependency"
	NodeTest         NodeKind = "test"
	NodeAgentSession NodeKind = "agent_session"
)

// Valid reports whether k is a known node kind.
func (k NodeKind) Valid() bool {
	switch k {
	case NodeDoc, NodeFile, NodeSymbol, NodeSubsystem, NodeDecision, NodeIdea, NodeClaim, NodeDirective, NodeCommit,
		NodeAPIOp, NodeConfigKey, NodeDependency, NodeTest, NodeAgentSession:
		return true
	default:
		return false
	}
}

// Node is one graph node: a doc uid, a repository path, a symbol key, and so on, per kind.
type Node struct {
	Kind NodeKind
	ID   string
}

// EdgeType is a relationship type (the relationships.type CHECK).
type EdgeType string

// The relationship types.
const (
	EdgeReferences      EdgeType = "REFERENCES"
	EdgeDocuments       EdgeType = "DOCUMENTS"
	EdgeImplements      EdgeType = "IMPLEMENTS"
	EdgeDescribes       EdgeType = "DESCRIBES"
	EdgeSupersedes      EdgeType = "SUPERSEDES"
	EdgeDependsOn       EdgeType = "DEPENDS_ON"
	EdgeContradicts     EdgeType = "CONTRADICTS"
	EdgeDerivedFrom     EdgeType = "DERIVED_FROM"
	EdgeVerifiedAgainst EdgeType = "VERIFIED_AGAINST"
	EdgeDuplicates      EdgeType = "DUPLICATES"
	EdgeMentions        EdgeType = "MENTIONS"
	EdgeMemberOf        EdgeType = "MEMBER_OF"
	EdgeDecides         EdgeType = "DECIDES"
	EdgeProposes        EdgeType = "PROPOSES"
	EdgeRejects         EdgeType = "REJECTS"
	EdgeTests           EdgeType = "TESTS"
	EdgeConfigures      EdgeType = "CONFIGURES"
	EdgeInstructs       EdgeType = "INSTRUCTS"
	EdgeCoChanges       EdgeType = "CO_CHANGES"
	EdgeRenamedFrom     EdgeType = "RENAMED_FROM"
)

// Valid reports whether t is a known relationship type.
func (t EdgeType) Valid() bool {
	switch t {
	case EdgeReferences, EdgeDocuments, EdgeImplements, EdgeDescribes, EdgeSupersedes, EdgeDependsOn, EdgeContradicts,
		EdgeDerivedFrom, EdgeVerifiedAgainst, EdgeDuplicates, EdgeMentions, EdgeMemberOf, EdgeDecides, EdgeProposes,
		EdgeRejects, EdgeTests, EdgeConfigures, EdgeInstructs, EdgeCoChanges, EdgeRenamedFrom:
		return true
	default:
		return false
	}
}

// Edge is one relationships row without its database id, snapshot, layer and owning rule, which the writer adds.
type Edge struct {
	Src  Node
	Type EdgeType
	Dst  Node
	Tier Tier
	// Confidence is in [0, 1].
	Confidence float64
	// Evidence is the edge's evidence row; nil means none (evidence_id NULL).
	Evidence *Evidence
	// AICacheKey is required when Tier is Semantic, and empty otherwise.
	AICacheKey string
}
