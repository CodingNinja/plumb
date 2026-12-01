package shell

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

func countOps(lines []gen.ExportLine, op gen.ExportLineOp, contains string) int {
	n := 0
	for _, l := range lines {
		if l.Op == op && strings.Contains(l.Text, contains) {
			n++
		}
	}
	return n
}

// The first repository's shared file predates its verifications: the preview adds them, export refuses a stale
// preview, and after export the preview is unchanged; revoking a rule shows up as a removed line.
func TestAnnotationsPreviewExportRevoke(t *testing.T) {
	r := newRig(t, &host.Config{})
	repo := r.w.Repos[0].ID

	var st gen.AnnotationsStatusResult
	r.must(gen.MethodAnnotationsStatus, map[string]any{"repo_id": repo}, &st)
	if !st.RepoFile.Exists || !st.Shared || st.RepoFile.Path != ".plumb/annotations.json" || len(st.Waiting) != 1 {
		t.Fatalf("status: %+v", st)
	}
	if st.Counts.Verifications == 0 || st.Counts.Suppressions != 3 || st.Counts.Refutations != 1 {
		t.Fatalf("counts: %+v (want verifications, 3 rules, 1 refutation)", st.Counts)
	}

	var pv gen.AnnotationsExportPreview
	r.must(gen.MethodAnnotationsExportPreview, map[string]any{"repo_id": repo}, &pv)
	if pv.Unchanged || pv.CurrentText == "" || countOps(pv.Lines, gen.ExportLineOpAdd, "") != int(st.Counts.Verifications) ||
		countOps(pv.Lines, gen.ExportLineOpRemove, "") != 0 {
		t.Fatalf("preview: unchanged %v, %d added, %d removed; want %d added lines of verifications", pv.Unchanged,
			countOps(pv.Lines, gen.ExportLineOpAdd, ""), countOps(pv.Lines, gen.ExportLineOpRemove, ""), st.Counts.Verifications)
	}
	if countOps(pv.Lines, gen.ExportLineOpAdd, `"commit"`) == 0 || !strings.Contains(pv.ProposedText, `"verifications": [`) {
		t.Fatalf("preview adds no verification:\n%s", pv.ProposedText)
	}

	err := r.call(gen.MethodAnnotationsExport, map[string]any{"repo_id": repo, "proposed_sha256": strings.Repeat("0", 64), "_meta": r.writeMeta()}, &gen.AnnotationsExportResult{})
	if code(err) != gen.PlumbCodeConflict {
		t.Fatalf("stale preview: %v, want conflict", err)
	}
	var out gen.AnnotationsExportResult
	r.must(gen.MethodAnnotationsExport, map[string]any{"repo_id": repo, "proposed_sha256": pv.ProposedSha256, "_meta": r.writeMeta()}, &out)
	if out.Bytes != int64(len(pv.ProposedText)) {
		t.Fatalf("export: %+v", out)
	}
	r.must(gen.MethodAnnotationsExportPreview, map[string]any{"repo_id": repo}, &pv)
	if !pv.Unchanged || countOps(pv.Lines, gen.ExportLineOpSame, "") != len(pv.Lines) {
		t.Fatal("preview after export is not unchanged")
	}

	var list gen.AnnotationsListResult
	r.must(gen.MethodAnnotationsList, map[string]any{"repo_id": repo}, &list)
	if len(list.Rules) != 3 || len(list.Refutations) != 1 {
		t.Fatalf("list: %+v", list)
	}
	gone := list.Rules[0]
	r.must(gen.MethodAnnotationsRevoke, map[string]any{"repo_id": repo, "kind": "rule", "id": gone.ID, "_meta": r.writeMeta()}, &gen.AnnotationsRevokeResult{})
	err = r.call(gen.MethodAnnotationsRevoke, map[string]any{"repo_id": repo, "kind": "rule", "id": gone.ID, "_meta": r.writeMeta()}, &gen.AnnotationsRevokeResult{})
	if code(err) != gen.PlumbCodeNotFound {
		t.Fatalf("revoking twice: %v, want not_found", err)
	}
	r.must(gen.MethodAnnotationsExportPreview, map[string]any{"repo_id": repo}, &pv)
	if pv.Unchanged || countOps(pv.Lines, gen.ExportLineOpRemove, gone.PathGlob) != 1 {
		t.Fatalf("revoked rule %s is not a removed line", gone.PathGlob)
	}

	// A repository never exported has no file: the preview adds every line.
	if len(r.w.Repos) > 1 {
		other := r.w.Repos[1].ID
		r.must(gen.MethodAnnotationsExportPreview, map[string]any{"repo_id": other}, &pv)
		if pv.CurrentText != "" || countOps(pv.Lines, gen.ExportLineOpAdd, "") != len(pv.Lines) {
			t.Fatal("a repository without a file: the preview should add every line")
		}
	}
}

// Exporting the ledger and importing the same file changes nothing; another file reports a conflict, a waiting
// judgment and a repository that is not added; paths must be absolute and an existing file needs overwrite.
func TestLedgerExportImport(t *testing.T) {
	r := newRig(t, &host.Config{})
	const file = "/Users/you/Desktop/plumb-ledger.jsonl"
	var ex gen.LedgerExportResult
	r.must(gen.MethodLedgerExport, map[string]any{"path": file, "_meta": r.writeMeta()}, &ex)
	if ex.Rows == 0 || ex.Repos == 0 || ex.Path != file {
		t.Fatalf("export: %+v", ex)
	}
	if err := r.call(gen.MethodLedgerExport, map[string]any{"path": file, "_meta": r.writeMeta()}, &ex); code(err) != gen.PlumbCodeConflict {
		t.Fatalf("existing file: %v, want conflict", err)
	}
	r.must(gen.MethodLedgerExport, map[string]any{"path": file, "overwrite": true, "_meta": r.writeMeta()}, &ex)

	var im gen.LedgerImportResult
	r.must(gen.MethodLedgerImport, map[string]any{"path": file, "_meta": r.writeMeta()}, &im)
	if im.Imported != 0 || im.Unchanged != ex.Rows || len(im.Conflicts) != 0 {
		t.Fatalf("re-import: %+v", im)
	}
	r.must(gen.MethodLedgerImport, map[string]any{"path": "/Users/you/old-mac.jsonl", "dry_run": true, "_meta": r.writeMeta()}, &im)
	if im.Imported == 0 || len(im.Conflicts) != 1 || im.Conflicts[0].Kept != gen.LedgerConflictKeptExisting || im.Waiting != 1 || len(im.UnmatchedRepos) != 1 {
		t.Fatalf("import from another Mac: %+v", im)
	}
	if err := r.call(gen.MethodLedgerImport, map[string]any{"path": "ledger.jsonl", "_meta": r.writeMeta()}, &im); code(err) != gen.PlumbCodeInvalidParams {
		t.Fatalf("relative path: %v, want invalid_params", err)
	}
}
