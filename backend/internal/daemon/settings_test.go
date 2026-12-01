package daemon_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/actor"
	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/store"
)

func TestSettingsUpdateStoresAppliesAndReindexes(t *testing.T) {
	env := daemontest.OpenPlain(t)
	ctx := t.Context()
	id := env.Repo.ID().String()
	v, err := env.Daemon.Settings(ctx, cs.ScopeRepo, id)
	if err != nil {
		t.Fatal(err)
	}
	out, err := env.Daemon.UpdateSettings(ctx, cs.ScopeRepo, id, []cs.Change{
		{Key: cs.IndexWorktrees, Value: cs.WorktreesNone},
		{Key: cs.FilesSkipFolders, Value: []string{"drafts"}},
	}, v.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Reindex) != 2 || out.JobID == "" {
		t.Fatalf("reindex %v job %q: want both keys and a job", out.Reindex, out.JobID)
	}
	daemontest.WaitIdle(t, env.Repo)
	// The stale revision is refused; the stored value survives a fresh read.
	if _, err := env.Daemon.UpdateSettings(ctx, cs.ScopeRepo, id, []cs.Change{{Key: cs.IndexRecentDays, Value: int64(3)}}, v.Revision); !errors.Is(err, cs.ErrConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	got, err := env.Daemon.Settings(ctx, cs.ScopeRepo, id)
	if err != nil {
		t.Fatal(err)
	}
	m := cs.Map(got.Values)
	if m[cs.IndexWorktrees] != cs.WorktreesNone || !cs.Equal(m[cs.FilesSkipFolders], []string{"drafts"}) {
		t.Fatalf("stored values: %v", m)
	}

	// The service scope lives in <data>/settings.json; a policy file locks a key.
	if _, err := env.Daemon.UpdateSettings(ctx, cs.ScopeService, "", []cs.Change{{Key: cs.ServiceCheckInterval, Value: int64(30)}}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(env.Daemon.DataDir(), "settings.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.Daemon.DataDir(), "policy.json"), []byte(`{"service":{"service.log_level":"warn"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sv, err := env.Daemon.Settings(ctx, cs.ScopeService, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, val := range sv.Values {
		if val.Key == cs.ServiceLogLevel && (!val.Locked || val.Source != cs.SourcePolicy || val.Value != cs.LogWarn) {
			t.Fatalf("policy value: %+v", val)
		}
		if val.Key == cs.ServiceCheckInterval && val.Value != int64(30) {
			t.Fatalf("stored interval: %+v", val)
		}
	}
	if _, err := env.Daemon.UpdateSettings(ctx, cs.ScopeService, "", []cs.Change{{Key: cs.ServiceLogLevel, Value: cs.LogDebug}}, ""); !errors.Is(err, cs.ErrLocked) {
		t.Fatalf("locked key: %v", err)
	}
}

func TestRemoveRepoDeletesItsIndexOnly(t *testing.T) {
	env := daemontest.OpenPlain(t)
	ctx := t.Context()
	id := env.Repo.ID().String()
	dir := filepath.Join(env.Daemon.DataDir(), "Repos", id)
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Daemon.RemoveRepo(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("index directory still there: %v", err)
	}
	if _, err := os.Stat(env.Root); err != nil {
		t.Fatalf("the repository folder was touched: %v", err)
	}
	if _, err := env.Daemon.Repo(ctx, id); err == nil {
		t.Fatal("the repository is still registered")
	}
}

// an-05: removing a repository and adding the same folder again gives it back its id, so the judgments the ledger
// kept re-attach. A verified document is verified again after the re-add, under the same document id.
func TestRemoveThenReAddKeepsJudgments(t *testing.T) {
	env := daemontest.Open(t, "small/telltale")
	ctx := t.Context()
	id := env.Repo.ID()
	recs, _, err := env.Repo.Readers().Documents.Documents(ctx, store.Page{Limit: store.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	var doc store.DocumentRecord
	for i := range recs {
		if !recs[i].Origin.IsZero() {
			doc = recs[i]
			break
		}
	}
	if doc.UID.IsZero() {
		t.Fatalf("no committed document among %d", len(recs))
	}
	judg, ok := env.Daemon.Ledger().(store.JudgmentStore)
	if !ok {
		t.Fatal("the daemon's ledger has no judgment store")
	}
	var verified store.JudgmentID
	if err := judg.UpdateJudgments(ctx, actor.LocalOwner(), func(tx store.JudgmentTx) error {
		verified, err = tx.RecordVerification(id, &store.VerificationWrite{
			Doc: doc.UID, CommitOID: doc.Origin.String(), DocContentOID: strings.Repeat("a", 40), Note: "still true",
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := env.Daemon.RemoveRepo(ctx, id.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Daemon.Repo(ctx, id.String()); err == nil {
		t.Fatal("the repository is still registered after Remove")
	}

	again, _, already, err := env.Daemon.AddRepo(ctx, env.Root)
	if err != nil {
		t.Fatal(err)
	}
	if again != id.String() || already {
		t.Fatalf("re-added as %s (already added %v), want the removed id %s", again, already, id)
	}
	rt, err := env.Daemon.Register(ctx, env.Root) // the running runtime of the re-added repository
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	recs, _, err = rt.Readers().Documents.Documents(ctx, store.Page{Limit: store.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(recs, func(r store.DocumentRecord) bool { return r.UID == doc.UID }) {
		t.Fatalf("the re-indexed repository has no document %s (%s)", doc.UID, doc.OriginPath)
	}
	vs, _, err := judg.Verifications(ctx, rt.ID(), doc.UID, store.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].ID != verified || vs[0].Note != "still true" {
		t.Fatalf("verifications after the re-add = %+v, want the one recorded before the remove (%s)", vs, verified)
	}
}
