package store

import (
	"context"
	"iter"
	"time"
)

// ViewsUnitRows is the most rows a backend writes in one unit of a views write (AM1 §12 S10, S31). Every replace of
// this store is one unit and is never split, so a caller keeps one replace within this bound.
const ViewsUnitRows = IndexUnitRows

// ViewStore is the store of the derived read models of M5: change reports, co-change statistics, capsules,
// briefings and health reports (tables change_reports, cochange_stats, capsules, briefings, health_reports, §9.2).
// Change reports and co-change statistics are L1 (content-addressed or per repository); capsules, briefings and
// health reports are L2 and replaced per snapshot.
type ViewStore interface {
	ViewWriter
	ViewReader
}

// ViewWriter follows the unit-of-work contract of this package: writes are applied in order, each replace one unit
// atomic with its change-feed row (S4), on the repository's writer lane (S31), and idempotent.
type ViewWriter interface {
	// Update runs fn, which records writes on the ViewTx, and then applies them. If fn returns an error, or a call
	// on the ViewTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(ViewTx) error) error
}

// ViewTx is the write handle of one ViewWriter.Update. It is valid only until fn returns. Iterators passed to it are
// read while Update runs, after fn returns. Feed entity (S4): "views" with the entity id of the table written
// ("change_reports", "cochange/<doc id>", "capsules", "briefings", "health_reports", "system_graphs"), one row per call; snapshot
// tables use the snapshot's feed view, the others the primary view.
type ViewTx interface {
	// PutChangeReports stores reports, each replacing the stored report of the same (old, new) pair (a newer rule
	// version replaces an older one). A report has both content oids, a positive rule version, a JSON report and a
	// rewrite ratio in [0, 1].
	PutChangeReports(reports iter.Seq[ChangeReportRecord]) error
	// ReplaceCochange makes the co-change rows of docID exactly rows. Rows need a valid scope kind and a scope id,
	// non-negative counts and probabilities in [0, 1]; a duplicate (scope kind, scope id) is rejected.
	ReplaceCochange(docID string, rows iter.Seq[CochangeRecord]) error
	// ReplaceCapsules makes the snapshot's capsules exactly capsules. An unknown snapshot fails with ErrNotFound
	// when applied; a duplicate (subsystem, budget) is rejected.
	ReplaceCapsules(key SnapshotKey, capsules iter.Seq[CapsuleRecord]) error
	// ReplaceBriefings makes the snapshot's briefings exactly briefings (one per stage).
	ReplaceBriefings(key SnapshotKey, briefings iter.Seq[BriefingRecord]) error
	// ReplaceHealthReports makes the snapshot's health reports exactly reports (one per computed-at instant). No
	// engine fills this table in v1; it is a seam (M13).
	ReplaceHealthReports(key SnapshotKey, reports iter.Seq[HealthReportRecord]) error
	// ReplaceSystemGraphs makes the snapshot's system graph exactly graphs (at most one: the connections between its
	// systems and its decision counts, table system_graphs, L2). Both JSON values must be valid JSON; two graphs are
	// rejected. An empty seq removes the graph, so readers say "not computed yet".
	ReplaceSystemGraphs(key SnapshotKey, graphs iter.Seq[SystemGraphRecord]) error
	// ReplaceDecisionWatches makes the snapshot's suggested decision watches (table decision_watches, L2) exactly
	// rows. A row needs a decision key, a watch id, a known kind, a pattern and its words; a duplicate (decision key,
	// watch id) is rejected. An empty seq removes them all.
	ReplaceDecisionWatches(key SnapshotKey, rows iter.Seq[DecisionWatchRecord]) error
}

// ViewReader reads what ViewWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next page, empty
// after the last. A missing row fails with ErrNotFound; no method returns a row id (S8).
type ViewReader interface {
	// ChangeReport returns the report of the (old, new) pair if it was stored with ruleVersion; a report of another
	// version is ErrNotFound (the caller recomputes and stores it).
	ChangeReport(ctx context.Context, oldOID, newOID string, ruleVersion int) (ChangeReportRecord, error)
	// Cochange lists the co-change rows of docID ordered by scope kind, then scope id.
	Cochange(ctx context.Context, docID string, page Page) ([]CochangeRecord, Cursor, error)
	// Capsule returns the capsule of (key, subsystem, budget).
	Capsule(ctx context.Context, key SnapshotKey, subsystem string, budgetTokens int) (CapsuleRecord, error)
	// Capsules lists the snapshot's capsules ordered by subsystem, then budget. An unknown snapshot is ErrNotFound.
	Capsules(ctx context.Context, key SnapshotKey, page Page) ([]CapsuleRecord, Cursor, error)
	// Briefing returns the briefing of (key, stage).
	Briefing(ctx context.Context, key SnapshotKey, stage BriefingStage) (BriefingRecord, error)
	// HealthReports lists the snapshot's health reports, newest first.
	HealthReports(ctx context.Context, key SnapshotKey, page Page) ([]HealthReportRecord, Cursor, error)
	// SystemGraph returns the snapshot's system graph, with its connections. ErrNotFound when none was computed.
	SystemGraph(ctx context.Context, key SnapshotKey) (SystemGraphRecord, error)
	// SystemDecisionCounts returns only the decision counts JSON of the snapshot's system graph (a small read for
	// the Systems list). ErrNotFound when none was computed.
	SystemDecisionCounts(ctx context.Context, key SnapshotKey) ([]byte, error)
	// DecisionWatches returns the suggested watches of the given decisions in the snapshot, ordered by decision key
	// and then ordinal (at most MaxDecisionWatchKeys keys per call; more is an error). Decisions with none are
	// absent. An unknown snapshot is ErrNotFound; a snapshot that has not been derived yet reads as no watches.
	DecisionWatches(ctx context.Context, key SnapshotKey, decisionKeys []string) ([]DecisionWatchRecord, error)
	// AllDecisionWatches lists every suggested watch of the snapshot, ordered by decision key and then watch id.
	AllDecisionWatches(ctx context.Context, key SnapshotKey, page Page) ([]DecisionWatchRecord, Cursor, error)
}

// MaxDecisionWatchKeys bounds the decisions one DecisionWatches call reads.
const MaxDecisionWatchKeys = 500

// DecisionWatchRecord is one decision_watches row: a watch Plumb suggested for a decision, derived at index time from
// the decision's rejected and deferred options. ID is stable (the same decision, kind and pattern always give the
// same id), so a person's switch in the ledger finds it again. Text says in plain words what the watch does.
type DecisionWatchRecord struct {
	DecisionKey, ID, Kind, Pattern, Text string
	Ordinal                              int
}

// ChangeReportRecord is one change_reports row. Report is JSON (section alignment, claim value changes, references
// added and removed, tasks).
type ChangeReportRecord struct {
	OldContentOID, NewContentOID string
	RuleVersion                  int
	Report                       []byte
	RewriteRatio                 float64
}

// CochangeScope is the kind of scope a co-change row counts.
type CochangeScope string

// The co-change scopes.
const (
	CochangeSubsystem CochangeScope = "subsystem"
	CochangeFile      CochangeScope = "file"
)

// Valid reports whether s is a known scope kind.
func (s CochangeScope) Valid() bool { return s == CochangeSubsystem || s == CochangeFile }

// CochangeRecord is one cochange_stats row of the repository, keyed (DocID, ScopeKind, ScopeID).
type CochangeRecord struct {
	DocID                                         string
	ScopeKind                                     CochangeScope
	ScopeID                                       string
	ScopeChanges, CoUpdates, MissedSinceDocChange int
	PUpdate, Lift                                 float64
	ThroughCommitOID                              string
}

// CapsuleRecord is one capsules row. BuiltAt is the run's as_of, never the wall clock.
type CapsuleRecord struct {
	Subsystem     string
	BudgetTokens  int
	CapsuleHash   string
	TokenEstimate int
	Markdown      string
	JSON          []byte
	BuiltAt       time.Time
}

// BriefingStage is the stage of a briefing.
type BriefingStage string

// The briefing stages.
const (
	BriefingDeterministic BriefingStage = "deterministic"
	BriefingOnDevice      BriefingStage = "on_device"
)

// Valid reports whether s is a known stage.
func (s BriefingStage) Valid() bool { return s == BriefingDeterministic || s == BriefingOnDevice }

// BriefingRecord is one briefings row.
type BriefingRecord struct {
	Stage   BriefingStage
	JSON    []byte
	BuiltAt time.Time
}

// HealthReportRecord is one health_reports row; ComputedAt is the run's as_of. Metrics and Counts are JSON.
type HealthReportRecord struct {
	ComputedAt time.Time
	Metrics    []byte
	Counts     []byte
	Headline   string
}

// SystemGraphRecord is one system_graphs row. Graph is JSON (the connections between systems, each with its
// evidence), DecisionCounts is JSON (an object of system key to the number of its decisions). BuiltAt is the run's
// as_of, never the wall clock.
type SystemGraphRecord struct {
	Graph, DecisionCounts []byte
	BuiltAt               time.Time
}
