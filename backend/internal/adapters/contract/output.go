package contract

import (
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	source "plumb.app/backend/internal/source/contract"
)

// Output is what one adapter extracts from one content: the §10.4
// AdapterOutput fields plus a Content summary and the sub-extractors that
// contributed (decisions/m3a-01-adapter-contract.md). The §10.4 `title` is
// Content.Title. Collections are in source order; the caller attaches
// content_id, doc_id, snapshot_id and the keys that need a doc_uid.
type Output struct {
	Content     Content           `json:"content"`
	Sections    []SectionRecord   `json:"sections"`
	Links       []LinkRecord      `json:"links"`
	Symbols     []SymbolRecord    `json:"symbols"`
	Entities    []EntityRecord    `json:"entities"`
	Claims      []ClaimCandidate  `json:"claims"`
	Directives  []DirectiveRecord `json:"directives"`
	Decisions   []DecisionRecord  `json:"decisions"`
	Ideas       []IdeaRecord      `json:"ideas"`
	Facts       []Fact            `json:"facts"`
	Edges       []Edge            `json:"edges"`
	IntentHints []IntentHint      `json:"intent_hints"`
	// SourceParse is set by the source adapter (source_parses row).
	SourceParse *SourceParse `json:"source_parse"`
	// Extractors lists every sub-extractor that contributed records, sorted by
	// Ref.Compare, without duplicates; the adapter itself is not listed.
	Extractors []Ref `json:"extractors"`
}

// Content is the summary that mirrors the contents row, without the columns
// the caller owns (id, content_oid, adapter_id, adapter_version, parse_ms,
// parsed_at) and the snapshot-dependent generated reasons.
type Content struct {
	ByteSize       int             `json:"byte_size"`
	LineCount      int             `json:"line_count"`
	WordCount      int             `json:"word_count"`
	Title          string          `json:"title"`
	TitleSource    doc.TitleSource `json:"title_source"`
	FirstParagraph string          `json:"first_paragraph"`
	// Frontmatter is nil when there is none.
	Frontmatter      *doc.Frontmatter `json:"frontmatter"`
	FrontmatterError string           `json:"frontmatter_error"`
	// NormalizedSHA256 is the lowercase hex exact-duplicate key; MinHash has
	// 128 values or none; both are set by markdown/fingerprint.
	NormalizedSHA256  string    `json:"normalized_sha256"`
	MinHash           []uint32  `json:"minhash"`
	SimHash           uint64    `json:"simhash"`
	TasksTotal        int       `json:"tasks_total"`
	TasksChecked      int       `json:"tasks_checked"`
	HasMermaid        bool      `json:"has_mermaid"`
	HasMath           bool      `json:"has_math"`
	StructureFeatures []Feature `json:"structure_features"`
	// HedgeDensity is hedged sentences / sentences, 0 when there are none.
	HedgeDensity float64         `json:"hedge_density"`
	Encoding     doc.Encoding    `json:"source_encoding"`
	LineEndings  doc.LineEndings `json:"line_endings"`
	// Language is the BCP 47 tag of the dominant language, or "".
	Language     string              `json:"doc_language"`
	Generated    doc.GeneratedReason `json:"generated_reason"`
	IsLFSPointer bool                `json:"is_lfs_pointer"`
	ParseStatus  doc.ParseStatus     `json:"parse_status"`
}

// Feature is one named value of the structure feature vector, sorted by Name.
type Feature struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// The record types that are the parse records themselves.
type (
	// SectionRecord is a sections row.
	SectionRecord = doc.Section
	// LinkRecord is a links row: a link or a mention.
	LinkRecord = doc.Link
	// ClaimCandidate is a claims row without its key.
	ClaimCandidate = doc.Claim
	// DirectiveRecord is a directives row without its key and origin.
	DirectiveRecord = doc.Directive
	// SymbolRecord is a code_symbols row; non-source adapters use it for
	// endpoints, config keys, dependencies, scripts, make targets and tests.
	SymbolRecord = source.Symbol
	// Basis is the provenance of a record.
	Basis = doc.Basis
)

// SourceParse is a source_parses row without the caller's columns.
type SourceParse struct {
	Language    source.Language `json:"language"`
	Extractor   string          `json:"extractor"`
	SymbolCount int             `json:"symbol_count"`
	Partial     bool            `json:"partial"`
}

// EntityKind is the kind of a light entity: a graph node with a key and a name only.
type EntityKind string

// Entity kinds. Decisions, ideas and directives have their own record types.
const (
	EntityAPIOp      EntityKind = "api_op"
	EntityConfigKey  EntityKind = "config_key"
	EntityDependency EntityKind = "dependency"
)

// EntityKinds lists every EntityKind.
func EntityKinds() []EntityKind { return []EntityKind{EntityAPIOp, EntityConfigKey, EntityDependency} }

// Validate reports whether k is a known entity kind.
func (k EntityKind) Validate() error { return doc.CheckEnum("entity kind", k, EntityKinds()) }

// EntityRecord is an api_op, config_key or dependency node.
type EntityRecord struct {
	Kind EntityKind `json:"kind"`
	// Key is the node id ("GET /users/{id}", "server.port", "npm:react").
	Key  string `json:"key"`
	Name string `json:"name"`
	// Value is the detail as written: a version constraint, a default value, or "".
	Value  string          `json:"value"`
	Range  doc.SourceRange `json:"range"`
	RuleID string          `json:"rule_id"`
	Basis  Basis           `json:"basis"`
}

// Fact is a typed fact from a manifest or config file (facts row without
// snapshot_id; source_path is the Input's path).
type Fact struct {
	// Key is "package_manager", "node.version", "script:test", "make:lint", "swift.tools", ….
	Key   string `json:"key"`
	Value string `json:"value"`
	// Line is the 1-based source line, or 0 when the fact comes from the file's presence.
	Line   int    `json:"line"`
	RuleID string `json:"rule_id"`
}

// EdgeType is the relationships.type CHECK.
type EdgeType string

// The values of the relationships.type CHECK (APP_DESIGN §9.1).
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

// EdgeTypes lists every EdgeType in the CHECK's order.
func EdgeTypes() []EdgeType {
	return []EdgeType{
		EdgeReferences, EdgeDocuments, EdgeImplements, EdgeDescribes, EdgeSupersedes, EdgeDependsOn,
		EdgeContradicts, EdgeDerivedFrom, EdgeVerifiedAgainst, EdgeDuplicates, EdgeMentions, EdgeMemberOf,
		EdgeDecides, EdgeProposes, EdgeRejects, EdgeTests, EdgeConfigures, EdgeInstructs, EdgeCoChanges,
		EdgeRenamedFrom,
	}
}

// Validate reports whether t is a known edge type.
func (t EdgeType) Validate() error { return doc.CheckEnum("edge type", t, EdgeTypes()) }

// NodeKind is a relationships node kind.
type NodeKind string

// The node kinds of APP_DESIGN §9.1 relationships.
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

// NodeKinds lists every NodeKind in the table comment's order.
func NodeKinds() []NodeKind {
	return []NodeKind{
		NodeDoc, NodeFile, NodeSymbol, NodeSubsystem, NodeDecision, NodeIdea, NodeClaim, NodeDirective,
		NodeCommit, NodeAPIOp, NodeConfigKey, NodeDependency, NodeTest, NodeAgentSession,
	}
}

// Validate reports whether k is a known node kind.
func (k NodeKind) Validate() error { return doc.CheckEnum("node kind", k, NodeKinds()) }

// Tier is how an edge was established (relationships.tier).
type Tier string

// Edge tiers. Adapters emit direct and structural edges only: semantic edges need an AI cache key.
const (
	TierDirect     Tier = "direct"
	TierStructural Tier = "structural"
	TierSemantic   Tier = "semantic"
)

// Tiers lists every Tier.
func Tiers() []Tier { return []Tier{TierDirect, TierStructural, TierSemantic} }

// Validate reports whether t is a known tier.
func (t Tier) Validate() error { return doc.CheckEnum("tier", t, Tiers()) }

// NodeRef names a graph node. ID is the node's derived key (S8): a repo
// path, a symbol key, a decision key, …; a node in the content itself may use
// SelfID and the caller substitutes the doc or file id.
type NodeRef struct {
	Kind NodeKind `json:"kind"`
	ID   string   `json:"id"`
}

// SelfID stands for the content's own doc or file node in a NodeRef.
const SelfID = "."

// Edge is a relationships row without snapshot_id, evidence and layer (adapters emit L1 edges).
type Edge struct {
	Src        NodeRef  `json:"src"`
	Type       EdgeType `json:"type"`
	Dst        NodeRef  `json:"dst"`
	Tier       Tier     `json:"tier"`
	Confidence float64  `json:"confidence"`
	RuleID     string   `json:"rule_id"`
}

// IntentHint is a weighted vote for a document intent (consumed by M4's classifier).
type IntentHint struct {
	Intent string  `json:"intent"`
	Weight float64 `json:"weight"`
	RuleID string  `json:"rule_id"`
}

// DecisionStatus is the decisions.status CHECK.
type DecisionStatus string

// The values of the decisions.status CHECK.
const (
	DecisionProposed   DecisionStatus = "proposed"
	DecisionAccepted   DecisionStatus = "accepted"
	DecisionRejected   DecisionStatus = "rejected"
	DecisionDeferred   DecisionStatus = "deferred"
	DecisionSuperseded DecisionStatus = "superseded"
	DecisionReverted   DecisionStatus = "reverted"
	DecisionUnknown    DecisionStatus = "unknown"
)

// DecisionStatuses lists every DecisionStatus.
func DecisionStatuses() []DecisionStatus {
	return []DecisionStatus{
		DecisionProposed, DecisionAccepted, DecisionRejected, DecisionDeferred,
		DecisionSuperseded, DecisionReverted, DecisionUnknown,
	}
}

// Validate reports whether s is a known decision status.
func (s DecisionStatus) Validate() error {
	return doc.CheckEnum("decision status", s, DecisionStatuses())
}

// DecisionSource is the decisions.source_kind CHECK.
type DecisionSource string

// The values of the decisions.source_kind CHECK.
const (
	DecisionFromADR           DecisionSource = "adr"
	DecisionFromDocSection    DecisionSource = "doc_section"
	DecisionFromCommitTrailer DecisionSource = "commit_trailer"
	DecisionFromCommitPattern DecisionSource = "commit_pattern"
	DecisionFromCodeComment   DecisionSource = "code_comment"
	DecisionFromAgent         DecisionSource = "agent"
	DecisionFromAIExtracted   DecisionSource = "ai_extracted"
)

// DecisionSources lists every DecisionSource.
func DecisionSources() []DecisionSource {
	return []DecisionSource{
		DecisionFromADR, DecisionFromDocSection, DecisionFromCommitTrailer, DecisionFromCommitPattern,
		DecisionFromCodeComment, DecisionFromAgent, DecisionFromAIExtracted,
	}
}

// Validate reports whether s is a known decision source.
func (s DecisionSource) Validate() error {
	return doc.CheckEnum("decision source", s, DecisionSources())
}

// DecisionRecord is a decisions row with its options, without repo_id,
// source_content_id, source_doc_id, source_path and the later-milestone
// columns (assumptions, subsystem_key, ai_cache_key).
type DecisionRecord struct {
	// Key is the decision's derived key (S8), stable across versions of the source.
	Key      string         `json:"key"`
	Title    string         `json:"title"`
	Question string         `json:"question"`
	Status   DecisionStatus `json:"status"`
	// DecidedAt is the decision date as written in the source (UTC), zero when absent.
	DecidedAt     time.Time       `json:"decided_at"`
	DecidedCommit core.ObjectID   `json:"decided_commit"`
	SourceKind    DecisionSource  `json:"source_kind"`
	SourceAnchor  string          `json:"source_anchor"`
	SourceRange   doc.SourceRange `json:"source_range"`
	Context       string          `json:"context"`
	DecisionText  string          `json:"decision_text"`
	Consequences  string          `json:"consequences"`
	// RationaleQuote is a verbatim quote of the reason, or "".
	RationaleQuote  string           `json:"rationale_quote"`
	SupersededByKey string           `json:"superseded_by_key"`
	Options         []DecisionOption `json:"options"`
	Extractor       string           `json:"extractor"`
	Basis           Basis            `json:"basis"`
}

// OptionOutcome is the decision_options.outcome CHECK.
type OptionOutcome string

// The values of the decision_options.outcome CHECK.
const (
	OptionChosen     OptionOutcome = "chosen"
	OptionRejected   OptionOutcome = "rejected"
	OptionDeferred   OptionOutcome = "deferred"
	OptionConsidered OptionOutcome = "considered"
)

// OptionOutcomes lists every OptionOutcome.
func OptionOutcomes() []OptionOutcome {
	return []OptionOutcome{OptionChosen, OptionRejected, OptionDeferred, OptionConsidered}
}

// Validate reports whether o is a known option outcome.
func (o OptionOutcome) Validate() error { return doc.CheckEnum("option outcome", o, OptionOutcomes()) }

// DecisionOption is a decision_options row.
type DecisionOption struct {
	Ordinal       int                `json:"ordinal"`
	Title         string             `json:"title"`
	Outcome       OptionOutcome      `json:"outcome"`
	Pros          string             `json:"pros"`
	Cons          string             `json:"cons"`
	Reason        string             `json:"reason"`
	SubjectTokens []doc.SubjectToken `json:"subject_tokens"`
}

// IdeaStatus is the ideas.status CHECK.
type IdeaStatus string

// The values of the ideas.status CHECK.
const (
	IdeaProposed     IdeaStatus = "proposed"
	IdeaExploring    IdeaStatus = "exploring"
	IdeaDeferred     IdeaStatus = "deferred"
	IdeaRejected     IdeaStatus = "rejected"
	IdeaAbandoned    IdeaStatus = "abandoned"
	IdeaOpenQuestion IdeaStatus = "open_question"
	IdeaImplemented  IdeaStatus = "implemented"
)

// IdeaStatuses lists every IdeaStatus.
func IdeaStatuses() []IdeaStatus {
	return []IdeaStatus{
		IdeaProposed, IdeaExploring, IdeaDeferred, IdeaRejected, IdeaAbandoned, IdeaOpenQuestion, IdeaImplemented,
	}
}

// Validate reports whether s is a known idea status.
func (s IdeaStatus) Validate() error { return doc.CheckEnum("idea status", s, IdeaStatuses()) }

// IdeaRecord is an ideas row without repo_id, source_content_id, source_doc_id
// and the later-milestone columns (subsystem_key, ai_cache_key).
type IdeaRecord struct {
	Key              string          `json:"key"`
	Title            string          `json:"title"`
	Summary          string          `json:"summary"`
	Status           IdeaStatus      `json:"status"`
	SourceAnchor     string          `json:"source_anchor"`
	SourceRange      doc.SourceRange `json:"source_range"`
	SourceCommit     core.ObjectID   `json:"source_commit"`
	Reasoning        string          `json:"reasoning"`
	WhyNot           string          `json:"why_not"`
	RevisitCondition string          `json:"revisit_condition"`
	// RelatedDecisionKey is the key of the decision the idea belongs to, or "".
	RelatedDecisionKey string          `json:"related_decision_key"`
	RelatedPaths       []core.RepoPath `json:"related_paths"`
	// Extractor is the rule id, for example "rule:todo-comment@1".
	Extractor string `json:"extractor"`
	Basis     Basis  `json:"basis"`
}
