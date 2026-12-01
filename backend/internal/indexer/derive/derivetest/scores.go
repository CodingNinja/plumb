package derivetest

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"iter"
	"maps"
	"slices"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

// Scores is the in-memory store.ScoreStore. It keeps the semantics of store/scores.go: column groups are written
// by their setters only, BeginL2 resets the L2 state and writes the honest defaults, PrepareL2 keeps it and
// ResetL2Columns resets the named columns, and a doc_scores setter needs BeginL2 or PrepareL2 to have run. Every
// Update is applied whole, so UpdateAtomic is Update.
type Scores struct{ w *world }

var _ store.AtomicScoreWriter = (*Scores)(nil)

// UpdateAtomic implements store.AtomicScoreWriter.
func (s *Scores) UpdateAtomic(ctx context.Context, fn func(store.ScoreTx) error) error {
	return s.Update(ctx, fn)
}

// Update implements store.ScoreWriter.
func (s *Scores) Update(ctx context.Context, fn func(store.ScoreTx) error) error {
	tx := &scoreTx{}
	if err := fn(tx); err != nil {
		return err
	}
	if tx.err != nil {
		return tx.err
	}
	return s.w.apply(ctx, tx.ops)
}

type scoreTx struct {
	ops []op
	err error
}

func (t *scoreTx) add(key store.SnapshotKey, run func(*ctxState) error) {
	t.ops = append(t.ops, op{key, run})
}

func (t *scoreTx) reject(format string, args ...any) error {
	err := fmt.Errorf("derivetest: "+format, args...)
	if t.err == nil {
		t.err = err
	}
	return err
}

// group records a per-document column group: docs are validated now, existence is checked when applied, and set
// writes the group into the working state. doScores says the group lives on doc_scores, which needs BeginL2.
func group[T any](t *scoreTx, key store.SnapshotKey, docs iter.Seq[T], doc func(*T) core.DocUID, valid func(*T) error,
	doScores bool, set func(*snapState, *T) error,
) error {
	items := slices.Collect(docs)
	for i := range items {
		if err := valid(&items[i]); err != nil {
			return t.reject("%v", err)
		}
	}
	t.add(key, func(c *ctxState) error {
		if doScores && c.st.meta == nil {
			return fmt.Errorf("%w: no L2 pass has begun on snapshot %s (BeginL2)", store.ErrNotFound, key.ViewID())
		}
		for i := range items {
			if err := c.hasDoc(doc(&items[i])); err != nil {
				return err
			}
			if err := set(c.st, &items[i]); err != nil {
				return err
			}
		}
		return nil
	})
	return nil
}

func inRange(name string, v, hi float64) error {
	if v < 0 || v > hi {
		return fmt.Errorf("%s %v outside [0, %v]", name, v, hi)
	}
	return nil
}

func (t *scoreTx) SetL1Classification(key store.SnapshotKey, docs iter.Seq[store.DocClassification]) error {
	return group(t, key, docs, func(d *store.DocClassification) core.DocUID { return d.Doc },
		func(d *store.DocClassification) error { return inRange("intent confidence", d.IntentConfidence, 1) }, false,
		func(st *snapState, d *store.DocClassification) error { st.class[d.Doc] = *d; return nil })
}

func (t *scoreTx) BeginL2(key store.SnapshotKey, asOf time.Time, ledgerHash string) error {
	if asOf.IsZero() {
		return t.reject("BeginL2 needs an as_of")
	}
	asOf = time.UnixMilli(asOf.UnixMilli()).UTC() // the store keeps milliseconds
	t.add(key, func(c *ctxState) error {
		st := c.st
		keep := st.completion
		fresh := newSnapState()
		fresh.edges, fresh.class, fresh.completion = st.edges, st.class, keep
		// Like the real store (clearL2, decisions/b2-46-settled.md), BeginL2 leaves what the previous pass published
		// until the new pass replaces it: findings family, topic clusters, components and islands.
		fresh.findings, fresh.matches, fresh.aliases, fresh.attention = st.findings, st.matches, st.aliases, st.attention
		fresh.clusters, fresh.components, fresh.islands = st.clusters, st.components, st.islands
		*st = *fresh
		for d := range c.docs {
			rec := store.DocScoreDefaults
			rec.Doc, rec.AsOf = d, asOf
			rec.Completion = keep[d]
			st.scores[d] = rec
		}
		st.meta = &store.RunMeta{AsOf: asOf, LedgerHash: ledgerHash}
		return nil
	})
	return nil
}

// PrepareL2 implements store.ScoreTx: the snapshot keeps every value; documents it lost lose their row, new ones
// get the defaults, and every row and the meta take the new as_of.
func (t *scoreTx) PrepareL2(key store.SnapshotKey, asOf time.Time, ledgerHash string) error {
	if asOf.IsZero() {
		return t.reject("PrepareL2 needs an as_of")
	}
	asOf = time.UnixMilli(asOf.UnixMilli()).UTC()
	t.add(key, func(c *ctxState) error {
		st := c.st
		for d := range st.scores {
			if _, ok := c.docs[d]; !ok {
				delete(st.scores, d)
			}
		}
		for d := range c.docs {
			rec, ok := st.scores[d]
			if !ok {
				rec = store.DocScoreDefaults
				rec.Doc, rec.Completion = d, st.completion[d]
			}
			rec.AsOf = asOf
			st.scores[d] = rec
		}
		st.meta = &store.RunMeta{AsOf: asOf, LedgerHash: ledgerHash}
		return nil
	})
	return nil
}

// ResetL2Columns implements store.ScoreTx. The lifecycle and label columns live on one record per document here: a
// record whose columns are all reset is dropped, as BeginL2 drops it.
func (t *scoreTx) ResetL2Columns(key store.SnapshotKey, cols []engine.Column) error {
	for _, c := range cols {
		if !store.IsL2ScoreColumn(c) {
			return t.reject("%s is not an L2 score column", c)
		}
	}
	cols = slices.Clone(cols)
	t.add(key, func(c *ctxState) error {
		if c.st.meta == nil {
			return fmt.Errorf("%w: no L2 pass has begun on snapshot %s (PrepareL2)", store.ErrNotFound, key.ViewID())
		}
		def := &store.DocScoreDefaults
		for d, r := range c.st.scores {
			for _, col := range cols {
				var err error
				switch col {
				case "doc_scores.age_days":
					r.AgeDays = def.AgeDays
				case "doc_scores.baseline_kind":
					r.BaselineKind = def.BaselineKind
				case "doc_scores.baseline_commit_oid":
					r.BaselineCommit = def.BaselineCommit
				case "doc_scores.freshness":
					r.Freshness = nil
				case "doc_scores.freshness_band":
					r.Band = def.Band
				case "doc_scores.validity":
					r.Validity = def.Validity
				case "doc_scores.authority":
					r.Authority = def.Authority
				case "doc_scores.authority_rank":
					r.AuthorityRank = nil
				case "doc_scores.topic_cluster_id":
					r.TopicCluster = ""
				case "doc_scores.decay_sensitivity":
					r.DecaySensitivity = nil
				case "doc_scores.decay_risk":
					r.DecayRisk = nil
				}
				if part := explanationOf(col); part != "" {
					if r.Explanation, err = dropExplanation(r.Explanation, part); err != nil {
						return err
					}
				}
			}
			c.st.scores[d] = r
		}
		for d, l := range c.st.lifecycle {
			for _, col := range cols {
				switch col {
				case "snapshot_documents.lifecycle_judged":
					l.Judged = ""
				case "snapshot_documents.lifecycle_final":
					l.Final = ""
				case "snapshot_documents.lifecycle_final_basis":
					l.FinalBasis = ""
				case "snapshot_documents.is_session_artifact":
					l.IsSessionArtifact = false
				}
			}
			if l == (store.LifecycleL2{Doc: d}) {
				delete(c.st.lifecycle, d)
			} else {
				c.st.lifecycle[d] = l
			}
		}
		for d, l := range c.st.labels {
			for _, col := range cols {
				switch col {
				case "snapshot_documents.authority_label":
					l.Label = ""
				case "snapshot_documents.authority_contested":
					l.Contested = false
				}
			}
			if l == (store.AuthorityLabel{Doc: d}) {
				delete(c.st.labels, d)
			} else {
				c.st.labels[d] = l
			}
		}
		return nil
	})
	return nil
}

// explanationOf is the key of the explanation part a column's group merges ("" for none).
func explanationOf(c engine.Column) string {
	switch c {
	case "doc_scores.age_days", "doc_scores.baseline_kind", "doc_scores.baseline_commit_oid", "doc_scores.freshness",
		"doc_scores.freshness_band":
		return "freshness"
	case "doc_scores.validity":
		return "validity"
	case "doc_scores.authority":
		return "authority"
	}
	return ""
}

// dropExplanation removes the part name from the JSON object doc.
func dropExplanation(doc, name string) (string, error) {
	m := map[string]jsontext.Value{}
	if doc != "" {
		if err := json.Unmarshal([]byte(doc), &m); err != nil {
			return "", fmt.Errorf("stored explanation %q: %w", doc, err)
		}
	}
	if _, ok := m[name]; !ok {
		return doc, nil
	}
	delete(m, name)
	b, err := json.Marshal(m, json.Deterministic(true))
	return string(b), err
}

// mergeExplanation merges part under name into the JSON object doc.
func mergeExplanation(doc, name, part string) (string, error) {
	if part == "" {
		return doc, nil
	}
	if !jsontext.Value(part).IsValid() {
		return "", fmt.Errorf("explanation %q is not JSON", part)
	}
	m := map[string]jsontext.Value{}
	if doc != "" {
		if err := json.Unmarshal([]byte(doc), &m); err != nil {
			return "", fmt.Errorf("stored explanation %q: %w", doc, err)
		}
	}
	m[name] = jsontext.Value(part)
	b, err := json.Marshal(m, json.Deterministic(true))
	return string(b), err
}

func (t *scoreTx) SetFreshness(key store.SnapshotKey, docs iter.Seq[store.FreshnessScore]) error {
	return group(t, key, docs, func(d *store.FreshnessScore) core.DocUID { return d.Doc },
		func(d *store.FreshnessScore) error {
			switch {
			case !d.Band.Valid():
				return fmt.Errorf("invalid freshness band %q", d.Band)
			case !d.BaselineKind.Valid():
				return fmt.Errorf("invalid baseline kind %q", d.BaselineKind)
			case d.Freshness != nil && (*d.Freshness < 0 || *d.Freshness > 100):
				return fmt.Errorf("freshness %d outside [0, 100]", *d.Freshness)
			}
			_, e := mergeExplanation("{}", "freshness", d.Explanation)
			return e
		}, true,
		func(st *snapState, d *store.FreshnessScore) (err error) {
			r := st.scores[d.Doc]
			r.AgeDays, r.BaselineKind, r.BaselineCommit, r.Freshness, r.Band = d.AgeDays, d.BaselineKind, d.BaselineCommit, d.Freshness, d.Band
			r.Explanation, err = mergeExplanation(r.Explanation, "freshness", d.Explanation)
			st.scores[d.Doc] = r
			return err
		})
}

func (t *scoreTx) SetValidity(key store.SnapshotKey, docs iter.Seq[store.ValidityScore]) error {
	return group(t, key, docs, func(d *store.ValidityScore) core.DocUID { return d.Doc },
		func(d *store.ValidityScore) error {
			if !d.Validity.Valid() {
				return fmt.Errorf("invalid validity %q", d.Validity)
			}
			_, e := mergeExplanation("{}", "validity", d.Explanation)
			return e
		}, true,
		func(st *snapState, d *store.ValidityScore) (err error) {
			r := st.scores[d.Doc]
			r.Validity = d.Validity
			r.Explanation, err = mergeExplanation(r.Explanation, "validity", d.Explanation)
			st.scores[d.Doc] = r
			return err
		})
}

func (t *scoreTx) SetAuthority(key store.SnapshotKey, docs iter.Seq[store.AuthorityScore]) error {
	return group(t, key, docs, func(d *store.AuthorityScore) core.DocUID { return d.Doc },
		func(d *store.AuthorityScore) error {
			if err := inRange("authority", float64(d.Authority), 100); err != nil {
				return err
			}
			_, e := mergeExplanation("{}", "authority", d.Explanation)
			return e
		}, true,
		func(st *snapState, d *store.AuthorityScore) (err error) {
			r := st.scores[d.Doc]
			r.Authority = d.Authority
			r.Explanation, err = mergeExplanation(r.Explanation, "authority", d.Explanation)
			st.scores[d.Doc] = r
			return err
		})
}

func (t *scoreTx) SetRanks(key store.SnapshotKey, docs iter.Seq[store.DocRank]) error {
	return group(t, key, docs, func(d *store.DocRank) core.DocUID { return d.Doc },
		func(*store.DocRank) error { return nil }, true,
		func(st *snapState, d *store.DocRank) error {
			if d.TopicCluster != "" && !slices.ContainsFunc(st.clusters, func(c store.TopicCluster) bool { return c.Key == d.TopicCluster }) {
				return fmt.Errorf("%w: topic cluster %q", store.ErrNotFound, d.TopicCluster)
			}
			r := st.scores[d.Doc]
			r.AuthorityRank, r.TopicCluster = d.AuthorityRank, d.TopicCluster
			st.scores[d.Doc] = r
			return nil
		})
}

func (t *scoreTx) SetDecay(key store.SnapshotKey, docs iter.Seq[store.DecayScore]) error {
	return group(t, key, docs, func(d *store.DecayScore) core.DocUID { return d.Doc },
		func(d *store.DecayScore) error {
			if d.DecayRisk != nil {
				return inRange("decay risk", *d.DecayRisk, 1)
			}
			return nil
		}, true,
		func(st *snapState, d *store.DecayScore) error {
			r := st.scores[d.Doc]
			r.DecaySensitivity, r.DecayRisk = d.DecaySensitivity, d.DecayRisk
			st.scores[d.Doc] = r
			return nil
		})
}

// SetCompletion is the one doc_scores setter that works before BeginL2: completion is L1 and BeginL2 keeps it
// (decisions/m4-05-harness.md).
func (t *scoreTx) SetCompletion(key store.SnapshotKey, docs iter.Seq[store.CompletionScore]) error {
	return group(t, key, docs, func(d *store.CompletionScore) core.DocUID { return d.Doc },
		func(d *store.CompletionScore) error {
			if d.Completion != nil {
				return inRange("completion", *d.Completion, 1)
			}
			return nil
		}, false,
		func(st *snapState, d *store.CompletionScore) error {
			st.completion[d.Doc] = d.Completion
			if r, ok := st.scores[d.Doc]; ok {
				r.Completion = d.Completion
				st.scores[d.Doc] = r
			}
			return nil
		})
}

var judgedLifecycles = []string{"active", "completed", "superseded", "archived", "historical"}

func (t *scoreTx) SetLifecycleL2(key store.SnapshotKey, docs iter.Seq[store.LifecycleL2]) error {
	return group(t, key, docs, func(d *store.LifecycleL2) core.DocUID { return d.Doc },
		func(d *store.LifecycleL2) error {
			if !slices.Contains(judgedLifecycles, d.Judged) || !d.Final.Valid() {
				return fmt.Errorf("invalid lifecycle judged %q final %q", d.Judged, d.Final)
			}
			return nil
		}, false,
		func(st *snapState, d *store.LifecycleL2) error { st.lifecycle[d.Doc] = *d; return nil })
}

func (t *scoreTx) SetAuthorityLabels(key store.SnapshotKey, docs iter.Seq[store.AuthorityLabel]) error {
	return group(t, key, docs, func(d *store.AuthorityLabel) core.DocUID { return d.Doc },
		func(d *store.AuthorityLabel) error {
			if !d.Label.Valid() {
				return fmt.Errorf("invalid authority label %q", d.Label)
			}
			return nil
		}, false,
		func(st *snapState, d *store.AuthorityLabel) error { st.labels[d.Doc] = *d; return nil })
}

func (t *scoreTx) ReplaceTopicClusters(key store.SnapshotKey, clusters []store.TopicCluster) error {
	keys := map[string]bool{}
	for i := range clusters {
		c := &clusters[i]
		switch {
		case len(c.Key) != store.ClusterKeyHexLen:
			return t.reject("cluster key %q is not %d characters", c.Key, store.ClusterKeyHexLen)
		case keys[c.Key]:
			return t.reject("duplicate cluster key %q", c.Key)
		case len(c.Members) == 0:
			return t.reject("cluster %q has no members", c.Key)
		case len(c.Members) > store.MaxClusterMembers:
			return t.reject("cluster %q has %d members", c.Key, len(c.Members))
		case !c.Kind.Valid():
			return t.reject("cluster %q has invalid kind %q", c.Key, c.Kind)
		}
		keys[c.Key] = true
		in := map[core.DocUID]bool{}
		for _, m := range c.Members {
			if in[m.Doc] || !m.Role.Valid() {
				return t.reject("cluster %q: member %s twice or with invalid role %q", c.Key, m.Doc, m.Role)
			}
			in[m.Doc] = true
		}
	}
	cp := make([]store.TopicCluster, len(clusters))
	for i := range clusters {
		cp[i] = clusters[i]
		cp[i].Members = slices.Clone(clusters[i].Members)
		slices.SortFunc(cp[i].Members, func(a, b store.ClusterMember) int { return a.Doc.Compare(b.Doc) })
	}
	slices.SortFunc(cp, func(a, b store.TopicCluster) int { return cmp.Compare(a.Key, b.Key) })
	t.add(key, func(c *ctxState) error {
		for i := range cp {
			for _, m := range cp[i].Members {
				if err := c.hasDoc(m.Doc); err != nil {
					return err
				}
			}
		}
		c.st.clusters = cp
		for d := range c.st.scores {
			if r := c.st.scores[d]; r.TopicCluster != "" && !keys[r.TopicCluster] {
				r.TopicCluster = ""
				c.st.scores[d] = r
			}
		}
		return nil
	})
	return nil
}

func (t *scoreTx) ReplaceComponents(key store.SnapshotKey, components []store.Component, islands []store.Island) error {
	ids := map[int]bool{}
	nodeIn := map[engine.Node]int{}
	for i := range components {
		c := &components[i]
		if ids[c.ID] {
			return t.reject("duplicate component %d", c.ID)
		}
		ids[c.ID] = true
		for _, n := range c.Nodes {
			if prev, dup := nodeIn[n]; dup {
				return t.reject("node %v is in components %d and %d", n, prev, c.ID)
			}
			nodeIn[n] = c.ID
		}
	}
	for i := range islands {
		if !ids[islands[i].Component] {
			return t.reject("island %d has no component", islands[i].Component)
		}
	}
	comps := make([]store.Component, len(components))
	for i := range components {
		comps[i] = components[i]
		comps[i].Nodes = slices.Clone(components[i].Nodes)
		slices.SortFunc(comps[i].Nodes, compareNode)
	}
	isl := slices.Clone(islands)
	slices.SortFunc(isl, func(a, b store.Island) int { return cmp.Compare(a.Component, b.Component) })
	t.add(key, func(c *ctxState) error {
		c.st.components, c.st.islands = comps, isl
		return nil
	})
	return nil
}

// Classifications implements store.ScoreReader: the snapshot documents' classification columns as the document
// store holds them, over which a SetL1Classification wins.
func (s *Scores) Classifications(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.DocClassification, store.Cursor, error) {
	var out []store.DocClassification
	err := s.w.read(ctx, key, func(st *snapState, docs []store.SnapshotDocumentRecord) error {
		for i := range docs {
			d := &docs[i]
			if c, ok := st.class[d.Doc]; ok {
				out = append(out, c)
				continue
			}
			out = append(out, store.DocClassification{
				Doc: d.Doc, Intent: d.Intent, IntentConfidence: d.IntentConfidence, IntentBasis: d.IntentBasis, Stance: d.Stance,
				LifecycleBase: d.LifecycleBase, LifecycleBaseBasis: d.LifecycleBaseBasis,
			})
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	slices.SortFunc(out, func(a, b store.DocClassification) int { return a.Doc.Compare(b.Doc) })
	return pageOf(out, page)
}

// DocScores implements store.ScoreReader.
func (s *Scores) DocScores(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
	var out []store.DocScoreRecord
	err := s.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		for _, d := range slices.SortedFunc(maps.Keys(st.scores), core.DocUID.Compare) {
			out = append(out, st.scores[d])
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	slices.SortFunc(out, func(a, b store.DocScoreRecord) int { return a.Doc.Compare(b.Doc) })
	return pageOf(out, page)
}

// TopicClusters implements store.ScoreReader.
func (s *Scores) TopicClusters(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.TopicCluster, store.Cursor, error) {
	var out []store.TopicCluster
	err := s.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		out = slices.Clone(st.clusters)
		for i := range out {
			out[i].Members = slices.Clone(out[i].Members)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return pageOf(out, page)
}

// Components implements store.ScoreReader.
func (s *Scores) Components(ctx context.Context, key store.SnapshotKey, component int, page store.Page) ([]engine.Node, store.Cursor, error) {
	var out []engine.Node
	err := s.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		for i := range st.components {
			if st.components[i].ID == component {
				out = slices.Clone(st.components[i].Nodes)
			}
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return pageOf(out, page)
}

// Islands implements store.ScoreReader.
func (s *Scores) Islands(ctx context.Context, key store.SnapshotKey, page store.Page) ([]store.Island, store.Cursor, error) {
	var out []store.Island
	err := s.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		out = slices.Clone(st.islands)
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return pageOf(out, page)
}

// RunMeta implements store.ScoreReader.
func (s *Scores) RunMeta(ctx context.Context, key store.SnapshotKey) (store.RunMeta, error) {
	var m store.RunMeta
	err := s.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		if st.meta == nil {
			return fmt.Errorf("%w: no L2 pass has begun on snapshot %s", store.ErrNotFound, key.ViewID())
		}
		m = *st.meta
		return nil
	})
	return m, err
}

// LifecycleL2 returns what SetLifecycleL2 wrote for doc (ok false after BeginL2 or when never written). The real
// readers carry these snapshot_documents columns on the document records; the harness exposes them directly.
func (s *Scores) LifecycleL2(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.LifecycleL2, bool, error) {
	var r store.LifecycleL2
	var ok bool
	err := s.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		r, ok = st.lifecycle[doc]
		return nil
	})
	return r, ok, err
}

// AuthorityLabelOf returns what SetAuthorityLabels wrote for doc (ok false after BeginL2 or when never written).
func (s *Scores) AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error) {
	var r store.AuthorityLabel
	var ok bool
	err := s.w.read(ctx, key, func(st *snapState, _ []store.SnapshotDocumentRecord) error {
		r, ok = st.labels[doc]
		return nil
	})
	return r, ok, err
}
