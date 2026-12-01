package topics

import "plumb.app/backend/internal/engines/engine"

// RuleCompeting is the finding rule of a contested cluster (§10.7).
var RuleCompeting = engine.MustRuleID("authority.competing_descriptions@1")

// The §10.7 thresholds, one constant each (UI copy and notifications reference the constants).
const (
	// SourceOfTruthMinA is the authority the rank 1 document needs to be the Source of truth.
	SourceOfTruthMinA = 60
	// SourceOfTruthMinGap is the authority gap to rank 2 the Source of truth needs.
	SourceOfTruthMinGap = 15
	// ContestedMinA is the authority both top documents need for a cluster to be contested.
	ContestedMinA = 50
	// ContestedMaxGap is the gap below which the top two are contested (the same 15 as SourceOfTruthMinGap).
	ContestedMaxGap = SourceOfTruthMinGap
	// MinMembers is the fewest documents of a cluster.
	MinMembers = 2
	// MaxMembers is the most members one stored cluster has (store.MaxClusterMembers); a larger union keeps the
	// best ranked documents and says so in its explanation.
	MaxMembers = 1000
	// KeyHexLen is the length of a cluster key (store.ClusterKeyHexLen).
	KeyHexLen = 32
)

// The cluster kinds, the values of topic_clusters.kind.
const (
	KindExactDuplicate = "exact_duplicate"
	KindNearDuplicate  = "near_duplicate"
	KindVersionFamily  = "version_family"
	KindSameTopic      = "same_topic"
	KindSubsystemTopic = "subsystem_topic"
)

// The member roles, the values of topic_cluster_members.role.
const (
	RoleCanonical  = "canonical"
	RoleDuplicate  = "duplicate"
	RoleSuperseded = "superseded_candidate"
	RoleMember     = "member"
)

// The authority labels, the values of snapshot_documents.authority_label.
const (
	LabelSourceOfTruth = "source_of_truth"
	LabelCurrent       = "current"
	LabelProposal      = "proposal"
	LabelWorkingNotes  = "working_notes"
	LabelHistorical    = "historical"
	LabelSuperseded    = "superseded"
)

// The ledger pins that drive labels (working_notes, historical, source_of_truth).
const (
	PinSourceOfTruth = "source_of_truth"
	PinWorkingNotes  = "working_notes"
	PinHistorical    = "historical"
)

// The lifecycle_final values the labels read.
const (
	FinalSuperseded = "superseded"
	FinalArchived   = "archived"
	FinalHistorical = "historical"
	FinalCompleted  = "completed"
)

// The intents the labels and the severity read.
const (
	IntentArchitecture      = "architecture"
	IntentAgentInstructions = "agent_instructions"
	IntentDesignProposal    = "design_proposal"
	IntentPlan              = "plan"
)

// StanceFuture is the stance of a proposal.
const StanceFuture = "future"

// workingNotesIntents are the intents of a "Working notes" label.
var workingNotesIntents = map[string]bool{"investigation": true, "session_notes": true, "research": true, "meeting_notes": true}

// kindPrecedence orders the kinds when a union holds links of several: the first present kind names the cluster.
var kindPrecedence = [...]string{KindVersionFamily, KindExactDuplicate, KindNearDuplicate, KindSameTopic, KindSubsystemTopic}

const (
	competingTitle   = "{path} and {other} compete to be the main document"
	competingSummary = "Both describe the same topic and are trusted about equally (trust scores {a} and {b} out of " +
		"100), so people and AI agents cannot tell which one to believe.\n" +
		"Pick one as the main document: merge them, archive the other, or link one to the other. This card closes by itself."
	competingFix = "{path} (authority {a}) and {other} (authority {b}) describe the same topic and neither is clearly " +
		"the authority: they are within {gap_limit} points of each other. Decide which one is the source of truth: " +
		"merge them, archive or mark the other as superseded, or link them so that one points to the other. Don't " +
		"create a third document. When done, the finding will close automatically."
)

// Rules is the engine's catalogue contribution: authority.competing_descriptions@1 is an inference from scores and
// clusters, medium by default and high when either document is architecture or agent instructions.
func Rules() []engine.Rule {
	return []engine.Rule{{
		ID: RuleCompeting, Pack: engine.PackCore, Category: engine.CategoryAuthority, DefaultSeverity: engine.Medium,
		Basis: engine.Inferred, TitleTemplate: competingTitle, SummaryTemplate: competingSummary, FixPromptTemplate: competingFix,
	}}
}
