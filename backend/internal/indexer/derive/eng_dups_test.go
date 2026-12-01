package derive_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/markdown/fingerprint"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// dupWords builds n distinct pseudo-words from a seed (a tiny LCG: no math/rand in tests of engines).
func dupWords(seed uint64, n int) string {
	var b strings.Builder
	x := seed*6364136223846793005 + 1442695040888963407
	for i := range n {
		x = x*6364136223846793005 + 1442695040888963407
		fmt.Fprintf(&b, "w%x ", x>>40)
		if i%12 == 11 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// amendFull is amend for a change that also touches the sections (Content returns none: PutContent replaces them).
func amendFull(t *testing.T, h *derivetest.Harness, d derivetest.SeededDoc, fn func(*store.ContentRecord)) {
	t.Helper()
	amend(t, h, d, func(c *store.ContentRecord) {
		secs, _, err := h.Contents.Sections(t.Context(), d.Content, store.Page{Limit: store.MaxLimit})
		storetest.NoErr(t, err, "Sections")
		c.Sections = secs
		fn(c)
	})
}

// seedDups seeds the documents in one call (Seed rewrites the whole set, so a later call would drop the
// fingerprints of an earlier one) and stores the fingerprints the content pass would store for each body.
func seedDups(t *testing.T, h *derivetest.Harness, specs ...derivetest.DocSpec) []derivetest.SeededDoc {
	t.Helper()
	docs := h.Seed(specs...)
	for i, d := range docs {
		fp := fingerprint.ForDocument(specs[i].Body)
		amendFull(t, h, d, func(c *store.ContentRecord) {
			c.NormalizedSHA256, c.MinHash = fp.NormalizedSHA256, fp.MinHash[:]
			c.WordCount = len(fingerprint.Words(fingerprint.NormalizedText(specs[i].Body)))
		})
	}
	return docs
}

func graphEdges(t *testing.T, h *derivetest.Harness, rule engine.RuleID) []store.EdgeRecord {
	t.Helper()
	rows, _, err := h.Graph.Edges(t.Context(), h.Key, store.EdgeFilter{Rules: []string{rule.String()}}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Edges")
	return rows
}

func TestDupsSpecsValidate(t *testing.T) {
	specs := []engine.Spec{
		namedEngine(t, "dups").Spec(), namedEngine(t, "dups_findings").Spec(),
		writerOf("intent", engine.L1, "snapshot_documents.intent"),
		writerOf("authority", engine.L2, "doc_scores.authority"),
	}
	ordered, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	pos := map[string]int{}
	for i, s := range ordered {
		pos[s.Name] = i
	}
	if pos["intent"] > pos["dups"] || pos["dups"] > pos["dups_findings"] || pos["authority"] > pos["dups_findings"] {
		t.Errorf("run order = %v", pos)
	}
	if _, err := engine.NewRuleSet(dups.Rules()); err != nil {
		t.Fatal(err)
	}
}

type dupFixture struct {
	h                                       *derivetest.Harness
	setup, setupCopy, plan, arch, dash, ops derivetest.SeededDoc
}

// newDupFixture seeds the exactAndNearDupes shapes: an exact pair (the copy committed later), a near pair (the plan
// is the architecture with its tail rewritten and committed later) and two documents that share one section.
func newDupFixture(t *testing.T) *dupFixture {
	t.Helper()
	h := derivetest.New(t, derivetest.Options{})
	for n, at := range map[int]time.Duration{2: 1, 3: 2, 4: 3, 5: 4} {
		c := storetest.IdxCommit(t, n, 0)
		c.Commit.CommittedAt = storetest.Epoch.Add(at * 24 * time.Hour)
		h.SeedCommit(&c)
	}
	setup := dupWords(1, 100)
	arch := dupWords(2, 300)
	fields := strings.Fields(arch)
	plan := strings.Join(fields[:len(fields)*85/100], " ") + " " + dupWords(3, 20)
	shared := "## Calibrating the sensor offsets\n\n" + dupWords(4, 60)
	f := &dupFixture{h: h}
	docs := seedDups(t, h,
		derivetest.DocSpec{Path: "docs/setup.md", Body: setup, Commit: 2, Intent: "readme"},
		derivetest.DocSpec{Path: "docs/setup-copy.md", Body: setup, Commit: 3, Intent: "readme"},
		derivetest.DocSpec{Path: "TRIM_ARCHITECTURE.md", Body: arch, Commit: 2, Intent: "architecture"},
		derivetest.DocSpec{Path: "TRIM_PLAN_V2.md", Body: plan, Commit: 4, Intent: "plan"},
		derivetest.DocSpec{
			Path: "docs/dashboard.md", Body: "# Dashboard\n\n" + dupWords(5, 80) + "\n\n" + shared, Commit: 2,
			Sections: []derivetest.SectionSpec{{Heading: "Calibrating the sensor offsets", Level: 2}},
		},
		derivetest.DocSpec{
			Path: "docs/operator-guide.md", Body: "# Operators\n\n" + dupWords(6, 90) + "\n\n" + shared, Commit: 5,
			Sections: []derivetest.SectionSpec{{Heading: "Calibrating the sensor offsets", Level: 2}},
		},
	)
	f.setup, f.setupCopy, f.arch, f.plan, f.dash, f.ops = docs[0], docs[1], docs[2], docs[3], docs[4], docs[5]
	// The section fingerprints the content pass stores (a section of at least 40 words).
	sec := fingerprint.ForSection(dupWords(4, 60))
	for _, d := range []derivetest.SeededDoc{f.dash, f.ops} {
		amendFull(t, h, d, func(c *store.ContentRecord) {
			for i := range c.Sections {
				if c.Sections[i].Heading == "Calibrating the sensor offsets" {
					c.Sections[i].BodySHA256, c.Sections[i].SimHash = sec.BodySHA256, sec.SimHash
				}
			}
		})
	}
	return f
}

func TestDupsL1Edges(t *testing.T) {
	f := newDupFixture(t)
	runNamed(t, f.h, "dups")

	exact := graphEdges(t, f.h, dups.EdgeExact)
	if len(exact) != 1 || exact[0].Edge.Src.ID != f.setup.UID.String() || exact[0].Edge.Dst.ID != f.setupCopy.UID.String() ||
		exact[0].Edge.Type != engine.EdgeDuplicates || exact[0].Edge.Tier != engine.Direct || exact[0].Layer != engine.L1 {
		t.Fatalf("exact edges = %+v", exact)
	}
	near := graphEdges(t, f.h, dups.EdgeNear)
	if len(near) != 1 || near[0].Edge.Src.ID != f.plan.UID.String() || near[0].Edge.Dst.ID != f.arch.UID.String() {
		t.Fatalf("near edges = %+v", near)
	}
	d, err := dups.ParseDetail(near[0].Edge.Evidence.Detail)
	storetest.NoErr(t, err, "ParseDetail")
	if d.Class != dups.ClassNear || d.Jaccard < 0.7 || d.Containment < 0.8 {
		t.Errorf("near detail = %+v", d)
	}
	sections := graphEdges(t, f.h, dups.EdgeSection)
	if len(sections) != 1 || sections[0].Edge.Src.ID != f.ops.UID.String() || sections[0].Edge.Dst.ID != f.dash.UID.String() {
		t.Fatalf("section edges = %+v", sections)
	}
	var sd dups.SectionDetail
	storetest.NoErr(t, json.Unmarshal(sections[0].Edge.Evidence.Detail, &sd), "section detail")
	if sd.Duplicate != 1 || len(sd.Sections) != 1 || sd.Sections[0].Hamming != 0 || sd.Sections[0].From != "Calibrating the sensor offsets" {
		t.Errorf("section detail = %+v", sd)
	}
	// The exact pair shares every section: the shared sections are in the evidence.
	var ed dups.Detail
	storetest.NoErr(t, json.Unmarshal(exact[0].Edge.Evidence.Detail, &ed), "exact detail")
	if ed.Jaccard != 1 || ed.Containment != 1 {
		t.Errorf("exact detail = %+v", ed)
	}
}

func TestDupsL1Deterministic(t *testing.T) {
	f := newDupFixture(t)
	runNamed(t, f.h, "dups")
	dump := func() string {
		var all []store.EdgeRecord
		for _, r := range []engine.RuleID{dups.EdgeExact, dups.EdgeNear, dups.EdgeSection} {
			all = append(all, graphEdges(t, f.h, r)...)
		}
		b, err := json.Marshal(all, json.Deterministic(true))
		storetest.NoErr(t, err, "marshal")
		return string(b)
	}
	first := dump()
	runNamed(t, f.h, "dups")
	second := dump()
	if len(first) < 200 {
		t.Fatalf("too few edges: %s", first)
	}
	if first != second {
		t.Error("a second run changed the edges")
	}
}

func TestDupsExemptDocuments(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	body := dupWords(9, 100)
	docs := seedDups(t, h,
		derivetest.DocSpec{Path: "docs/api/a.md", Body: body, Intent: "generated_reference"},
		derivetest.DocSpec{Path: "docs/api/b.md", Body: body, Intent: "generated_reference"},
		derivetest.DocSpec{Path: "c.md", Body: body, Intent: "lfs_pointer"},
		derivetest.DocSpec{Path: "d.md", Body: body, Intent: "other"},
		derivetest.DocSpec{Path: "e.md", Body: body, Intent: "readme"},
		derivetest.DocSpec{Path: "f.md", Body: body, Intent: "other"},
	)
	amend(t, h, docs[3], func(c *store.ContentRecord) { c.GeneratedReason = "marker" })
	amend(t, h, docs[5], func(c *store.ContentRecord) { c.IsLFSPointer = true })
	runNamed(t, h, "dups")
	for _, r := range []engine.RuleID{dups.EdgeExact, dups.EdgeNear, dups.EdgeSection} {
		if e := graphEdges(t, h, r); len(e) != 0 {
			t.Errorf("%s: exempt documents produced edges %+v", r, e)
		}
	}
}

func TestDupsFindings(t *testing.T) {
	f := newDupFixture(t)
	runNamed(t, f.h, "dups")
	storetest.NoErr(t, f.h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
		return tx.BeginL2(f.h.Key, f.h.AsOf, "ledger")
	}), "BeginL2")
	runNamed(t, f.h, "dups_findings")
	cands := f.h.Candidates()
	if len(cands) != 2 {
		t.Fatalf("candidates = %d: %+v", len(cands), cands)
	}
	rules, err := engine.NewRuleSet(dups.Rules())
	storetest.NoErr(t, err, "RuleSet")
	byRule := map[engine.RuleID]*engine.Candidate{}
	for i := range cands {
		byRule[cands[i].Rule] = &cands[i]
	}
	exact, near := byRule[dups.RuleExact], byRule[dups.RuleNear]
	if exact == nil || near == nil {
		t.Fatalf("rules = %v", slices.Collect(func(yield func(engine.RuleID) bool) {
			for r := range byRule {
				if !yield(r) {
					return
				}
			}
		}))
	}
	fe, err := engine.NewFinding(exact, rules)
	storetest.NoErr(t, err, "exact finding")
	if fe.Subject.Path != "docs/setup-copy.md" || fe.Severity != engine.Medium || fe.Basis != engine.Observed ||
		engine.DefaultState(fe.Basis) != engine.Confirmed || fe.SubjectKey != f.setupCopy.UID.String() || fe.EvidenceKey != f.setup.UID.String() {
		t.Errorf("exact finding = %+v", fe)
	}
	fn, err := engine.NewFinding(near, rules)
	storetest.NoErr(t, err, "near finding")
	if fn.Subject.Path != "TRIM_PLAN_V2.md" || fn.Severity != engine.Medium || fn.Basis != engine.Inferred ||
		engine.DefaultState(fn.Basis) != engine.Suspected || !strings.Contains(fn.Title, "TRIM_ARCHITECTURE.md") {
		t.Errorf("near finding = %+v", fn)
	}
	if near.FirstSeenCommit == "" {
		t.Error("FirstSeenCommit is empty")
	}
	// Section duplicates are relationships for the inspector, never findings.
	for i := range cands {
		if strings.Contains(cands[i].Rule.String(), "section") {
			t.Errorf("section finding %s", cands[i].Rule)
		}
	}
}

// TestDupsLookAuthoritative records the "look authoritative" test: an exact duplicate is high only when both
// documents have an authority of at least 60.
func TestDupsLookAuthoritative(t *testing.T) {
	for name, tc := range map[string]struct {
		a, b int
		want engine.Severity
	}{
		"both 60":   {60, 60, engine.High},
		"one 59":    {60, 59, engine.Medium},
		"default":   {store.DefaultAuthority, store.DefaultAuthority, engine.Medium},
		"both high": {95, 80, engine.High},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDupFixture(t)
			runNamed(t, f.h, "dups")
			storetest.NoErr(t, f.h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
				if err := tx.BeginL2(f.h.Key, f.h.AsOf, "ledger"); err != nil {
					return err
				}
				return tx.SetAuthority(f.h.Key, slices.Values([]store.AuthorityScore{
					{Doc: f.setup.UID, Authority: tc.a}, {Doc: f.setupCopy.UID, Authority: tc.b},
				}))
			}), "authority")
			runNamed(t, f.h, "dups_findings")
			for _, c := range f.h.Candidates() {
				if c.Rule == dups.RuleExact && c.Severity != tc.want {
					t.Errorf("severity = %s, want %s", c.Severity, tc.want)
				}
				if c.Rule == dups.RuleNear && c.Severity != engine.Medium {
					t.Errorf("near severity = %s", c.Severity)
				}
			}
		})
	}
}

func TestDupsNearBytesUnavailable(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	base := dupWords(21, 200)
	fields := strings.Fields(base)
	seedDups(t, h, derivetest.DocSpec{Path: "a.md", Body: base},
		derivetest.DocSpec{Path: "b.md", Body: strings.Join(fields[:180], " ") + " " + dupWords(22, 10)})
	e := namedEngine(t, "dups")
	spec := e.Spec()
	env := h.EnvFor(&spec)
	env.Extractor = noBytes{}
	storetest.NoErr(t, e.Run(t.Context(), env), "Run without bytes")
	if got := graphEdges(t, h, dups.EdgeNear); len(got) != 0 {
		t.Errorf("edges without readable bytes = %+v", got)
	}
}

// noBytes is an Extractor for a repository source that has none of the blobs (a partial clone).
type noBytes struct{}

func (noBytes) Output(context.Context, core.ContentOID, core.RepoPath) (adapter.Output, repo.Availability, error) {
	return adapter.Output{}, repo.BlobUnavailable, nil
}

func (noBytes) Bytes(context.Context, core.ContentOID, core.RepoPath) ([]byte, repo.Availability, error) {
	return nil, repo.BlobUnavailable, nil
}

// bytesByPath serves fixed bytes per path, so a test can store a document in an encoding other than UTF-8.
type bytesByPath map[string][]byte

func (bytesByPath) Output(context.Context, core.ContentOID, core.RepoPath) (adapter.Output, repo.Availability, error) {
	return adapter.Output{}, repo.Present, nil
}

func (m bytesByPath) Bytes(_ context.Context, _ core.ContentOID, p core.RepoPath) ([]byte, repo.Availability, error) {
	return m[p.String()], repo.Present, nil
}

// TestDupsEncodings: the shingles come from the decoded text, so a UTF-16 copy with CRLF line ends and a UTF-8
// document with a BOM still match their original.
func TestDupsEncodings(t *testing.T) {
	base := dupWords(31, 200)
	fields := strings.Fields(base)
	variant := strings.Join(fields[:190], " ") + " " + dupWords(32, 8)
	h := derivetest.New(t, derivetest.Options{})
	seedDups(t, h, derivetest.DocSpec{Path: "a.md", Body: base}, derivetest.DocSpec{Path: "b.md", Body: variant},
		derivetest.DocSpec{Path: "c.md", Body: variant + " extra"})
	var utf16le []byte
	utf16le = append(utf16le, 0xFF, 0xFE)
	for _, u := range utf16.Encode([]rune(strings.ReplaceAll(variant, "\n", "\r\n"))) {
		utf16le = append(utf16le, byte(u&0xFF), byte(u>>8))
	}
	e := namedEngine(t, "dups")
	spec := e.Spec()
	env := h.EnvFor(&spec)
	env.Extractor = bytesByPath{
		"a.md": []byte(strings.ReplaceAll(base, "\n", "\r\n")), "b.md": utf16le,
		"c.md": append([]byte{0xEF, 0xBB, 0xBF}, variant+" extra"...),
	}
	storetest.NoErr(t, e.Run(t.Context(), env), "Run")
	got := map[string]bool{}
	for _, r := range graphEdges(t, h, dups.EdgeNear) {
		got[r.Edge.Src.ID+">"+r.Edge.Dst.ID] = true
	}
	if len(got) < 2 {
		t.Errorf("near edges = %v, want the UTF-16 and BOM variants matched to a.md", got)
	}
}
