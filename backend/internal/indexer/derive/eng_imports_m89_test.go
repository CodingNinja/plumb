package derive_test

import (
	"context"
	"slices"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/imports"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)


func importEdges(t *testing.T, h *derivetest.Harness) []string {
	t.Helper()
	recs, _, err := h.Graph.Edges(t.Context(), h.Key, store.EdgeFilter{Rules: []string{imports.Rule.String()}}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Edges")
	var out []string
	for i := range recs {
		e := &recs[i].Edge
		out = append(out, e.Src.ID+" -> "+string(e.Dst.Kind)+":"+e.Dst.ID)
	}
	return out
}

// bytesOnly is an Extractor that serves file bytes by path and no adapter output.
type bytesOnly map[string][]byte

func (b bytesOnly) Output(context.Context, core.ContentOID, core.RepoPath) (adapter.Output, repo.Availability, error) {
	return adapter.Output{}, repo.BlobUnavailable, nil
}

func (b bytesOnly) Bytes(_ context.Context, _ core.ContentOID, p core.RepoPath) ([]byte, repo.Availability, error) {
	if v, ok := b[p.String()]; ok {
		return v, repo.Present, nil
	}
	return nil, repo.BlobUnavailable, nil
}

func TestM89ImportsEngineWritesCodeEdges(t *testing.T) {
	e := engineNamed(t, "imports")
	spec := e.Spec()
	if _, err := engine.Validate([]engine.Spec{spec}, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	src := bytesOnly{
		"go.mod":             []byte("module example.com/app\n"),
		"billing/invoice.go": []byte("package billing\n\nimport (\n\t\"fmt\"\n\t\"example.com/app/accounts\"\n\t\"github.com/lib/pq\"\n)\n"),
		"accounts/ledger.go": []byte("package accounts\n"),
		"web/app.ts":         []byte("import { x } from './lib'\n"),
		"web/lib.ts":         []byte("export const x = 1\n"),
	}
	h := derivetest.New(t, derivetest.Options{})
	var files []store.SnapshotFile
	for i, p := range []string{"go.mod", "billing/invoice.go", "accounts/ledger.go", "web/app.ts", "web/lib.ts"} {
		files = append(files, store.SnapshotFile{Path: repoPath(t, p), Content: contentOID(t, 40+i), Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present})
	}
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(h.Key, slices.Values(files))
	}), "snapshot files")
	full := h.Env(engine.L1)
	full.Extractor = src
	storetest.NoErr(t, e.Run(t.Context(), full), "full run")
	want := []string{
		"billing/invoice.go -> dependency:github.com/lib/pq",
		"billing/invoice.go -> file:accounts/ledger.go",
		"web/app.ts -> file:web/lib.ts",
	}
	if got := importEdges(t, h); !slices.Equal(got, want) {
		t.Fatalf("full run edges\n got %q\nwant %q", got, want)
	}
	// A dirty run over web/app.ts only replaces its rows: it now imports nothing.
	src["web/app.ts"] = []byte("// nothing\n")
	env := h.Env(engine.L1)
	env.Extractor = src
	env.Dirty = derive.NewDirtySet(nil, []core.RepoPath{repoPath(t, "web/app.ts")})
	storetest.NoErr(t, e.Run(t.Context(), env), "dirty run")
	if got := importEdges(t, h); !slices.Equal(got, want[:2]) {
		t.Fatalf("dirty run edges\n got %q\nwant %q", got, want[:2])
	}
}
