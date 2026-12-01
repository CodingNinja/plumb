package store

import (
	"context"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
)

// ScoreUnitRows is the most rows a backend writes in one unit of a score write (AM1 §12 S10, S31): the same bound as
// IndexUnitRows. A document counts as one row, a cluster as one row plus one per member, a component as one row per
// node, and a step is never split.
const ScoreUnitRows = IndexUnitRows

// MaxClusterMembers is the most members one topic cluster may have: a cluster's members come back whole from
// TopicClusters, so they are bounded when written (S10).
const MaxClusterMembers = MaxLimit

// ClusterKeyHexLen is the length of TopicCluster.Key: the first 16 bytes of sha256 over the sorted member doc uids,
// in lower-case hex (§9.1.1 "sha256(sorted member doc_uids) truncated").
const ClusterKeyHexLen = 32

// DefaultAuthority is the authority score BeginL2 gives every document: the base of the authority formula (§10.6),
// what a document has before the authority engine has run.
const DefaultAuthority = 50

// ScoreStore is the store of the classification, score, cluster and graph-shape columns of one repository's index:
// snapshot_documents (intent, stance, lifecycle and authority columns), doc_scores, topic_clusters and their
// members, graph_components, islands, and the L2 run's meta rows.
type ScoreStore interface {
	ScoreWriter
	ScoreReader
}

// ScoreWriter writes those columns. It follows the unit-of-work contract of this package: writes are applied in
// order in units of at most ScoreUnitRows rows, each atomic with its change-feed rows (S4) and applied on the
// repository's writer lane (S31). Every write is idempotent, so a re-run completes an interrupted one.
//
// Each column group has ONE owner engine, named on its setter: no other engine writes it, so engines exchange
// data through columns only and a rebuild is reproducible (§8.6).
type ScoreWriter interface {
	// Update runs fn, which records writes on the ScoreTx, and then applies them. If fn returns an error, or a call
	// on the ScoreTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(ScoreTx) error) error
}

// ScoreTx is the write handle of one ScoreWriter.Update. It is valid only until fn returns, and nothing is read
// inside it. Iterators passed to it are read while Update runs, after fn returns, and must stay valid until it
// returns. A setter that names a document the snapshot does not have, or a snapshot that is unknown, fails with
// ErrNotFound when applied; a setter on doc_scores needs BeginL2 to have run for the snapshot (ErrNotFound if not).
// Feed entities (S4): "scores" (entity id the column group: "classification", "freshness", "validity", "authority",
// "ranks", "decay", "completion", "lifecycle", "labels", "topic_clusters" or "components"; view the snapshot's feed
// view) and "scores" with entity id "l2" for BeginL2. One feed row per column group per unit, not per document
// (decisions/m4-02-store-contracts.md).
type ScoreTx interface {
	// SetL1Classification sets the L1 classification columns of snapshot_documents (intent, intent_confidence,
	// intent_basis, stance, lifecycle_base, lifecycle_base_basis). Owner: the intent engine (L1). With a dirty
	// set the input holds only the dirty documents.
	SetL1Classification(key SnapshotKey, docs iter.Seq[DocClassification]) error

	// BeginL2 starts an L2 pass: it deletes the snapshot's L2 rows (doc_scores, topic clusters and members,
	// graph components, islands, attention items, findings with their evidence, suppression matches, fingerprint
	// aliases), resets the L2 columns of snapshot_documents (lifecycle_judged, lifecycle_final,
	// lifecycle_final_basis, authority_label, authority_contested, is_session_artifact) to their defaults, writes a
	// doc_scores row for every document of the snapshot with the honest defaults (DocScoreDefaults, as_of = asOf),
	// and sets meta.as_of and meta.ledger_hash. doc_scores.completion is L1 and is kept. Owner: the runner, once
	// per L2 pass, before the first L2 engine.
	BeginL2(key SnapshotKey, asOf time.Time, ledgerHash string) error
	// PrepareL2 starts an L2 pass that keeps what the previous pass published (the staged L2 write,
	// decisions/fp-31b-staged-l2-scores.md): it deletes the doc_scores rows of documents the snapshot no longer has,
	// writes a doc_scores row with the honest defaults (DocScoreDefaults) for every document without one, sets
	// doc_scores.as_of of every row to asOf, and sets meta.as_of and meta.ledger_hash. It resets no column: each
	// engine resets its own columns (ResetL2Columns) in the transaction that writes its output, so an engine that
	// fails leaves its previous values. Feed row: "scores"/"l2", as BeginL2. Owner: the runner, once per L2 pass,
	// before the first L2 engine.
	PrepareL2(key SnapshotKey, asOf time.Time, ledgerHash string) error
	// ResetL2Columns sets cols, each one of L2ScoreColumns, back to what BeginL2 gives them, on every document of
	// the snapshot (a freshness, validity or authority column also drops its part of the explanation). Any other
	// column is rejected. One feed row "scores"/<group> per column group reset. Owner: the runner, just before an
	// engine's staged output, in the same Update.
	ResetL2Columns(key SnapshotKey, cols []engine.Column) error

	// SetFreshness sets age_days, baseline_kind, baseline_commit_oid, freshness and freshness_band. Owner: the
	// freshness engine.
	SetFreshness(key SnapshotKey, docs iter.Seq[FreshnessScore]) error
	// SetValidity sets validity. Owner: the validity engine.
	SetValidity(key SnapshotKey, docs iter.Seq[ValidityScore]) error
	// SetAuthority sets authority. Owner: the authority engine.
	SetAuthority(key SnapshotKey, docs iter.Seq[AuthorityScore]) error
	// SetRanks sets authority_rank and topic_cluster_id (given as the cluster's Key; the store resolves it to the
	// row). Owner: the topic engine, after ReplaceTopicClusters.
	SetRanks(key SnapshotKey, docs iter.Seq[DocRank]) error
	// SetDecay sets decay_sensitivity and decay_risk. Owner: the decay engine (M5 writes it; M4 never does).
	SetDecay(key SnapshotKey, docs iter.Seq[DecayScore]) error
	// SetCompletion sets completion, the one doc_scores column that is L1 (plans: tasks_checked / tasks_total);
	// BeginL2 keeps it. Owner: the completion engine (L1).
	SetCompletion(key SnapshotKey, docs iter.Seq[CompletionScore]) error
	// SetLifecycleL2 sets lifecycle_judged, lifecycle_final, lifecycle_final_basis and is_session_artifact on
	// snapshot_documents. Owner: the lifecycle engine.
	SetLifecycleL2(key SnapshotKey, docs iter.Seq[LifecycleL2]) error
	// SetAuthorityLabels sets authority_label and authority_contested on snapshot_documents. Owner: the authority
	// label step of the topic engine (it needs the clusters).
	SetAuthorityLabels(key SnapshotKey, docs iter.Seq[AuthorityLabel]) error

	// ReplaceTopicClusters makes the snapshot's topic clusters exactly clusters, with their members. A cluster
	// with no members, more than MaxClusterMembers, a Key of any other length than ClusterKeyHexLen, a duplicate
	// Key, a document twice in one cluster, or an invalid enum is rejected; a member the snapshot does not have
	// fails with ErrNotFound when applied. Owner: the topic engine.
	ReplaceTopicClusters(key SnapshotKey, clusters []TopicCluster) error
	// ReplaceComponents makes the snapshot's graph components and islands exactly components and islands. Every
	// island needs a component and a node in two components is rejected. Owner: the islands engine.
	ReplaceComponents(key SnapshotKey, components []Component, islands []Island) error
}

// AtomicScoreWriter is a ScoreWriter that can also apply one Update as a single transaction, whatever its size: a
// reader sees every write of fn, or none (the staged L2 write of one engine, decisions/fp-31b-staged-l2-scores.md).
type AtomicScoreWriter interface {
	ScoreWriter
	UpdateAtomic(ctx context.Context, fn func(ScoreTx) error) error
}

// L2ScoreColumns are the per-document L2 columns BeginL2 resets and ResetL2Columns accepts, as engine specs name
// them in Writes. doc_scores.completion is L1 and not among them.
var L2ScoreColumns = []engine.Column{
	"doc_scores.age_days", "doc_scores.baseline_kind", "doc_scores.baseline_commit_oid", "doc_scores.freshness",
	"doc_scores.freshness_band", "doc_scores.validity", "doc_scores.authority", "doc_scores.authority_rank",
	"doc_scores.topic_cluster_id", "doc_scores.decay_sensitivity", "doc_scores.decay_risk",
	"snapshot_documents.lifecycle_judged", "snapshot_documents.lifecycle_final",
	"snapshot_documents.lifecycle_final_basis", "snapshot_documents.is_session_artifact",
	"snapshot_documents.authority_label", "snapshot_documents.authority_contested",
}

// IsL2ScoreColumn reports whether c is one of L2ScoreColumns.
func IsL2ScoreColumn(c engine.Column) bool {
	for _, l := range L2ScoreColumns {
		if l == c {
			return true
		}
	}
	return false
}

// ScoreReader reads what ScoreWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next page,
// empty after the last. No method returns a row id (S8). An unknown snapshot fails with ErrNotFound.
type ScoreReader interface {
	// Classifications lists the snapshot's L1 classification by document uid.
	Classifications(ctx context.Context, key SnapshotKey, page Page) ([]DocClassification, Cursor, error)
	// DocScores lists the snapshot's doc_scores rows by document uid.
	DocScores(ctx context.Context, key SnapshotKey, page Page) ([]DocScoreRecord, Cursor, error)
	// TopicClusters lists the snapshot's clusters by key, each with its members (by document uid).
	TopicClusters(ctx context.Context, key SnapshotKey, page Page) ([]TopicCluster, Cursor, error)
	// Components lists the nodes of one graph component by node kind, then id.
	Components(ctx context.Context, key SnapshotKey, component int, page Page) ([]engine.Node, Cursor, error)
	// Islands lists the snapshot's islands by component id.
	Islands(ctx context.Context, key SnapshotKey, page Page) ([]Island, Cursor, error)
	// RunMeta returns the snapshot's L2 run meta, or ErrNotFound when no L2 pass has begun on it.
	RunMeta(ctx context.Context, key SnapshotKey) (RunMeta, error)
}

// RunMeta is meta.as_of and meta.ledger_hash of a snapshot's last L2 pass: the frozen clock every L2 timestamp
// equals and the hash of the ledger snapshot the pass read. The store keeps as_of in milliseconds.
type RunMeta struct {
	AsOf       time.Time
	LedgerHash string
}

// DocClassification is the L1 classification of one snapshot document (snapshot_documents). The values are the
// §9.2 CHECK values as text, as in SnapshotDocumentRecord.
type DocClassification struct {
	Doc                core.DocUID
	Intent             string
	IntentConfidence   float64
	IntentBasis        string // frontmatter, path, structure, ai_hypothesis or user
	Stance             string // current, future, past or mixed
	LifecycleBase      string // active, completed, superseded, archived or historical
	LifecycleBaseBasis string
}

// FreshnessBand is doc_scores.freshness_band.
type FreshnessBand string

// The freshness bands.
const (
	BandFresh    FreshnessBand = "fresh"
	BandDrifting FreshnessBand = "drifting"
	BandStale    FreshnessBand = "stale"
	BandUnknown  FreshnessBand = "unknown"
	BandExempt   FreshnessBand = "exempt"
)

// Valid reports whether b is a known band.
func (b FreshnessBand) Valid() bool {
	switch b {
	case BandFresh, BandDrifting, BandStale, BandUnknown, BandExempt:
		return true
	default:
		return false
	}
}

// BaselineKind is doc_scores.baseline_kind: what the age of a document is measured from.
type BaselineKind string

// The baseline kinds.
const (
	BaselineVerification BaselineKind = "verification"
	BaselineLastChange   BaselineKind = "last_change"
	BaselineCreation     BaselineKind = "creation"
)

// Valid reports whether k is a known baseline kind.
func (k BaselineKind) Valid() bool {
	return k == BaselineVerification || k == BaselineLastChange || k == BaselineCreation
}

// Validity is doc_scores.validity.
type Validity string

// The validities.
const (
	ValidityVerifiedCurrent     Validity = "verified_current"
	ValidityDrifted             Validity = "drifted"
	ValidityEvidenceBroken      Validity = "evidence_broken"
	ValidityUnknown             Validity = "unknown"
	ValiditySuspectedInaccurate Validity = "suspected_inaccurate"
)

// Valid reports whether v is a known validity.
func (v Validity) Valid() bool {
	switch v {
	case ValidityVerifiedCurrent, ValidityDrifted, ValidityEvidenceBroken, ValidityUnknown, ValiditySuspectedInaccurate:
		return true
	default:
		return false
	}
}

// AuthorityLabelKind is snapshot_documents.authority_label.
type AuthorityLabelKind string

// The authority labels.
const (
	LabelSourceOfTruth AuthorityLabelKind = "source_of_truth"
	LabelCurrent       AuthorityLabelKind = "current"
	LabelProposal      AuthorityLabelKind = "proposal"
	LabelWorkingNotes  AuthorityLabelKind = "working_notes"
	LabelHistorical    AuthorityLabelKind = "historical"
	LabelSuperseded    AuthorityLabelKind = "superseded"
)

// Valid reports whether l is a known label.
func (l AuthorityLabelKind) Valid() bool {
	switch l {
	case LabelSourceOfTruth, LabelCurrent, LabelProposal, LabelWorkingNotes, LabelHistorical, LabelSuperseded:
		return true
	default:
		return false
	}
}

// LifecycleFinal is snapshot_documents.lifecycle_final (§8.6): the judged lifecycle plus draft and needs_review.
type LifecycleFinal string

// The final lifecycles.
const (
	FinalDraft       LifecycleFinal = "draft"
	FinalActive      LifecycleFinal = "active"
	FinalNeedsReview LifecycleFinal = "needs_review"
	FinalCompleted   LifecycleFinal = "completed"
	FinalSuperseded  LifecycleFinal = "superseded"
	FinalArchived    LifecycleFinal = "archived"
	FinalHistorical  LifecycleFinal = "historical"
)

// Valid reports whether l is a known final lifecycle.
func (l LifecycleFinal) Valid() bool {
	switch l {
	case FinalDraft, FinalActive, FinalNeedsReview, FinalCompleted, FinalSuperseded, FinalArchived, FinalHistorical:
		return true
	default:
		return false
	}
}

// ClusterKind is topic_clusters.kind.
type ClusterKind string

// The cluster kinds.
const (
	ClusterExactDuplicate ClusterKind = "exact_duplicate"
	ClusterNearDuplicate  ClusterKind = "near_duplicate"
	ClusterVersionFamily  ClusterKind = "version_family"
	ClusterSameTopic      ClusterKind = "same_topic"
	ClusterSubsystemTopic ClusterKind = "subsystem_topic"
)

// Valid reports whether k is a known cluster kind.
func (k ClusterKind) Valid() bool {
	switch k {
	case ClusterExactDuplicate, ClusterNearDuplicate, ClusterVersionFamily, ClusterSameTopic, ClusterSubsystemTopic:
		return true
	default:
		return false
	}
}

// ClusterRole is topic_cluster_members.role.
type ClusterRole string

// The cluster roles.
const (
	RoleCanonical           ClusterRole = "canonical"
	RoleDuplicate           ClusterRole = "duplicate"
	RoleSupersededCandidate ClusterRole = "superseded_candidate"
	RoleMember              ClusterRole = "member"
)

// Valid reports whether r is a known role.
func (r ClusterRole) Valid() bool {
	return r == RoleCanonical || r == RoleDuplicate || r == RoleSupersededCandidate || r == RoleMember
}

// DocScoreDefaults are the doc_scores values BeginL2 writes for every document: what is honestly known before any
// engine has run. A column group no engine wrote therefore reads as "unknown", never as a made-up number. Doc and
// AsOf are filled per document and per run.
var DocScoreDefaults = DocScoreRecord{
	BaselineKind: BaselineCreation,
	Band:         BandUnknown,
	Validity:     ValidityUnknown,
	Authority:    DefaultAuthority,
	Explanation:  "{}",
}

// DocScoreRecord is one doc_scores row. Nil pointers are NULL. Explanation is JSON (§10.6). AsOf equals
// RunMeta.AsOf.
type DocScoreRecord struct {
	Doc              core.DocUID
	AgeDays          float64
	BaselineKind     BaselineKind
	BaselineCommit   core.ObjectID // zero if none
	Freshness        *int          // nil when exempt or unknown
	Band             FreshnessBand
	Validity         Validity
	Authority        int
	AuthorityRank    *int
	TopicCluster     string // the cluster's Key, "" for none
	DecaySensitivity *float64
	DecayRisk        *float64
	Completion       *float64
	Explanation      string
	AsOf             time.Time
}

// FreshnessScore is the freshness column group of one document.
type FreshnessScore struct {
	Doc            core.DocUID
	AgeDays        float64
	BaselineKind   BaselineKind
	BaselineCommit core.ObjectID // zero if none
	Freshness      *int          // nil when exempt or unknown
	Band           FreshnessBand
	// Explanation is the freshness part of the explanation JSON; the store merges it under the key "freshness".
	Explanation string
}

// ValidityScore is the validity column group of one document.
type ValidityScore struct {
	Doc      core.DocUID
	Validity Validity
	// Explanation is merged under the key "validity".
	Explanation string
}

// AuthorityScore is the authority column group of one document.
type AuthorityScore struct {
	Doc       core.DocUID
	Authority int // 0..100
	// Explanation is merged under the key "authority".
	Explanation string
}

// DocRank is the rank group of one document: its authority rank and topic cluster.
type DocRank struct {
	Doc           core.DocUID
	AuthorityRank *int   // nil for none
	TopicCluster  string // a TopicCluster.Key, "" for none
}

// DecayScore is the decay column group of one document (written from M5).
type DecayScore struct {
	Doc              core.DocUID
	DecaySensitivity *float64
	DecayRisk        *float64
}

// CompletionScore is the completion column of one document: tasks_checked / tasks_total of a plan.
type CompletionScore struct {
	Doc        core.DocUID
	Completion *float64 // nil clears it
}

// LifecycleL2 is the L2 lifecycle column group of one snapshot document.
type LifecycleL2 struct {
	Doc               core.DocUID
	Judged            string // active, completed, superseded, archived or historical
	Final             LifecycleFinal
	FinalBasis        string
	IsSessionArtifact bool
}

// AuthorityLabel is the authority label group of one snapshot document.
type AuthorityLabel struct {
	Doc       core.DocUID
	Label     AuthorityLabelKind
	Contested bool
}

// TopicCluster is one topic_clusters row with its members. Key is the cluster_key: ClusterKeyHexLen hex characters
// of sha256 over the sorted member doc uids, so a cluster keeps its identity across rebuilds (§9.1.1).
type TopicCluster struct {
	Key          string
	Kind         ClusterKind
	Label        string
	Canonical    core.DocUID // zero if none
	AuthorityGap *int
	IsContested  bool
	Explanation  string // JSON
	Members      []ClusterMember
}

// ClusterMember is one topic_cluster_members row.
type ClusterMember struct {
	Doc        core.DocUID
	Similarity *float64
	Role       ClusterRole
}

// Component is one connected component of the graph: the id the engine assigned (numbered by each component's
// smallest node, so it is stable across rebuilds and never a database id) and its nodes.
type Component struct {
	ID    int
	Nodes []engine.Node
}

// Island is one islands row: a component cut off from the rest of the documentation. Newest and Oldest are zero
// when unknown.
type Island struct {
	Component   int
	DocCount    int
	FileCount   int
	Newest      time.Time
	Oldest      time.Time
	Label       string
	Explanation string // JSON
}
