package derive

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"sync"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// candidates holds the finding candidates of one pass in memory, in emission order (engines run one at a time, so
// the order is the run order).
type candidates struct {
	mu  sync.Mutex
	all []engine.Candidate
}

// engineSink is one engine's view of the pass's candidates: it accepts only candidates of rules the engine owns
// and declares as candidates.<rule> writes, and shows only the candidates of the candidates.<rule> columns the
// engine reads (§8.6: only the findings engine reads them).
type engineSink struct {
	spec  *engine.Spec
	set   *candidates
	rows  *int
	write engine.ColumnSet
	read  engine.ColumnSet
}

func newEngineSink(spec *engine.Spec, set *candidates, rows *int) *engineSink {
	return &engineSink{
		spec: spec, set: set, rows: rows,
		write: engine.NewColumnSet(spec.Writes...), read: engine.NewColumnSet(spec.Reads...),
	}
}

// Emit implements CandidateSink.
func (s *engineSink) Emit(c engine.Candidate) error { //nolint:gocritic // hugeParam: the signature is CandidateSink's.
	col := engine.CandidatesColumn(c.Rule)
	if !slices.Contains(s.spec.Rules, c.Rule) || !s.write.Has(col) {
		return fmt.Errorf("derive: engine %s emitted a candidate of %s without owning and writing %s", s.spec, c.Rule, col)
	}
	s.set.mu.Lock()
	defer s.set.mu.Unlock()
	s.set.all = append(s.set.all, c)
	*s.rows++
	return nil
}

// All implements CandidateSink: the candidates of the columns the engine reads, in emission order.
func (s *engineSink) All() []engine.Candidate {
	s.set.mu.Lock()
	defer s.set.mu.Unlock()
	var out []engine.Candidate
	for i := range s.set.all {
		if s.read.Has(engine.CandidatesColumn(s.set.all[i].Rule)) {
			out = append(out, s.set.all[i])
		}
	}
	return out
}

// wrapStores replaces env's M4 stores with ones that add the rows each successful Update writes to *rows, for the
// Report. Reads pass straight through.
func wrapStores(env *Env, rows *int) {
	if env.Graph != nil {
		env.Graph = countingGraph{env.Graph, rows}
	}
	if env.Scores != nil {
		env.Scores = countingScores{env.Scores, rows}
	}
	if env.Findings != nil {
		env.Findings = countingFindings{env.Findings, rows}
	}
}

// tally counts the rows of one store Update. A store may read an iterator more than once (to validate, then to
// write), so each counted call keeps the rows of its longest read, and the Update's rows are their sum.
type tally struct{ calls []*int }

// counted yields seq and records the rows of its longest read in t.
func counted[T any](t *tally, seq iter.Seq[T]) iter.Seq[T] {
	most := new(int)
	t.calls = append(t.calls, most)
	return func(yield func(T) bool) {
		n := 0
		defer func() { *most = max(*most, n) }()
		for v := range seq {
			n++
			if !yield(v) {
				return
			}
		}
	}
}

// add records n rows of a call that takes a slice.
func (t *tally) add(n int) { t.calls = append(t.calls, &n) }

// update runs one store Update whose rows are tallied in t, and adds them to *rows only when it succeeded.
func update(rows *int, run func(t *tally) error) error {
	var t tally
	if err := run(&t); err != nil {
		return err
	}
	for _, n := range t.calls {
		*rows += *n
	}
	return nil
}

type countingGraph struct {
	store.GraphStore
	rows *int
}

func (g countingGraph) Update(ctx context.Context, fn func(store.GraphTx) error) error {
	return update(g.rows, func(t *tally) error {
		return g.GraphStore.Update(ctx, func(tx store.GraphTx) error { return fn(countingGraphTx{tx, t}) })
	})
}

type countingGraphTx struct {
	store.GraphTx
	t *tally
}

func (t countingGraphTx) ReplaceRuleRows(key store.SnapshotKey, rule string, layer engine.Layer, edges iter.Seq[store.EdgeRecord]) error {
	return t.GraphTx.ReplaceRuleRows(key, rule, layer, counted(t.t, edges))
}

func (t countingGraphTx) ReplaceRuleRowsFrom(key store.SnapshotKey, rule string, layer engine.Layer, srcs []engine.Node, edges iter.Seq[store.EdgeRecord]) error {
	return t.GraphTx.ReplaceRuleRowsFrom(key, rule, layer, srcs, counted(t.t, edges))
}

type countingScores struct {
	store.ScoreStore
	rows *int
}

func (s countingScores) Update(ctx context.Context, fn func(store.ScoreTx) error) error {
	return update(s.rows, func(t *tally) error {
		return s.ScoreStore.Update(ctx, func(tx store.ScoreTx) error { return fn(countingScoreTx{tx, t}) })
	})
}

type countingScoreTx struct {
	store.ScoreTx
	t *tally
}

func (t countingScoreTx) SetL1Classification(key store.SnapshotKey, docs iter.Seq[store.DocClassification]) error {
	return t.ScoreTx.SetL1Classification(key, counted(t.t, docs))
}

func (t countingScoreTx) SetFreshness(key store.SnapshotKey, docs iter.Seq[store.FreshnessScore]) error {
	return t.ScoreTx.SetFreshness(key, counted(t.t, docs))
}

func (t countingScoreTx) SetValidity(key store.SnapshotKey, docs iter.Seq[store.ValidityScore]) error {
	return t.ScoreTx.SetValidity(key, counted(t.t, docs))
}

func (t countingScoreTx) SetAuthority(key store.SnapshotKey, docs iter.Seq[store.AuthorityScore]) error {
	return t.ScoreTx.SetAuthority(key, counted(t.t, docs))
}

func (t countingScoreTx) SetRanks(key store.SnapshotKey, docs iter.Seq[store.DocRank]) error {
	return t.ScoreTx.SetRanks(key, counted(t.t, docs))
}

func (t countingScoreTx) SetDecay(key store.SnapshotKey, docs iter.Seq[store.DecayScore]) error {
	return t.ScoreTx.SetDecay(key, counted(t.t, docs))
}

func (t countingScoreTx) SetCompletion(key store.SnapshotKey, docs iter.Seq[store.CompletionScore]) error {
	return t.ScoreTx.SetCompletion(key, counted(t.t, docs))
}

func (t countingScoreTx) SetLifecycleL2(key store.SnapshotKey, docs iter.Seq[store.LifecycleL2]) error {
	return t.ScoreTx.SetLifecycleL2(key, counted(t.t, docs))
}

func (t countingScoreTx) SetAuthorityLabels(key store.SnapshotKey, docs iter.Seq[store.AuthorityLabel]) error {
	return t.ScoreTx.SetAuthorityLabels(key, counted(t.t, docs))
}

func (t countingScoreTx) ReplaceTopicClusters(key store.SnapshotKey, clusters []store.TopicCluster) error {
	t.t.add(len(clusters))
	return t.ScoreTx.ReplaceTopicClusters(key, clusters)
}

func (t countingScoreTx) ReplaceComponents(key store.SnapshotKey, components []store.Component, islands []store.Island) error {
	t.t.add(len(components) + len(islands))
	return t.ScoreTx.ReplaceComponents(key, components, islands)
}

type countingFindings struct {
	store.FindingStore
	rows *int
}

func (f countingFindings) Update(ctx context.Context, fn func(store.FindingTx) error) error {
	return update(f.rows, func(t *tally) error {
		return f.FindingStore.Update(ctx, func(tx store.FindingTx) error { return fn(countingFindingTx{tx, t}) })
	})
}

type countingFindingTx struct {
	store.FindingTx
	t *tally
}

func (t countingFindingTx) ReplaceFindings(key store.SnapshotKey, findings iter.Seq[store.FindingRecord]) error {
	return t.FindingTx.ReplaceFindings(key, counted(t.t, findings))
}

func (t countingFindingTx) ReplaceSuppressionMatches(key store.SnapshotKey, matches iter.Seq[store.SuppressionMatch]) error {
	return t.FindingTx.ReplaceSuppressionMatches(key, counted(t.t, matches))
}

func (t countingFindingTx) ReplaceFingerprintAliases(key store.SnapshotKey, aliases iter.Seq[store.FingerprintAlias]) error {
	return t.FindingTx.ReplaceFingerprintAliases(key, counted(t.t, aliases))
}

func (t countingFindingTx) ReplaceAttentionItems(key store.SnapshotKey, items iter.Seq[store.AttentionItem]) error {
	return t.FindingTx.ReplaceAttentionItems(key, counted(t.t, items))
}
