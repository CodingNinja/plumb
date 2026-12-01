package knowledge_test

import (
	"os"
	"path/filepath"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// TestGetContextEndToEnd is the m89-05 owed proof: get_context over the indexed telltale fixture, which has
// subsystems (a small scratch repository has none and only reaches the not-found answer), gives a capsule that fits
// the budget, names its subsystem, repeats exactly and leaves the copy unchanged. It also checks the plain-words
// not-found answer for a folder that is no subsystem.
func TestGetContextEndToEnd(t *testing.T) {
	h := newHarness(t)
	root := h.env.Root
	before := treeHash(t, root)

	// The telltale fixture's subsystems (Sources/EngineTrim, Sources/BLE, ...): ask by a folder, then by a file in it.
	asks := []string{"Sources/EngineTrim", "Sources/BLE", "Sources/Config", "Sources/CanDecoder", "Sources/HelmUI"}
	if entries, err := os.ReadDir(filepath.Join(root, "Sources/EngineTrim")); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				asks = append([]string{"Sources/EngineTrim/" + e.Name()}, asks...)
				break
			}
		}
	}
	var got *gen.KnowledgeContextResult
	var budget int64 = 1500
	for _, a := range asks {
		var cx gen.KnowledgeContextResult
		err := h.call(gen.MethodKnowledgeGetContext, map[string]any{"repo_path": root, "paths": []string{a}, "budget_tokens": budget}, &cx)
		if err == nil {
			got = &cx
			break
		}
		t.Logf("get_context %s: %v", a, err)
		if plumbCode(err) != gen.PlumbCodeNotFound {
			t.Fatalf("%s: %v", a, err)
		}
	}
	if got == nil {
		if f, ok := any(h.env.Repo).(interface{ IndexFile() *files.IndexFile }); ok {
			if rd, err := query.OpenCapsuleReaders(f.IndexFile().DB(), h.env.Repo.ID()); err == nil {
				if tg, err := knowledge.Resolve(t.Context(), h.env.Daemon, root); err == nil {
					subs, _, _ := rd.Subsystems.Subsystems(t.Context(), tg.Snapshot.Key, store.Page{Limit: 100})
					t.Logf("the question resolves to snapshot %+v: %d subsystems", tg.Snapshot.Key, len(subs))
				}
				snap, _ := kit.ResolveScope(t.Context(), h.env.Repo, gen.Scope{RepoID: h.env.Repo.ID().String(), Kind: gen.ScopeKindDefault})
				subs, _, err := rd.Subsystems.Subsystems(t.Context(), snap.Key, store.Page{Limit: 100})
				t.Logf("subsystems of the default snapshot %+v: %d (%v)", snap.Key, len(subs), err)
				for _, s := range subs {
					t.Logf("  %s roots %v", s.Key, s.RootPaths)
				}
			}
		}
		t.Fatalf("none of %d source files of the fixture is in a subsystem; get_context is not proven", len(asks))
	}
	if got.CapsuleHash == "" || !strings.Contains(got.CapsuleID, "@") || got.Subsystem == "" || got.Content == "" || got.Format != gen.KnowledgeCapsuleFormatMarkdown {
		t.Fatalf("get_context = %+v", got)
	}
	if got.TokenEstimate <= 0 || got.TokenEstimate > budget {
		t.Errorf("token_estimate %d is not within the budget %d", got.TokenEstimate, budget)
	}
	// The same question again gives the same capsule; asking by the subsystem's name finds it too.
	var again gen.KnowledgeContextResult
	if err := h.call(gen.MethodKnowledgeGetContext, map[string]any{"repo_path": root, "subsystem": got.Subsystem, "budget_tokens": budget}, &again); err != nil {
		t.Fatalf("by subsystem %q: %v", got.Subsystem, err)
	}
	if again.CapsuleHash != got.CapsuleHash || again.Subsystem != got.Subsystem {
		t.Errorf("by name: %q/%q, by path: %q/%q", again.Subsystem, again.CapsuleHash, got.Subsystem, got.CapsuleHash)
	}
	// A tighter budget still fits.
	var tight gen.KnowledgeContextResult
	if err := h.call(gen.MethodKnowledgeGetContext, map[string]any{"repo_path": root, "subsystem": got.Subsystem, "budget_tokens": 400}, &tight); err != nil {
		t.Fatal(err)
	}
	if tight.TokenEstimate > 400 {
		t.Errorf("token_estimate %d over the budget 400", tight.TokenEstimate)
	}
	var none gen.KnowledgeContextResult
	if err := h.call(gen.MethodKnowledgeGetContext, map[string]any{"repo_path": root, "topic": "zzz-no-such-thing"}, &none); plumbCode(err) != gen.PlumbCodeNotFound {
		t.Errorf("unknown topic: %v", err)
	}
	if treeHash(t, root) != before {
		t.Fatal("the copy changed while get_context ran")
	}
}
