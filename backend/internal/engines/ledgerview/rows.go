package ledgerview

// ActorKind is who wrote a ledger row (actor_kind columns).
type ActorKind string

// The actor kinds. Only Human rows feed derivation (§10.0, D-COMP); companion rows change a finding's displayed
// state only, and agent rows are attested ("Agent says") until a human promotes them.
const (
	Human     ActorKind = "human"
	Companion ActorKind = "companion"
	Agent     ActorKind = "agent"
)

// Signature is a doc anchor's 16-value MinHash signature (doc_anchors.minhash_sig).
type Signature [16]uint32

// Verification is one verifications row.
type Verification struct {
	ID    string
	DocID string
	// ClaimKey and SectionAnchor are "" for a whole-document verification.
	ClaimKey          string
	SectionAnchor     string
	VerifiedCommitOID string
	DocContentOID     string
	WorktreeDirty     bool
	Method            string // human_review | agent_attested | audit_accepted
	Basis             string // judged | attested
	ActorKind         ActorKind
	ActorID           string
	Note              string // nullable
	At                int64
	SupersededBy      string // nullable
	PromotedFrom      string // nullable
}

// VerificationDependency is one verification_dependencies row: an entry of the documentation lockfile.
type VerificationDependency struct {
	VerificationID string
	Ordinal        int
	DepKind        string // file | symbol | doc | literal | config_key | api_op | dependency | fact
	// The following are nullable; which are set depends on DepKind.
	Path                string
	SymbolKey           string
	Literal             string
	FactKey             string
	ContentOID          string
	SymbolSignatureHash string
	SymbolBodyHash      string
	FactValue           string
	Tier                string
}

// FindingState is one finding_states row; there is one per (fingerprint, actor kind).
type FindingState struct {
	Fingerprint    string
	ActorKind      ActorKind
	ActorID        string
	State          string // confirmed | suspected | historical | intentional_exception | dismissed | verified_correct
	Reason         string // nullable
	EvidenceHash   string
	ReopenOnChange bool
	// Attested is true exactly for agent rows.
	Attested bool
	At       int64
}

// DocOverride is one doc_overrides row (humans at the Mac only).
type DocOverride struct {
	DocID string
	// The following five are nullable: an override sets only what the person changed.
	Intent            string
	Lifecycle         string
	AuthorityPin      string // source_of_truth | not_authoritative | working_notes | historical
	SupersedesDocID   string
	SupersededByDocID string
	Note              string // nullable
	ActorKind         ActorKind
	ActorID           string
	At                int64
}

// SubsystemOverride is one subsystem_overrides row (humans at the Mac only).
type SubsystemOverride struct {
	ID           string
	Op           string // rename | merge | split | not_a_system
	SubsystemKey string
	Value        string // nullable: new title, target key or JSON split spec
	ActorKind    ActorKind
	ActorID      string
	At           int64
}

// Suppression is one suppressions row: a scope rule. RuleID "" means the rule applies to Category.
type Suppression struct {
	ID        string
	RuleID    string // nullable
	Category  string // nullable
	DocID     string // nullable
	PathGlob  string // nullable
	Intent    string // nullable
	Reason    string
	ActorKind ActorKind
	ActorID   string
	At        int64
	ExpiresAt int64 // 0 = never
}

// Refutation is one refutations row: a tombstone for a refuted inference (§10.19).
type Refutation struct {
	ID               string
	SubjectText      string
	PredicateText    string
	ObjectText       string
	PatternKey       string
	SubjectKey       string
	Reason           string
	CorrectStatement string // nullable
	SourceClaimKey   string // nullable
	SourceDocID      string // nullable
	Origin           string // claim | refusal_report | session_review | manual
	ActorKind        ActorKind
	ActorID          string
	At               int64
	RevokedAt        int64 // 0 = in force
}

// AcceptedRegistration is one accepted_registrations row: a human's acceptance of an agent's registered decision
// or idea.
type AcceptedRegistration struct {
	Key            string
	ProposalID     string
	AcceptedStatus string
	ActorID        string
	At             int64
}

// AgentSession is the window of one agent_sessions row: what L2 needs to attribute work to a session. The receipt
// JSON is not copied.
type AgentSession struct {
	ID              string
	WorktreePath    string // nullable
	Branch          string // nullable
	Agent           string
	Detection       string // hooked | mcp | inferred
	Confidence      float64
	DetectionRule   string // nullable
	ParentSessionID string // nullable
	StartedAt       int64
	EndedAt         int64  // 0 = still running
	HeadBeforeOID   string // nullable
	HeadAfterOID    string // nullable
}

// AttentionMark is one attention_marks row (a Today item state, personal to ActorID).
type AttentionMark struct {
	ActorID        string
	ItemKey        string
	Mark           string // acknowledged | snoozed | flagged_for_mac | session_reviewed | kept | done
	Until          int64  // 0 = NULL
	Note           string // nullable
	SeenContentOID string // nullable
	ActorKind      ActorKind
	At             int64
}

// AlignmentMark is one alignment_marks row: "this difference is intentional" (humans at the Mac only).
type AlignmentMark struct {
	ItemKey      string
	Reason       string
	EvidenceHash string
	ActorKind    ActorKind
	ActorID      string
	At           int64
	RevokedAt    int64 // 0 = in force
}

// DocAnchor is one doc_anchors row: how a ledger-referenced doc looked when it was judged. A snapshot holds the
// latest anchor per doc.
type DocAnchor struct {
	DocID            string
	Path             string
	ContentOID       string
	NormalizedSHA256 string
	MinHash          Signature
	CapturedAt       int64
}

// DocAlias is one doc_aliases row.
type DocAlias struct {
	AliasDocID     string
	CanonicalDocID string
	Reason         string // provisional_committed | squash_merge | rebase | unshallow | history_deepened | history_rewrite | user_*
	Method         string // exact | path | lineage | user
	At             int64
	ActorID        string // set exactly when Method is "user"
}

// InboxMark is one inbox_marks row: the content a person last saw of a doc (M5).
type InboxMark struct {
	ActorID        string
	DocID          string
	SeenContentOID string
	At             int64
}

// DecisionTripwire is one decision_tripwires row (M5).
type DecisionTripwire struct {
	ID          string
	DecisionKey string
	Kind        string // package | import | keyword | path_glob
	Pattern     string
	Enabled     bool
	ActorID     string
	At          int64
}

// DirectiveConfirmation is one directive_confirmations row (M5).
type DirectiveConfirmation struct {
	DirectiveKey string
	ConfirmedAt  int64
	Note         string // nullable
	ActorID      string
}
