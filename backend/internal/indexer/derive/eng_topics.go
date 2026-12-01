package derive

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/families"
	"plumb.app/backend/internal/engines/topics"
	"plumb.app/backend/internal/store"
)

func init() { Register(topicsEngine{}) }

// topicsEngine is the L2 topic-cluster engine (APP_DESIGN §10.7, engines/topics): it unites the duplicate,
// version-family and same-topic DUPLICATES edges into clusters, ranks each cluster by authority, decides the Source of
// truth and the Contested state, infers structural supersession candidates and writes the authority labels. It reads
// doc_scores.authority (the authority engine) and lifecycle_final (the judged engine), and always derives the whole
// snapshot (a cluster is global). M5's subsystem_topic clusters arrive through topics.Input.Groups.
type topicsEngine struct{}

// finalLifecycleReader is what a score store offers when it can read back snapshot_documents.lifecycle_final (the
// test fakes do; the ScoreReader of the SQLite store does not yet, see decisions/m4-27-engine-topics.md).
type finalLifecycleReader interface {
	LifecycleL2(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.LifecycleL2, bool, error)
}

// Spec implements Engine.
func (topicsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "topics", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.last_changed_commit_id", "snapshot_documents.intent", "snapshot_documents.stance",
			"snapshot_documents.lifecycle_base", "snapshot_documents.lifecycle_final",
			"documents.created_time", "commits.oid", "commits.committer_time",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.rule_id", "evidence.detail",
			"doc_scores.authority", "ledger.doc_overrides",
			"subsystems.key", "entity_members.member_id", "entity_members.weight",
		},
		SharedReads: []engine.RuleID{dups.EdgeExact, dups.EdgeNear, families.RuleVersion, families.RuleSameTopic},
		Writes: []engine.Column{
			"topic_clusters.cluster_key", "topic_clusters.kind", "topic_clusters.label", "topic_clusters.canonical_doc_id",
			"topic_clusters.authority_gap", "topic_clusters.is_contested", "topic_clusters.explanation",
			"topic_cluster_members.doc_id", "topic_cluster_members.similarity", "topic_cluster_members.role",
			"doc_scores.authority_rank", "doc_scores.topic_cluster_id",
			"snapshot_documents.authority_label", "snapshot_documents.authority_contested",
			engine.CandidatesColumn(topics.RuleCompeting),
		},
		Rules: []engine.RuleID{topics.RuleCompeting},
	}
}

// Run implements Engine.
func (topicsEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: topics is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Index == nil || env.Documents == nil || env.Graph == nil || env.Scores == nil || env.Candidates == nil {
		return fmt.Errorf("%w: topics needs the Index, Documents, Graph, Scores and Candidates", ErrInput)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("topics: documents: %w", err)
	}
	scores, err := pageAll(func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return env.Scores.DocScores(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("topics: doc scores: %w", err)
	}
	links, err := topicLinks(ctx, env)
	if err != nil {
		return err
	}
	authorityOf := make(map[core.DocUID]int, len(scores))
	for i := range scores {
		authorityOf[scores[i].Doc] = scores[i].Authority
	}
	pins, _ := ledgerOverrides(env.L2.Ledger)
	linked := map[string]bool{}
	for i := range links {
		linked[links[i].A], linked[links[i].B] = true, true
	}
	finals, _ := env.Scores.(finalLifecycleReader)

	docs := make([]topics.Doc, 0, len(snap))
	for i := range snap {
		d := &snap[i]
		uid := d.Doc.String()
		td := topics.Doc{
			UID: uid, Path: d.Path.String(), ContentOID: d.Content.String(), Authority: authorityOf[d.Doc],
			Intent: d.Intent, Stance: d.Stance, LifecycleFinal: d.LifecycleBase, Pin: pins[uid].AuthorityPin,
		}
		if _, ok := authorityOf[d.Doc]; !ok {
			td.Authority = store.DefaultAuthority
		}
		if finals != nil {
			l, ok, err := finals.LifecycleL2(ctx, env.Key, d.Doc)
			if err != nil {
				return fmt.Errorf("topics: lifecycle of %s: %w", d.Path, err)
			}
			if ok {
				td.LifecycleFinal = string(l.Final)
			}
		}
		if linked[uid] {
			if err := fillTimes(ctx, env, d, &td); err != nil {
				return err
			}
		}
		docs = append(docs, td)
	}

	feed, err := readSubsystemFeed(ctx, env)
	if err != nil {
		return err
	}
	res, err := topics.Build(&topics.Input{Docs: docs, Links: links, Groups: feed.topicGroups(docs)})
	if err != nil {
		return err
	}
	cands, err := topics.Candidates(&res, docs)
	if err != nil {
		return err
	}
	return writeTopics(ctx, env, &res, cands)
}

// topicLinks reads the four edge rules as undirected cluster links. A near-duplicate edge whose class is only
// "substantial" overlap is not a near duplicate and is skipped.
func topicLinks(ctx context.Context, env *Env) ([]topics.Link, error) {
	var out []topics.Link
	for _, rule := range []engine.RuleID{dups.EdgeExact, dups.EdgeNear, families.RuleVersion, families.RuleSameTopic} {
		edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
			return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{rule.String()}, Types: []engine.EdgeType{engine.EdgeDuplicates}}, p)
		})
		if err != nil {
			return nil, fmt.Errorf("topics: %s edges: %w", rule, err)
		}
		for i := range edges {
			e := &edges[i].Edge
			if e.Src.Kind != engine.NodeDoc || e.Dst.Kind != engine.NodeDoc {
				continue
			}
			l := topics.Link{A: e.Src.ID, B: e.Dst.ID}
			switch rule {
			case dups.EdgeExact:
				one := 1.0
				l.Kind, l.Similarity = topics.KindExactDuplicate, &one
			case dups.EdgeNear:
				if e.Evidence == nil {
					continue
				}
				d, err := dups.ParseDetail(e.Evidence.Detail)
				if err != nil {
					return nil, fmt.Errorf("topics: %w", err)
				}
				if d.Class != dups.ClassNear {
					continue
				}
				l.Kind, l.Similarity = topics.KindNearDuplicate, &d.Jaccard
			case families.RuleVersion:
				l.Kind = topics.KindVersionFamily
			default:
				l.Kind = topics.KindSameTopic
				if e.Evidence != nil {
					d, err := families.ParseDetail(e.Evidence.Detail)
					if err != nil {
						return nil, fmt.Errorf("topics: %w", err)
					}
					s := math.Min(d.RefJaccard, d.HeadingCosine)
					l.Similarity = &s
				}
			}
			out = append(out, l)
		}
	}
	return out, nil
}

// fillTimes sets when a document was created and last changed (Unix ms; 0 when the index does not know).
func fillTimes(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord, td *topics.Doc) error {
	doc, err := env.Documents.Document(ctx, d.Doc)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return fmt.Errorf("topics: document %s: %w", d.Path, err)
	case !doc.Created.IsZero():
		td.CreatedMs = doc.Created.UnixMilli()
	}
	last, err := lastChange(ctx, env, d.LastChanged)
	if err != nil {
		return err
	}
	if last != nil {
		td.LastChangedMs = last.Commit.CommittedAt.UnixMilli()
	}
	return nil
}

func writeTopics(ctx context.Context, env *Env, res *topics.Result, cands []engine.Candidate) error {
	uid := func(s string) (core.DocUID, error) {
		u, err := core.ParseDocUID(s)
		if err != nil {
			return u, fmt.Errorf("topics: document id %q: %w", s, err)
		}
		return u, nil
	}
	clusters := make([]store.TopicCluster, 0, len(res.Clusters))
	for i := range res.Clusters {
		c := &res.Clusters[i]
		sc := store.TopicCluster{
			Key: c.Key, Kind: store.ClusterKind(c.Kind), Label: c.Label, IsContested: c.IsContested, Explanation: c.Explanation,
		}
		gap := c.Gap
		sc.AuthorityGap = &gap
		if c.Canonical != "" {
			u, err := uid(c.Canonical)
			if err != nil {
				return err
			}
			sc.Canonical = u
		}
		for _, m := range c.Members {
			u, err := uid(m.Doc)
			if err != nil {
				return err
			}
			sc.Members = append(sc.Members, store.ClusterMember{Doc: u, Similarity: m.Similarity, Role: store.ClusterRole(m.Role)})
		}
		clusters = append(clusters, sc)
	}
	ranks := make([]store.DocRank, 0, len(res.Ranks))
	for _, r := range res.Ranks {
		u, err := uid(r.Doc)
		if err != nil {
			return err
		}
		n := r.Rank
		ranks = append(ranks, store.DocRank{Doc: u, AuthorityRank: &n, TopicCluster: r.Cluster})
	}
	labels := make([]store.AuthorityLabel, 0, len(res.Labels))
	for _, l := range res.Labels {
		u, err := uid(l.Doc)
		if err != nil {
			return err
		}
		labels = append(labels, store.AuthorityLabel{Doc: u, Label: store.AuthorityLabelKind(l.Label), Contested: l.Contested})
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error {
		if err := tx.ReplaceTopicClusters(env.Key, clusters); err != nil {
			return err
		}
		if err := tx.SetRanks(env.Key, slices.Values(ranks)); err != nil {
			return err
		}
		return tx.SetAuthorityLabels(env.Key, slices.Values(labels))
	}); err != nil {
		return fmt.Errorf("topics: write: %w", err)
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("topics: emit: %w", err)
		}
	}
	return nil
}

// topicGroups returns one group per (subsystem, intent family): the member documents of the subsystem whose intents
// are in that family. A document counts for its primary subsystem only, and documents of an exempt intent (no
// family) are left out.
func (f *subsystemFeed) topicGroups(docs []topics.Doc) []topics.Group {
	primary := f.primary()
	type key struct{ subsystem, family string }
	by := map[key][]string{}
	for i := range docs {
		d := &docs[i]
		sub, ok := primary[d.UID]
		fam := families.IntentFamily(d.Intent)
		if !ok || fam == "" {
			continue
		}
		k := key{sub, fam}
		by[k] = append(by[k], d.UID)
	}
	var out []topics.Group
	for _, k := range slices.SortedFunc(maps.Keys(by), func(a, b key) int {
		return cmp.Or(cmp.Compare(a.subsystem, b.subsystem), cmp.Compare(a.family, b.family))
	}) {
		if len(by[k]) >= topics.MinMembers {
			out = append(out, topics.Group{Kind: topics.KindSubsystemTopic, Docs: by[k]})
		}
	}
	return out
}
