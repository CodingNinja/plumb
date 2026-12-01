package index_test

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
)

// b2-46: BeginL2 must not empty what the previous pass published. People keep seeing the findings, attention items,
// suppression matches and fingerprint aliases (and the topic clusters, components and islands) until the new pass
// replaces them; only the scores of documents the snapshot no longer has are dropped.
func TestBeginL2KeepsThePublishedFindingFamily(t *testing.T) {
	t.Parallel()
	f, db := openScores(t)
	key := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	uids := storetest.ScoreSetup(t, &f, 2)
	fs, err := recindex.NewFindings(db, f.Docs.Index.RepoID.String())
	storetest.NoErr(t, err, "NewFindings")

	rule, err := engine.NewRuleID("integrity.broken_link", 1)
	storetest.NoErr(t, err, "rule")
	rec := store.FindingRecord{
		Fingerprint: "fp-1", Rule: rule, DefaultState: "confirmed", Category: engine.CategoryIntegrity, Severity: engine.High,
		Subject: engine.Subject{Kind: engine.NodeDoc, ID: uids[0].String(), Path: "docs/a.md", Line: 1}, Title: "Broken link",
		Explanation: `{"summary":"s","signals":[],"suggestion":"","fix_prompt_template":""}`, EvidenceHash: "eh", Basis: engine.Observed,
		DetectedAt: storetest.Epoch, Evidence: []engine.Evidence{{Kind: engine.EvidenceLink, Path: "docs/a.md"}},
	}
	storetest.NoErr(t, fs.Update(t.Context(), func(tx store.FindingTx) error {
		if err := tx.ReplaceFindings(key, slices.Values([]store.FindingRecord{rec})); err != nil {
			return err
		}
		if err := tx.ReplaceSuppressionMatches(key, slices.Values([]store.SuppressionMatch{{Fingerprint: "fp-1", SuppressionID: "s1"}})); err != nil {
			return err
		}
		if err := tx.ReplaceFingerprintAliases(key, slices.Values([]store.FingerprintAlias{{Fingerprint: "fp-1", LedgerFingerprint: "old"}})); err != nil {
			return err
		}
		return tx.ReplaceAttentionItems(key, slices.Values([]store.AttentionItem{
			{ItemKey: "finding:fp-1", Kind: "finding", Priority: 3, Severity: engine.High, CreatedAt: storetest.Epoch, Payload: "{}"},
		}))
	}), "publish findings")
	cluster := store.TopicCluster{
		Key: "ab" + "cdefabcdefabcdefabcdefabcdefabcd"[:30], Kind: store.ClusterSameTopic,
		Members: []store.ClusterMember{{Doc: uids[0], Role: store.RoleCanonical}},
	}
	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ScoreTx) error {
		if err := tx.BeginL2(key, storetest.Epoch, "h1"); err != nil {
			return err
		}
		if err := tx.ReplaceTopicClusters(key, []store.TopicCluster{cluster}); err != nil {
			return err
		}
		return tx.ReplaceComponents(key, []store.Component{{ID: 0, Nodes: []engine.Node{{Kind: engine.NodeDoc, ID: uids[0].String()}}}}, []store.Island{{Component: 0, DocCount: 1}})
	}), "first pass")

	storetest.NoErr(t, f.Writer.Update(t.Context(), func(tx store.ScoreTx) error { return tx.BeginL2(key, storetest.Epoch, "h2") }), "second BeginL2")

	got, _, err := fs.Findings(t.Context(), key, store.FindingFilter{}, store.Page{})
	storetest.NoErr(t, err, "Findings")
	if len(got) != 1 || got[0].Fingerprint != "fp-1" || len(got[0].Evidence) != 1 {
		t.Errorf("BeginL2 changed the findings: %+v", got)
	}
	if m, _, _ := fs.SuppressionMatches(t.Context(), key, store.Page{}); len(m) != 1 {
		t.Errorf("BeginL2 dropped the suppression matches: %d", len(m))
	}
	if a, _, _ := fs.Aliases(t.Context(), key, store.Page{}); len(a) != 1 {
		t.Errorf("BeginL2 dropped the fingerprint aliases: %d", len(a))
	}
	if it, _, _ := fs.AttentionItems(t.Context(), key, store.Page{}); len(it) != 1 {
		t.Errorf("BeginL2 dropped the attention items: %d", len(it))
	}
	if c, _, _ := f.Reader.TopicClusters(t.Context(), key, store.Page{}); len(c) != 1 {
		t.Errorf("BeginL2 dropped the topic clusters: %d", len(c))
	}
	if i, _, _ := f.Reader.Islands(t.Context(), key, store.Page{}); len(i) != 1 {
		t.Errorf("BeginL2 dropped the islands: %d", len(i))
	}
}
