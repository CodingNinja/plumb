package annotations_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/annotations"
	"plumb.app/backend/internal/engines/ledgerview"
)

const (
	repoID  = "0193b0b0-0000-7000-8000-000000000001"
	docA    = "d_aaaaaaaaaaaaaaaaaaaa"
	docB    = "d_bbbbbbbbbbbbbbbbbbbb"
	docOld  = "d_cccccccccccccccccccc" // an alias of docA
	docGone = "d_dddddddddddddddddddd"
	commit  = "a83f21d0a83f21d0a83f21d0a83f21d0a83f21d0"
	t0      = int64(1764000000000) // 2025-11-24T16:00:00Z
)

func snap(t *testing.T, r *ledgerview.Rows) *ledgerview.Snapshot {
	t.Helper()
	s, err := ledgerview.New(repoID, r)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// fullLedger holds one judgment of every kind the file carries, plus rows the file must leave out.
func fullLedger() *ledgerview.Rows {
	h := ledgerview.Human
	return &ledgerview.Rows{
		FindingStates: []ledgerview.FindingState{
			{Fingerprint: "f1", ActorKind: h, ActorID: "me", State: "historical", Reason: "documents v1 on purpose", EvidenceHash: "e1", At: t0},
			{Fingerprint: "f2", ActorKind: h, ActorID: "me", State: "dismissed", Reason: "noise", EvidenceHash: "e2", ReopenOnChange: true, At: t0 + 1},
			{Fingerprint: "f1", ActorKind: ledgerview.Agent, ActorID: "claude", State: "dismissed", EvidenceHash: "e1", Attested: true, At: t0},
		},
		Suppressions: []ledgerview.Suppression{
			{ID: "s1", RuleID: "orphan.no_inbound@1", PathGlob: "docs/notes/**", Reason: "scratch area", ActorKind: h, ActorID: "me", At: t0},
		},
		DocOverrides: []ledgerview.DocOverride{
			{DocID: docB, AuthorityPin: "source_of_truth", Note: "the spec", ActorKind: h, ActorID: "me", At: t0},
		},
		Verifications: []ledgerview.Verification{
			{ID: "v1", DocID: docOld, VerifiedCommitOID: commit, DocContentOID: "c0", Method: "human_review", Basis: "judged", ActorKind: h, ActorID: "me", At: t0},
			{ID: "v2", DocID: docA, VerifiedCommitOID: commit, DocContentOID: "c1", Method: "human_review", Basis: "judged", ActorKind: h, ActorID: "me", Note: "checked", At: t0 + 5000},
			{ID: "v3", DocID: docA, VerifiedCommitOID: commit, DocContentOID: "c1", Method: "agent_attested", Basis: "attested", ActorKind: ledgerview.Agent, ActorID: "claude", At: t0 + 9000},
		},
		VerificationDependencies: []ledgerview.VerificationDependency{
			{VerificationID: "v2", Ordinal: 1, DepKind: "symbol", SymbolKey: "src/a.c::tick", SymbolSignatureHash: "sig", SymbolBodyHash: "body", Tier: "structural"},
			{VerificationID: "v2", Ordinal: 0, DepKind: "file", Path: "src/a.c", ContentOID: "7f82", Tier: "content"},
		},
		Refutations: []ledgerview.Refutation{
			{ID: "r1", SubjectText: "our binnacle", PredicateText: "is", ObjectText: "X", PatternKey: annotations.PatternKey("our binnacle", "is", "X"),
				SubjectKey: "sk", Reason: "not identity evidence", CorrectStatement: "Binnacle MCU: UNKNOWN", Origin: "manual", ActorKind: h, ActorID: "me", At: t0},
			{ID: "r2", SubjectText: "a", PredicateText: "b", ObjectText: "c", PatternKey: annotations.PatternKey("a", "b", "c"),
				Reason: "revoked later", Origin: "manual", ActorKind: h, ActorID: "me", At: t0, RevokedAt: t0 + 1},
		},
		DecisionTripwires: []ledgerview.DecisionTripwire{
			{ID: "t1", DecisionKey: "adr:0007", Kind: "package", Pattern: "ioredis", Enabled: true, ActorID: "me", At: t0},
		},
		DocAliases: []ledgerview.DocAlias{{AliasDocID: docOld, CanonicalDocID: docA, Reason: "squash_merge", Method: "exact", At: t0}},
	}
}

func labels() *annotations.Labels {
	return &annotations.Labels{
		DocPath: func(uid string) string {
			return map[string]string{docA: "docs/engine/TRIM_CONTROL.md", docB: "docs/architecture/ENGINE.md"}[uid]
		},
		Finding: func(fp string) (string, string) {
			if fp == "f1" {
				return "staleness.freshness@3", docB
			}
			return "", ""
		},
	}
}

func encode(t *testing.T, f *annotations.File) []byte {
	t.Helper()
	b, err := annotations.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAnnotationRoundTripIsByteIdentical(t *testing.T) {
	led := snap(t, fullLedger())
	first := encode(t, annotations.Build(led, labels(), "Plumb 1.0 (412)"))

	// What it exports: human rows only, newest verification per doc under its canonical id, no revoked refutation.
	text := string(first)
	for _, want := range []string{
		`"fingerprint":"f1"`, `"rule":"staleness.freshness@3"`, `"doc":"docs/architecture/ENGINE.md"`,
		`"path_glob":"docs/notes/**"`, `"authority_pin":"source_of_truth"`, `"doc_content_oid":"c1"`,
		`"key":"src/a.c::tick"`, `"pattern":"ioredis"`, `"subject":"our binnacle"`, `"version": 1`,
		`"generated_by": "Plumb 1.0 (412)"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("file lacks %s:\n%s", want, text)
		}
	}
	for _, bad := range []string{`"c0"`, `claude`, `revoked later`, docOld} {
		if strings.Contains(text, bad) {
			t.Errorf("file has %s, which it must leave out:\n%s", bad, text)
		}
	}
	// Dependencies keep their ordinal order: the file one first.
	if strings.Index(text, `"kind":"file"`) > strings.Index(text, `"kind":"symbol"`) {
		t.Errorf("dependencies out of ordinal order:\n%s", text)
	}

	// Stable: the same ledger in another row order gives the same bytes.
	shuffled := fullLedger()
	slices.Reverse(shuffled.FindingStates)
	slices.Reverse(shuffled.Verifications)
	slices.Reverse(shuffled.Refutations)
	if again := encode(t, annotations.Build(snap(t, shuffled), labels(), "Plumb 1.0 (412)")); !bytes.Equal(first, again) {
		t.Fatalf("not stable:\n%s\n---\n%s", first, again)
	}

	// Round trip: ledger -> file -> overlay on an empty ledger -> file again, byte for byte.
	parsed, err := annotations.Parse(first)
	if err != nil || parsed.Skipped != 0 {
		t.Fatalf("parse: %v, skipped %d", err, parsed.Skipped)
	}
	rows, st := annotations.Overlay(snap(t, &ledgerview.Rows{}), &parsed.File)
	if st.Entries != 7 || st.Added != 7 || st.Overridden != 0 {
		t.Fatalf("stats %+v, want 7 entries all added", st)
	}
	for i := range rows.FindingStates {
		if f := rows.FindingStates[i]; f.ActorKind != ledgerview.Human || f.Attested || f.ActorID != annotations.FileActor {
			t.Fatalf("file row %+v is not a person's", f)
		}
	}
	if v := rows.Verifications[0]; v.Basis != "judged" || v.Method != "human_review" || v.DocID != docA || v.At != t0+5000 {
		t.Fatalf("verification from the file %+v", v)
	}
	back := encode(t, annotations.Build(snap(t, &rows), labels(), "Plumb 1.0 (412)"))
	if !bytes.Equal(first, back) {
		t.Fatalf("round trip differs:\n%s\n---\n%s", first, back)
	}
	// Parse then Encode is the identity on a canonical file.
	if re := encode(t, &parsed.File); !bytes.Equal(first, re) {
		t.Fatalf("re-encode differs:\n%s\n---\n%s", first, re)
	}
}

func TestAnnotationLedgerWinsOnConflict(t *testing.T) {
	theirs := snap(t, &ledgerview.Rows{
		FindingStates: []ledgerview.FindingState{{Fingerprint: "f1", ActorKind: ledgerview.Human, ActorID: "them", State: "dismissed", EvidenceHash: "e1", At: t0 + 99}},
		DocOverrides:  []ledgerview.DocOverride{{DocID: docB, AuthorityPin: "historical", ActorKind: ledgerview.Human, ActorID: "them", At: t0}},
		Refutations: []ledgerview.Refutation{{ID: "x", SubjectText: "a", PredicateText: "b", ObjectText: "c", PatternKey: annotations.PatternKey("a", "b", "c"),
			Reason: "wrong", Origin: "manual", ActorKind: ledgerview.Human, ActorID: "them", At: t0}},
		Suppressions: []ledgerview.Suppression{{ID: "s9", RuleID: "orphan.no_inbound@1", PathGlob: "docs/notes/**", Reason: "scratch area", ActorKind: ledgerview.Human, ActorID: "them", At: t0}},
	})
	file := encode(t, annotations.Build(theirs, nil, "Plumb"))
	parsed, err := annotations.Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	led := fullLedger() // mine: f1 historical, docB source_of_truth, a/b/c revoked, the same scope rule
	rows, st := annotations.Overlay(snap(t, led), &parsed.File)
	// f1, docB and the refutation conflict (mine is different, and a revocation wins too); the scope rule is the same.
	if st.Entries != 4 || st.Added != 0 || st.Overridden != 3 {
		t.Fatalf("stats %+v, want 4 entries, 0 added, 3 overridden", st)
	}
	out := snap(t, &rows)
	if s, _ := out.EffectiveState("f1"); s.State != "historical" {
		t.Fatalf("f1 is %q: the file beat the ledger", s.State)
	}
	r := out.Rows()
	if len(r.DocOverrides) != 1 || r.DocOverrides[0].AuthorityPin != "source_of_truth" {
		t.Fatalf("doc overrides %+v: the file beat the ledger", r.DocOverrides)
	}
	if len(r.Refutations) != 2 || len(r.Suppressions) != 1 {
		t.Fatalf("refutations %d, suppressions %d: a file row was added next to the ledger's", len(r.Refutations), len(r.Suppressions))
	}

	// And where the ledger has nothing, the file counts.
	rows, st = annotations.Overlay(snap(t, &ledgerview.Rows{}), &parsed.File)
	if st.Added != 4 {
		t.Fatalf("stats %+v on an empty ledger", st)
	}
	if s, _ := snap(t, &rows).EffectiveState("f1"); s.State != "dismissed" {
		t.Fatalf("f1 from the file is %q", s.State)
	}
}

func TestAnnotationParseLeavesOutInvalidEntries(t *testing.T) {
	good := `{"version":1,"generated_by":"hand","finding_states":[
	  {"fingerprint":"f1","state":"dismissed","evidence_hash":"e"},
	  {"fingerprint":"f2","state":"made-up","evidence_hash":"e"},
	  {"fingerprint":"","state":"dismissed","evidence_hash":"e"}],
	 "verifications":[{"doc_uid":"not-a-uid","doc_content_oid":"c","verified_against":{"commit":"` + commit + `","by":"human"}},
	   {"doc_uid":"` + docA + `","doc_content_oid":"c","verified_against":{"commit":"` + commit + `","by":"agent"}}],
	 "tripwires":[{"decision":"adr:1","kind":"package","pattern":"x","enabled":true,"at":"yesterday"}],
	 "future_kind":[1,2,3]}`
	p, err := annotations.Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if p.Entries() != 1 || p.Skipped != 5 {
		t.Fatalf("entries %d skipped %d, want 1 and 5", p.Entries(), p.Skipped)
	}
	if _, err := annotations.Parse([]byte(`{"version":2}`)); !errors.Is(err, annotations.ErrVersion) {
		t.Fatalf("version 2: %v", err)
	}
	if _, err := annotations.Parse([]byte(`{"version":1,`)); err == nil {
		t.Fatal("broken JSON parsed")
	}
}

func TestAnnotationWriteFileIsAtomicAndStaysInTheFolder(t *testing.T) {
	root := t.TempDir()
	for _, body := range []string{"one\n", "two\n"} {
		if err := annotations.WriteFile(root, []byte(body)); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(root, annotations.Path))
		if err != nil || string(got) != body {
			t.Fatalf("read %q, %v", got, err)
		}
	}
	ents, _ := os.ReadDir(filepath.Join(root, ".plumb"))
	if len(ents) != 1 {
		t.Fatalf(".plumb holds %d files, want only annotations.json (no temp left)", len(ents))
	}
	evil := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(evil, ".plumb")); err != nil {
		t.Fatal(err)
	}
	if err := annotations.WriteFile(evil, []byte("x")); err == nil {
		t.Fatal("wrote through a .plumb link out of the folder")
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 0 {
		t.Fatalf("wrote %d files outside the folder", len(ents))
	}
}

func TestAnnotationWaitingListsJudgmentsWithoutTheirDocument(t *testing.T) {
	r := fullLedger()
	r.DocOverrides = append(r.DocOverrides, ledgerview.DocOverride{DocID: docGone, Lifecycle: "archived", ActorKind: ledgerview.Human, ActorID: "me", At: t0})
	r.Verifications = append(r.Verifications, ledgerview.Verification{ID: "v9", DocID: docGone, VerifiedCommitOID: commit, DocContentOID: "c", Method: "human_review", Basis: "judged", ActorKind: ledgerview.Human, ActorID: "me", At: t0})
	r.DocAnchors = []ledgerview.DocAnchor{
		{DocID: docGone, Path: "docs/old.md", ContentOID: "c", NormalizedSHA256: "n", CapturedAt: t0 - 10},
		{DocID: docGone, Path: "docs/older.md", ContentOID: "c", NormalizedSHA256: "n", CapturedAt: t0 - 20},
	}
	led := snap(t, r)
	f := annotations.Build(led, labels(), "")
	live := func(uid string) bool { return uid == docA || uid == docB }
	w := annotations.Waiting(f, led, live)
	if len(w) != 1 || w[0].DocUID != docGone || w[0].Count != 2 || w[0].Path != "docs/old.md" || w[0].Since != t0-10 ||
		!slices.Equal(w[0].Kinds, []string{"doc_overrides", "verifications"}) {
		t.Fatalf("waiting %+v", w)
	}
}
