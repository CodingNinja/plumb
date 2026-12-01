package derive_test

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func validityEngine(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "validity" {
			return e
		}
	}
	t.Fatal("the validity engine is not registered")
	return nil
}

func TestValiditySpecValidates(t *testing.T) {
	spec := validityEngine(t).Spec()
	specs := []engine.Spec{
		spec, refsEngine(t).Spec(), freshnessEngine(t).Spec(), namedEngine(t, "decay").Spec(), namedEngine(t, "subsystems").Spec(),
		writerOf("intent", engine.L1, "snapshot_documents.intent", "snapshot_documents.lifecycle_base"),
	}
	order, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	names := make([]string, 0, len(order))
	for _, s := range order {
		names = append(names, s.Name)
	}
	if slices.Index(names, "validity") > slices.Index(names, "freshness") || slices.Index(names, "refs") > slices.Index(names, "validity") {
		t.Errorf("run order %v: validity runs after refs and before freshness", names)
	}
	if spec.Layer != engine.L2 || len(spec.Rules) != 0 {
		t.Errorf("spec = %+v", spec)
	}
}

// runValidity begins the L2 pass and runs the engine; it returns the doc_scores rows by uid.
func runValidity(t *testing.T, h *derivetest.Harness) map[core.DocUID]store.DocScoreRecord {
	t.Helper()
	storetest.NoErr(t, h.Scores.Update(t.Context(), func(tx store.ScoreTx) error { return tx.BeginL2(h.Key, h.AsOf, h.Ledger.Hash()) }), "BeginL2")
	spec := validityEngine(t).Spec()
	storetest.NoErr(t, validityEngine(t).Run(t.Context(), h.EnvFor(&spec)), "Run")
	rows, _, err := h.Scores.DocScores(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "DocScores")
	out := map[core.DocUID]store.DocScoreRecord{}
	for i := range rows {
		out[rows[i].Doc] = rows[i]
	}
	return out
}

type validityPart struct {
	Rule         string `json:"rule"`
	State        string `json:"state"`
	Reason       string `json:"reason"`
	Verification struct {
		ID string `json:"id"`
	} `json:"verification"`
	Mismatches []struct {
		Ordinal int    `json:"ordinal"`
		Kind    string `json:"kind"`
		Detail  string `json:"detail"`
	} `json:"mismatches"`
	Missing []struct {
		Label  string `json:"label"`
		Source string `json:"source"`
	} `json:"missing"`
	Unchecked []struct {
		Ordinal int `json:"ordinal"`
	} `json:"unchecked"`
	NotBuilt []struct {
		Kind  string `json:"kind"`
		Label string `json:"label"`
	} `json:"not_built"`
}

func partOf(t *testing.T, r *store.DocScoreRecord) validityPart {
	t.Helper()
	var m struct {
		Validity validityPart `json:"validity"`
	}
	storetest.NoErr(t, json.Unmarshal([]byte(r.Explanation), &m), "explanation")
	return m.Validity
}

func (p *validityPart) mismatchOrdinals() []int {
	var o []int
	for _, m := range p.Mismatches {
		o = append(o, m.Ordinal)
	}
	return o
}

func TestValidityEngineOnTheFreshnessFixture(t *testing.T) {
	f := newFreshnessFixture(t)
	scores := runValidity(t, f.h)

	// SETUP.md: v1 applies (v2 is newer but its commit is not an ancestor of the tip). a.go changed since the
	// lockfile (ordinal 0), b.go (structural) is unchanged, the fact moved 18 -> 22 (2), and the literal records no
	// file to look in (3).
	setup := scores[f.setup.UID]
	p := partOf(t, &setup)
	if setup.Validity != store.ValidityDrifted || p.Verification.ID != "v1" || !slices.Equal(p.mismatchOrdinals(), []int{0, 2}) ||
		len(p.Unchecked) != 1 || p.Unchecked[0].Ordinal != 3 || p.Rule != "validity@2" {
		t.Errorf("SETUP: %s %+v", setup.Validity, p)
	}
	if got := p.Mismatches[1].Detail; got != `was "18", now "22"` {
		t.Errorf("fact detail = %q", got)
	}

	// arch.md has no verification, but two of its path and symbol mentions name things history deleted (a missing .md
	// link is a broken link, not a missing dependency). The other two never existed: not built yet, listed apart and
	// never counted against it.
	arch := scores[f.arch.UID]
	p = partOf(t, &arch)
	if arch.Validity != store.ValidityEvidenceBroken || p.Reason != "2 missing direct references" || len(p.Missing) != 2 {
		t.Errorf("arch: %s %+v", arch.Validity, p)
	}
	var missing, notBuilt []string
	for _, m := range p.Missing {
		missing = append(missing, m.Label)
	}
	for _, m := range p.NotBuilt {
		notBuilt = append(notBuilt, m.Kind+":"+m.Label)
	}
	if want := []string{"src/gone.go", "parse_v1"}; !slices.Equal(missing, want) {
		t.Errorf("arch missing = %v, want %v", missing, want)
	}
	if want := []string{"file:src/planned.go", "symbol:plan_v2"}; !slices.Equal(notBuilt, want) {
		t.Errorf("arch not_built = %v, want %v", notBuilt, want)
	}

	// NOTES.md has only an agent's attested verification: it changes nothing.
	notes := scores[f.notes.UID]
	if notes.Validity != store.ValidityUnknown || partOf(t, &notes).Reason != "no human verification applies" {
		t.Errorf("NOTES: %s %s", notes.Validity, notes.Explanation)
	}
	if empty := scores[f.empty.UID]; empty.Validity != store.ValidityUnknown {
		t.Errorf("empty: %s", empty.Validity)
	}
}

// validityFixture is a repository at commit 2 whose documents each carry one verification whose lockfile exercises one
// outcome.
type validityFixture struct {
	h    *derivetest.Harness
	docs map[string]derivetest.SeededDoc
}

func newValidityFixture(t *testing.T) *validityFixture {
	t.Helper()
	uid := func(path string) string {
		return core.CommittedDocUID(storetest.IdxOID(t, 1).String(), repoPath(t, path)).String()
	}
	asOf := storetest.Epoch.Add(30 * 24 * time.Hour)
	a, sym, plain, lit, other := contentOID(t, 11), contentOID(t, 12), contentOID(t, 13), contentOID(t, 14), contentOID(t, 15)
	paths := []string{"ok.md", "sym.md", "lit.md", "gone.md", "structural.md", "unknown.md", "kinds.md", "claim.md"}
	var vs []ledgerview.Verification
	for i, p := range paths {
		vs = append(vs, ledgerview.Verification{
			ID: "v-" + p, DocID: uid(p), VerifiedCommitOID: storetest.IdxOID(t, 1).String(), DocContentOID: a.String(),
			Method: "human_review", Basis: "judged", ActorKind: ledgerview.Human, ActorID: "me", At: int64(1000 + i),
		})
	}
	// A claim-scoped verification never decides the whole document.
	vs[7].ClaimKey = "c1"
	dep := func(p string, o int, kind string, rest ledgerview.VerificationDependency) ledgerview.VerificationDependency {
		rest.VerificationID, rest.Ordinal, rest.DepKind, rest.Tier = "v-"+p, o, kind, cmpTier(rest.Tier)
		return rest
	}
	rows := &ledgerview.Rows{
		Verifications: vs,
		VerificationDependencies: []ledgerview.VerificationDependency{
			dep("ok.md", 0, "file", ledgerview.VerificationDependency{Path: "src/a.go", ContentOID: a.String()}),
			dep("ok.md", 1, "symbol", ledgerview.VerificationDependency{SymbolKey: "src/sym.go::Decode#h1", SymbolSignatureHash: "h1", SymbolBodyHash: "b1"}),
			dep("ok.md", 2, "literal", ledgerview.VerificationDependency{Path: "src/lit.txt", Literal: "pnpm install"}),
			dep("ok.md", 3, "fact", ledgerview.VerificationDependency{FactKey: "node.version", FactValue: "22"}),
			dep("ok.md", 4, "doc", ledgerview.VerificationDependency{Path: "src/a.go", ContentOID: a.String(), Tier: "structural"}),
			dep("sym.md", 0, "symbol", ledgerview.VerificationDependency{SymbolKey: "src/sym.go::Decode#h0", SymbolSignatureHash: "h0", SymbolBodyHash: "b1"}),
			dep("sym.md", 1, "symbol", ledgerview.VerificationDependency{SymbolKey: "src/sym.go::Encode", SymbolSignatureHash: "e1", SymbolBodyHash: "x0"}),
			dep("sym.md", 2, "symbol", ledgerview.VerificationDependency{SymbolKey: "src/sym.go::Gone", SymbolSignatureHash: "g", SymbolBodyHash: "g", Tier: "structural"}),
			dep("lit.md", 0, "literal", ledgerview.VerificationDependency{Path: "src/lit.txt", Literal: "yarn install"}),
			dep("lit.md", 1, "literal", ledgerview.VerificationDependency{Path: "src/opaque.txt", Literal: "x"}),
			dep("gone.md", 0, "file", ledgerview.VerificationDependency{Path: "src/deleted.go", ContentOID: a.String()}),
			dep("gone.md", 1, "file", ledgerview.VerificationDependency{Path: "src/a.go", ContentOID: other.String()}),
			dep("structural.md", 0, "file", ledgerview.VerificationDependency{Path: "src/deleted.go", ContentOID: a.String(), Tier: "structural"}),
			dep("unknown.md", 0, "symbol", ledgerview.VerificationDependency{SymbolKey: "src/plain.go::F", SymbolSignatureHash: "s", SymbolBodyHash: "b"}),
			dep("kinds.md", 0, "dependency", ledgerview.VerificationDependency{FactKey: "node.version", FactValue: "22"}),
			dep("kinds.md", 1, "api_op", ledgerview.VerificationDependency{Path: "src/a.go", ContentOID: a.String()}),
			dep("kinds.md", 2, "config_key", ledgerview.VerificationDependency{FactKey: "node.version", FactValue: "18"}),
			dep("claim.md", 0, "file", ledgerview.VerificationDependency{Path: "src/a.go", ContentOID: other.String()}),
		},
	}
	h := derivetest.New(t, derivetest.Options{
		AsOf: asOf, Ledger: rows,
		Bytes: map[string][]byte{"src/lit.txt": []byte("run pnpm install first\n")},
	})
	c2 := storetest.IdxCommit(t, 2, 0)
	h.SeedCommit(&c2)
	parsed := &store.SourceParseRecord{Language: "go", Extractor: "heuristic@1", ParsedAt: storetest.Epoch}
	sy := func(name, sig, body string) store.SymbolRecord {
		return store.SymbolRecord{Name: name, QualifiedName: name, Kind: "function", StartLine: 1, EndLine: 2, SignatureHash: sig, BodyHash: body}
	}
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		if err := tx.UpsertSnapshot(store.Snapshot{
			Key: h.Key, Tip: storetest.IdxOID(t, 2), Default: true, State: store.SnapshotReady, Generation: 2, IndexedAt: storetest.Epoch,
		}); err != nil {
			return err
		}
		file := func(p string, c core.ContentOID) store.SnapshotFile {
			return store.SnapshotFile{Path: repoPath(t, p), Content: c, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present}
		}
		return tx.PutSnapshotFiles(h.Key, slices.Values([]store.SnapshotFile{
			file("src/a.go", a), file("src/sym.go", sym), file("src/plain.go", plain), file("src/lit.txt", lit),
			file("src/opaque.txt", contentOID(t, 16)),
		}))
	}), "snapshot")
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		rec := store.ContentRecord{
			OID: sym, AdapterID: "source", AdapterVersion: 1, NormalizedSHA256: strings.Repeat("ab", 32), LineCount: 20, ParsedAt: storetest.Epoch,
			SourceParse: parsed, Symbols: []store.SymbolRecord{sy("Decode", "h1", "b1"), sy("Encode", "e1", "x1")},
		}
		if err := tx.PutContent(&rec); err != nil {
			return err
		}
		return tx.ReplaceFacts(h.Key, []store.FactRecord{{Key: "node.version", Value: "22", SourcePath: ".nvmrc", RuleID: "nvmrc@1"}})
	}), "contents")
	specs := make([]derivetest.DocSpec, 0, len(paths))
	for _, p := range paths {
		specs = append(specs, derivetest.DocSpec{Path: p})
	}
	f := &validityFixture{h: h, docs: map[string]derivetest.SeededDoc{}}
	for _, d := range h.Seed(specs...) {
		f.docs[d.Path.String()] = d
	}
	return f
}

// cmpTier defaults a lockfile entry's tier to direct.
func cmpTier(t string) string {
	if t == "" {
		return "direct"
	}
	return t
}

func TestValidityEngineComparesEachLockfileKind(t *testing.T) {
	f := newValidityFixture(t)
	scores := runValidity(t, f.h)
	get := func(path string) (store.DocScoreRecord, validityPart) {
		r := scores[f.docs[path].UID]
		p := partOf(t, &r)
		return r, p
	}

	if r, p := get("ok.md"); r.Validity != store.ValidityVerifiedCurrent || len(p.Mismatches) != 0 || len(p.Unchecked) != 0 {
		t.Errorf("ok.md: %s %+v", r.Validity, p)
	}

	r, p := get("sym.md")
	if r.Validity != store.ValidityDrifted || !slices.Equal(p.mismatchOrdinals(), []int{0, 1, 2}) ||
		p.Mismatches[0].Detail != "signature changed" || p.Mismatches[1].Detail != "body changed" || p.Mismatches[2].Kind != "symbol" {
		t.Errorf("sym.md: %s %+v", r.Validity, p)
	}

	// A literal that is gone drifts; one in a file whose bytes are unreadable is unchecked, never a match.
	r, p = get("lit.md")
	if r.Validity != store.ValidityDrifted || !slices.Equal(p.mismatchOrdinals(), []int{0}) || len(p.Unchecked) != 1 || p.Unchecked[0].Ordinal != 1 {
		t.Errorf("lit.md: %s %+v", r.Validity, p)
	}

	// A deleted direct target breaks the evidence (and wins over a mismatch); a deleted structural one only drifts.
	r, p = get("gone.md")
	if r.Validity != store.ValidityEvidenceBroken || len(p.Missing) != 1 || p.Missing[0].Label != "src/deleted.go" || p.Missing[0].Source != "lockfile" {
		t.Errorf("gone.md: %s %+v", r.Validity, p)
	}
	if r, p = get("structural.md"); r.Validity != store.ValidityDrifted || !slices.Equal(p.mismatchOrdinals(), []int{0}) {
		t.Errorf("structural.md: %s %+v", r.Validity, p)
	}

	// Symbols of a file that was never parsed cannot be compared: unknown, not drifted.
	if r, p = get("unknown.md"); r.Validity != store.ValidityUnknown || len(p.Unchecked) != 1 {
		t.Errorf("unknown.md: %s %+v", r.Validity, p)
	}

	// dependency and api_op compare the fact or the blob they record; the config key's value moved.
	if r, p = get("kinds.md"); r.Validity != store.ValidityDrifted || !slices.Equal(p.mismatchOrdinals(), []int{2}) {
		t.Errorf("kinds.md: %s %+v", r.Validity, p)
	}

	// Only a claim-scoped verification exists: the document has none.
	if r, _ = get("claim.md"); r.Validity != store.ValidityUnknown {
		t.Errorf("claim.md: %s", r.Validity)
	}
}

func TestValidityEngineIgnoresAgentAttestations(t *testing.T) {
	f := newFreshnessFixture(t)
	// NOTES.md's agent verification v3 has no lockfile here, so it could only matter if it were counted: it must
	// leave the document unknown even after the run is repeated.
	first := runValidity(t, f.h)
	second := runValidity(t, f.h)
	if first[f.notes.UID].Validity != store.ValidityUnknown || second[f.notes.UID].Explanation != first[f.notes.UID].Explanation {
		t.Errorf("notes: %+v then %+v", first[f.notes.UID], second[f.notes.UID])
	}
}
