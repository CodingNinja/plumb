package annotations_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ann "plumb.app/backend/internal/annotations"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/server"
	"plumb.app/backend/internal/service/annotations"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

type harness struct {
	t    *testing.T
	env  *daemontest.Env
	cat  *kit.Catalogue
	js   store.JudgmentStore
	user gen.Principal
	n    int
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := daemontest.Open(t, "entropy-small/telltale")
	var contribs []kit.Contribution
	for _, f := range annotations.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	js, ok := kit.As[store.JudgmentStore](env.Daemon.Ledger())
	if !ok {
		t.Fatal("the daemon's ledger is not a JudgmentStore")
	}
	user, _ := server.LocalOwner("tester")
	return &harness{t: t, env: env, cat: cat, js: js, user: user}
}

func call[T any](h *harness, p *gen.Principal, method string, params map[string]any) (*T, error) {
	h.t.Helper()
	params["repo_id"] = h.env.Repo.ID().String()
	if method == gen.MethodAnnotationsExport {
		h.n++
		params["_meta"] = map[string]any{"idempotency_key": fmt.Sprintf("k%d", h.n)}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), p, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return nil, err
	}
	return res.(*T), nil
}

func must[T any](h *harness, method string) *T {
	h.t.Helper()
	v, err := call[T](h, &h.user, method, map[string]any{})
	if err != nil {
		h.t.Fatalf("%s: %v", method, err)
	}
	return v
}

// firstDoc is a document of the default snapshot and its path.
func (h *harness) firstDoc() (core.DocUID, string) {
	h.t.Helper()
	rd := h.env.Repo.Readers()
	snaps, _, err := rd.Index.Snapshots(h.t.Context(), store.Page{}.Normalize())
	if err != nil {
		h.t.Fatal(err)
	}
	for i := range snaps {
		if !snaps[i].Default {
			continue
		}
		docs, _, err := rd.Documents.SnapshotDocuments(h.t.Context(), snaps[i].Key, store.Page{Limit: 1}.Normalize())
		if err != nil || len(docs) == 0 {
			h.t.Fatalf("no document: %v", err)
		}
		return docs[0].Doc, docs[0].Path.String()
	}
	h.t.Fatal("no default snapshot")
	return core.DocUID{}, ""
}

func (h *harness) verify(doc core.DocUID, commit string) {
	h.t.Helper()
	err := h.js.UpdateJudgments(h.t.Context(), actor.LocalOwner(), func(tx store.JudgmentTx) error {
		_, err := tx.RecordVerification(h.env.Repo.ID(), &store.VerificationWrite{
			Doc: doc, CommitOID: commit, DocContentOID: strings.Repeat("b", 40),
		})
		return err
	})
	if err != nil {
		h.t.Fatal(err)
	}
}

func head(h *harness) string {
	h.t.Helper()
	b, err := os.ReadFile(filepath.Join(h.env.Root, ".git", "HEAD"))
	if err != nil {
		h.t.Fatal(err)
	}
	ref := strings.TrimSpace(strings.TrimPrefix(string(b), "ref: "))
	if c, err := os.ReadFile(filepath.Join(h.env.Root, ".git", ref)); err == nil {
		return strings.TrimSpace(string(c))
	}
	return strings.Repeat("1", 40)
}

func plumbCode(err error) gen.PlumbCode {
	var rpc *gen.RPCError
	if errors.As(err, &rpc) && rpc.Data != nil {
		return rpc.Data.PlumbCode
	}
	return ""
}

// The §9.5 flow through the ops: status, verify one doc, the preview adds one verifications entry, export refuses
// a stale preview and an agent, writes the file and records the consent; then the ledger wins over the file, and
// judgments whose document is gone are listed as waiting.
func TestAnnotationStatusPreviewAndExport(t *testing.T) {
	h := newHarness(t)
	file := filepath.Join(h.env.Root, ann.Path)

	st := must[gen.AnnotationsStatusResult](h, gen.MethodAnnotationsStatus)
	if st.Counts.Verifications != 0 || st.RepoFile.Exists || st.Shared || len(st.Waiting) != 0 {
		t.Fatalf("fresh status %+v", st)
	}
	if st.RepoFile.Path != ann.Path || !filepath.IsAbs(st.LedgerPath) || st.LedgerBytes <= 0 {
		t.Fatalf("status file %+v ledger %q %d", st.RepoFile, st.LedgerPath, st.LedgerBytes)
	}

	doc, path := h.firstDoc()
	commit := head(h)
	h.verify(doc, commit)
	pv := must[gen.AnnotationsExportPreview](h, gen.MethodAnnotationsExportPreview)
	var added []string
	for _, l := range pv.Lines {
		if l.Op == gen.ExportLineOpAdd && strings.Contains(l.Text, `"verified_against"`) {
			added = append(added, l.Text)
		}
	}
	if len(added) != 1 || !strings.Contains(added[0], doc.String()) || !strings.Contains(added[0], `"doc":"`+path+`"`) {
		t.Fatalf("preview adds %d verification lines, want one for %s at %s: %v", len(added), doc, path, added)
	}
	if pv.Unchanged || pv.CurrentText != "" || pv.ProposedSha256 == "" {
		t.Fatalf("preview %+v", pv)
	}

	// A stale preview and an agent write nothing.
	if _, err := call[gen.AnnotationsExportResult](h, &h.user, gen.MethodAnnotationsExport,
		map[string]any{"proposed_sha256": strings.Repeat("0", 64)}); plumbCode(err) != gen.PlumbCodeConflict {
		t.Fatalf("stale sha: %v", err)
	}
	agent := gen.Principal{Kind: gen.PrincipalKindAgent, OrgID: h.user.OrgID, SubjectID: "agent:claude"}
	if _, err := call[gen.AnnotationsExportResult](h, &agent, gen.MethodAnnotationsExport,
		map[string]any{"proposed_sha256": pv.ProposedSha256}); !errors.Is(err, dispatch.ErrForbidden) && plumbCode(err) != gen.PlumbCodeForbidden {
		t.Fatalf("agent export: %v", err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file exists before the export: %v", err)
	}

	res, err := call[gen.AnnotationsExportResult](h, &h.user, gen.MethodAnnotationsExport,
		map[string]any{"proposed_sha256": pv.ProposedSha256})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != pv.ProposedText || res.Bytes != int64(len(got)) || res.Path != ann.Path {
		t.Fatalf("written %d bytes (%v), result %+v: not the preview", len(got), err, res)
	}
	st = must[gen.AnnotationsStatusResult](h, gen.MethodAnnotationsStatus)
	if !st.Shared || !st.RepoFile.Exists || !st.RepoFile.InUse || st.RepoFile.Entries != 1 ||
		st.RepoFile.OverriddenByLedger != 0 || st.Counts.Verifications != 1 {
		t.Fatalf("status after export %+v", st)
	}
	if pv := must[gen.AnnotationsExportPreview](h, gen.MethodAnnotationsExportPreview); !pv.Unchanged {
		t.Fatalf("preview after export is not unchanged: %+v", pv.Lines)
	}

	// A newer verification in the ledger differs from the file's: the ledger wins, the file entry is overridden.
	h.verify(doc, strings.Repeat("2", 40))
	st = must[gen.AnnotationsStatusResult](h, gen.MethodAnnotationsStatus)
	if st.RepoFile.OverriddenByLedger != 1 {
		t.Fatalf("overridden %d, want 1", st.RepoFile.OverriddenByLedger)
	}

	// Judgments on a document the index does not hold are listed as waiting, never dropped.
	gone, err := core.ParseDocUID("d_" + strings.Repeat("z", 20))
	if err != nil {
		t.Fatal(err)
	}
	err = h.js.UpdateJudgments(t.Context(), actor.LocalOwner(), func(tx store.JudgmentTx) error {
		_, err := tx.OverrideDoc(h.env.Repo.ID(), gone, &store.DocOverride{Lifecycle: "archived"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	st = must[gen.AnnotationsStatusResult](h, gen.MethodAnnotationsStatus)
	if len(st.Waiting) != 1 || st.Waiting[0].Count != 1 || st.Waiting[0].DocPath != gone.String() ||
		len(st.Waiting[0].Kinds) != 1 || st.Waiting[0].Kinds[0] != "doc_overrides" {
		t.Fatalf("waiting %+v", st.Waiting)
	}
}

// A judgment that lives only in the shared file (a teammate's, pulled in) survives an export from this Mac.
func TestAnnotationExportKeepsFileOnlyJudgments(t *testing.T) {
	h := newHarness(t)
	doc, _ := h.firstDoc()
	h.verify(doc, head(h))

	mate := "d_" + strings.Repeat("q", 20)
	f := &ann.File{Version: ann.Version, GeneratedBy: "teammate", DocOverrides: []ann.DocOverride{{
		Doc: "docs/theirs.md", DocUID: mate, Lifecycle: "archived", At: ann.FormatAt(1700000000),
	}}}
	data, err := ann.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := ann.WriteFile(h.env.Root, data); err != nil {
		t.Fatal(err)
	}

	pv := must[gen.AnnotationsExportPreview](h, gen.MethodAnnotationsExportPreview)
	if !strings.Contains(pv.ProposedText, mate) || !strings.Contains(pv.ProposedText, `"doc":"docs/theirs.md"`) {
		t.Fatalf("the teammate's entry (and its label) is dropped:\n%s", pv.ProposedText)
	}
	if !strings.Contains(pv.ProposedText, doc.String()) {
		t.Fatalf("the ledger's own entry is missing:\n%s", pv.ProposedText)
	}
	if _, err := call[gen.AnnotationsExportResult](h, &h.user, gen.MethodAnnotationsExport,
		map[string]any{"proposed_sha256": pv.ProposedSha256}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(h.env.Root, ann.Path))
	if err != nil || !strings.Contains(string(got), mate) {
		t.Fatalf("written file lost the teammate's entry (%v):\n%s", err, got)
	}
}
