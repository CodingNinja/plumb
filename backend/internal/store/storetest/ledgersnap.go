package storetest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/storetest/ledgerseed"
)

// LedgerSnapshotFixture is one backend's ledger under test, with the reader on top.
type LedgerSnapshotFixture struct {
	LedgerFixture
	// Reader is the interface under test; it reads the ledger of DB.
	Reader store.LedgerSnapshotReader
	// DB is the ledger database: the suite writes rows into it directly, as the seed loader does.
	DB *infra.DB
}

// emptyLedgerHash is the fixed ledger_hash of a ledger with no rows (ledgerview.EmptyHash, version 1 encoding).
const emptyLedgerHash = "f508ac813f54e3fd62997ae6d2d306ee2ce035669065071e08522d20e6be39a1"

// RunLedgerSnapshot runs the store.LedgerSnapshotReader contract against fresh fixtures from open.
func RunLedgerSnapshot(t *testing.T, open func(t *testing.T) LedgerSnapshotFixture) {
	t.Helper()
	cases := []struct {
		name string
		run  func(*testing.T, LedgerSnapshotFixture)
	}{
		{"empty ledger has the fixed hash", lsEmpty},
		{"every kind is read", lsEveryKind},
		{"insert order does not change the hash", func(t *testing.T, f LedgerSnapshotFixture) { lsOrder(t, f, open(t)) }},
		{"finding states carry their kinds", lsFindingKinds},
		{"revoked refutations carry revoked_at", lsRefutations},
		{"another repository's rows are not read", lsOtherRepo},
		{"latest anchor per doc", lsLatestAnchor},
		{"snapshot is a copy", lsCopy},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.run(t, open(t)) })
	}
	t.Run("fixture seeds", func(t *testing.T) { lsSeeds(t, open) })
}

// lsRepo registers a repository and returns its id.
func lsRepo(t *testing.T, f LedgerSnapshotFixture, n int) repo.RepoID {
	t.Helper()
	r := ledgerRepo(f.LedgerFixture, n)
	ledgerAdd(t, f.LedgerFixture, ledgerOwner, r)
	return r.ID
}

func lsSnapshot(t *testing.T, f LedgerSnapshotFixture, id repo.RepoID) *ledgerview.Snapshot {
	t.Helper()
	s, err := f.Reader.Snapshot(t.Context(), id)
	NoErr(t, err, "Snapshot")
	return s
}

// stmt is one row to insert: its SQL takes the repository id and the org first.
type stmt struct {
	sql  string
	args []any
}

func (s stmt) args2(id repo.RepoID) []any {
	return append([]any{id.String(), string(ledgerOwner.Org)}, s.args...)
}

// lsParents are verifications; they come first in every order because other rows refer to them.
func lsParents() []stmt {
	const ins = `INSERT INTO verifications(repo_id, org_id, id, doc_id, claim_key, section_anchor, verified_commit_oid,
		doc_content_oid, worktree_dirty, method, basis, actor_kind, actor_id, note, at, superseded_by, promoted_from)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`
	return []stmt{
		{ins, []any{"v1", "d1", nil, nil, "c1", "o1", 0, "agent_attested", "attested", "agent", "a1", nil, 1000, nil, nil}},
		{ins, []any{"v2", "d1", "claim", "sec", "c2", "o2", 1, "human_review", "judged", "human", "h1", "ok", 2000, nil, "v1"}},
	}
}

// lsChildren are rows of every other kind, one or two each.
func lsChildren() []stmt {
	sig := make([]byte, 64)
	for i := range sig {
		sig[i] = byte(i)
	}
	return []stmt{
		{`INSERT INTO verification_dependencies(verification_id, ordinal, dep_kind, path, tier) VALUES (?,?,?,?,?)`, nil},
		{`INSERT INTO finding_states(repo_id, org_id, fingerprint, actor_kind, actor_id, state, reason, evidence_hash,
			reopen_on_change, attested, at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`, []any{"f1", "human", "h1", "confirmed", nil, "e1", 1, 0, 3000}},
		{`INSERT INTO finding_states(repo_id, org_id, fingerprint, actor_kind, actor_id, state, reason, evidence_hash,
			reopen_on_change, attested, at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`, []any{"f1", "companion", "p1", "dismissed", "phone", "e1", 1, 0, 3500}},
		{`INSERT INTO finding_states(repo_id, org_id, fingerprint, actor_kind, actor_id, state, reason, evidence_hash,
			reopen_on_change, attested, at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`, []any{"f1", "agent", "a1", "suspected", nil, "e2", 0, 1, 3600}},
		{`INSERT INTO doc_overrides(repo_id, org_id, doc_id, intent, authority_pin, note, actor_kind, actor_id, at)
			VALUES (?,?,?,?,?,?,?,?,?)`, []any{"d1", "design", "source_of_truth", nil, "human", "h1", 4000}},
		{`INSERT INTO subsystem_overrides(repo_id, org_id, id, op, subsystem_key, value, actor_kind, actor_id, at)
			VALUES (?,?,?,?,?,?,?,?,?)`, []any{"so1", "rename", "store", "Storage", "human", "h1", 4100}},
		{`INSERT INTO suppressions(repo_id, org_id, id, rule_id, path_glob, reason, actor_kind, actor_id, at, expires_at)
			VALUES (?,?,?,?,?,?,?,?,?,?)`, []any{"s1", "r1", "docs/*", "noise", "human", "h1", 4200, 9000}},
		{
			`INSERT INTO refutations(repo_id, org_id, id, subject_text, predicate_text, object_text, pattern_key, subject_key,
			reason, origin, actor_kind, actor_id, at, revoked_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			[]any{"rf1", "a", "is", "b", "pk1", "sk1", "no", "manual", "human", "h1", 4300, 5000},
		},
		{
			`INSERT INTO refutations(repo_id, org_id, id, subject_text, predicate_text, object_text, pattern_key, subject_key,
			reason, origin, actor_kind, actor_id, at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			[]any{"rf2", "c", "is", "d", "pk2", "sk2", "no", "claim", "human", "h1", 4400},
		},
		{`INSERT INTO accepted_registrations(repo_id, org_id, key, proposal_id, accepted_status, actor_id, at)
			VALUES (?,?,?,?,?,?,?)`, []any{"k1", "p1", "accepted", "h1", 4500}},
		{
			`INSERT INTO agent_sessions(repo_id, id, agent, detection, confidence, started_at, ended_at) VALUES (?,?,?,?,?,?,?)`,
			[]any{"as1", "claude-code", "hooked", 0.5, 4600, nil},
		},
		{
			`INSERT INTO attention_marks(repo_id, item_key, mark, until, actor_kind, actor_id, at) VALUES (?,?,?,?,?,?,?)`,
			[]any{"i1", "snoozed", 8000, "human", "h1", 4700},
		},
		{`INSERT INTO alignment_marks(repo_id, org_id, item_key, reason, evidence_hash, actor_kind, actor_id, at)
			VALUES (?,?,?,?,?,?,?,?)`, []any{"al1", "intended", "e1", "human", "h1", 4800}},
		{`INSERT INTO doc_anchors(repo_id, doc_id, path, content_oid, normalized_sha256, minhash_sig, captured_at)
			VALUES (?,?,?,?,?,?,?)`, []any{"d1", "a.md", "o1", "n1", sig, 100}},
		{`INSERT INTO doc_anchors(repo_id, doc_id, path, content_oid, normalized_sha256, minhash_sig, captured_at)
			VALUES (?,?,?,?,?,?,?)`, []any{"d1", "b.md", "o2", "n2", sig, 200}},
		{
			`INSERT INTO doc_aliases(repo_id, org_id, alias_doc_id, canonical_doc_id, reason, method, at) VALUES (?,?,?,?,?,?,?)`,
			[]any{"d0", "d1", "rebase", "path", 4900},
		},
		{
			`INSERT INTO inbox_marks(repo_id, doc_id, seen_content_oid, at, actor_id) VALUES (?,?,?,?,?)`,
			[]any{"d1", "o2", 5100, "h1"},
		},
		{`INSERT INTO decision_tripwires(repo_id, org_id, id, decision_key, kind, pattern, enabled, at, actor_id)
			VALUES (?,?,?,?,?,?,?,?,?)`, []any{"t1", "dk", "package", "left-pad", 1, 5200, "h1"}},
		{`INSERT INTO directive_confirmations(repo_id, org_id, directive_key, confirmed_at, note, actor_id)
			VALUES (?,?,?,?,?,?)`, []any{"dir1", 5300, nil, "h1"}},
	}
}

// lsWrite inserts the statements, in order, in one lane unit. Statements without a leading repo/org pair (the
// lockfile entries, sessions, anchors, inbox marks, attention marks) get only the columns their SQL names.
func lsWrite(t *testing.T, f LedgerSnapshotFixture, id repo.RepoID, ss []stmt) {
	t.Helper()
	NoErr(t, f.DB.Update(t.Context(), func(tx *infra.Tx) error {
		for _, s := range ss {
			if _, err := tx.Exec(s.sql, lsArgs(s, id)...); err != nil {
				return fmt.Errorf("%s: %w", firstLine(s.sql), err)
			}
		}
		return nil
	}), "write rows")
}

func firstLine(s string) string { return strings.Fields(s)[2] }

// lsArgs places the repository id and org where the statement's column list asks for them.
func lsArgs(s stmt, id repo.RepoID) []any {
	cols := s.sql[strings.Index(s.sql, "(")+1 : strings.Index(s.sql, ")")]
	switch {
	case strings.HasPrefix(cols, "verification_id"):
		return []any{"v2", 0, "file", "main.go", "t1"}
	case strings.HasPrefix(cols, "repo_id, org_id"):
		return s.args2(id)
	default:
		return append([]any{id.String()}, s.args...)
	}
}

func lsAll(reverse bool) []stmt {
	out := lsParents()
	rest := lsChildren()
	if reverse {
		slices.Reverse(rest)
	}
	return append(out, rest...)
}

func lsEmpty(t *testing.T, f LedgerSnapshotFixture) {
	id := lsRepo(t, f, 1)
	s := lsSnapshot(t, f, id)
	if s.Hash() != emptyLedgerHash || s.Hash() != ledgerview.EmptyHash {
		t.Fatalf("empty hash %s, want %s", s.Hash(), emptyLedgerHash)
	}
	if s.RepoID() != id.String() {
		t.Errorf("repo id %s, want %s", s.RepoID(), id)
	}
}

func lsEveryKind(t *testing.T, f LedgerSnapshotFixture) {
	id := lsRepo(t, f, 1)
	lsWrite(t, f, id, lsAll(false))
	r := lsSnapshot(t, f, id).Rows()
	got := map[string]int{
		"verifications": len(r.Verifications), "verification_dependencies": len(r.VerificationDependencies),
		"finding_states": len(r.FindingStates), "doc_overrides": len(r.DocOverrides),
		"subsystem_overrides": len(r.SubsystemOverrides), "suppressions": len(r.Suppressions),
		"refutations": len(r.Refutations), "accepted_registrations": len(r.AcceptedRegistrations),
		"agent_sessions": len(r.AgentSessions), "attention_marks": len(r.AttentionMarks),
		"alignment_marks": len(r.AlignmentMarks), "doc_anchors": len(r.DocAnchors), "doc_aliases": len(r.DocAliases),
		"inbox_marks": len(r.InboxMarks), "decision_tripwires": len(r.DecisionTripwires),
		"directive_confirmations": len(r.DirectiveConfirmations),
	}
	want := map[string]int{"verifications": 2, "finding_states": 3, "refutations": 2, "doc_anchors": 1}
	for k, n := range got {
		w := 1
		if v, ok := want[k]; ok {
			w = v
		}
		if n != w {
			t.Errorf("%s: %d rows, want %d", k, n, w)
		}
	}
	v := r.Verifications[1]
	if v.ID != "v2" || v.ClaimKey != "claim" || !v.WorktreeDirty || v.PromotedFrom != "v1" || v.ActorKind != ledgerview.Human || v.Note != "ok" {
		t.Errorf("verification v2 read as %+v", v)
	}
	if v := r.Verifications[0]; v.ClaimKey != "" || v.SupersededBy != "" || v.ActorKind != ledgerview.Agent {
		t.Errorf("verification v1 read as %+v", v)
	}
	if a := r.DocAnchors[0]; a.MinHash[0] != 0x03020100 || a.MinHash[15] != 0x3f3e3d3c || a.Path != "b.md" {
		t.Errorf("anchor read as %+v", a)
	}
	if s := r.Suppressions[0]; s.ExpiresAt != 9000 || s.RuleID != "r1" || s.Category != "" {
		t.Errorf("suppression read as %+v", s)
	}
	if m := r.AttentionMarks[0]; m.Until != 8000 || m.Note != "" {
		t.Errorf("attention mark read as %+v", m)
	}
	if a := r.AgentSessions[0]; a.EndedAt != 0 || a.Confidence != 0.5 || a.Branch != "" {
		t.Errorf("agent session read as %+v", a)
	}
}

func lsOrder(t *testing.T, a, b LedgerSnapshotFixture) {
	ida, idb := lsRepo(t, a, 1), lsRepo(t, b, 1)
	lsWrite(t, a, ida, lsAll(false))
	lsWrite(t, b, idb, lsAll(true))
	ha, hb := lsSnapshot(t, a, ida).Hash(), lsSnapshot(t, b, idb).Hash()
	if ha != hb {
		t.Fatalf("hash depends on insert order: %s vs %s", ha, hb)
	}
	if ha == emptyLedgerHash {
		t.Fatal("rows did not change the hash")
	}
}

func lsFindingKinds(t *testing.T, f LedgerSnapshotFixture) {
	id := lsRepo(t, f, 1)
	lsWrite(t, f, id, lsAll(false))
	s := lsSnapshot(t, f, id)
	got := map[ledgerview.ActorKind]ledgerview.FindingState{}
	for _, fs := range s.Rows().FindingStates {
		got[fs.ActorKind] = fs
	}
	if h := got[ledgerview.Human]; h.State != "confirmed" || h.Attested || !h.ReopenOnChange {
		t.Errorf("human state %+v", h)
	}
	if c := got[ledgerview.Companion]; c.State != "dismissed" || c.Reason != "phone" || c.Attested {
		t.Errorf("companion state %+v", c)
	}
	if a := got[ledgerview.Agent]; a.State != "suspected" || !a.Attested || a.ReopenOnChange {
		t.Errorf("agent state %+v", a)
	}
	if h := s.Human().Rows(); len(h.FindingStates) != 1 {
		t.Errorf("human view holds %d finding states, want 1", len(h.FindingStates))
	}
	if st, ok := s.EffectiveState("f1"); !ok || st.ActorKind != ledgerview.Companion {
		t.Errorf("effective state %+v ok=%v, want the newer companion row", st, ok)
	}
	if st, ok := s.AgentSays("f1"); !ok || st.State != "suspected" {
		t.Errorf("agent says %+v ok=%v", st, ok)
	}
}

func lsRefutations(t *testing.T, f LedgerSnapshotFixture) {
	id := lsRepo(t, f, 1)
	lsWrite(t, f, id, lsAll(false))
	var revoked, live int
	rows := lsSnapshot(t, f, id).Rows().Refutations
	for i := range rows {
		r := &rows[i]
		switch {
		case r.ID == "rf1" && r.RevokedAt == 5000:
			revoked++
		case r.ID == "rf2" && r.RevokedAt == 0:
			live++
		}
	}
	if revoked != 1 || live != 1 {
		t.Fatalf("revoked %d, live %d; want 1 and 1", revoked, live)
	}
}

func lsOtherRepo(t *testing.T, f LedgerSnapshotFixture) {
	a, b := lsRepo(t, f, 1), lsRepo(t, f, 2)
	lsWrite(t, f, a, lsAll(false))
	if h := lsSnapshot(t, f, b).Hash(); h != emptyLedgerHash {
		t.Fatalf("an empty repository reads another's rows: hash %s", h)
	}
}

func lsLatestAnchor(t *testing.T, f LedgerSnapshotFixture) {
	id := lsRepo(t, f, 1)
	lsWrite(t, f, id, lsAll(false))
	as := lsSnapshot(t, f, id).Rows().DocAnchors
	if len(as) != 1 || as[0].CapturedAt != 200 || as[0].ContentOID != "o2" {
		t.Fatalf("anchors %+v, want only the one captured at 200", as)
	}
}

func lsCopy(t *testing.T, f LedgerSnapshotFixture) {
	id := lsRepo(t, f, 1)
	lsWrite(t, f, id, lsAll(false))
	s := lsSnapshot(t, f, id)
	r := s.Rows()
	r.Verifications[0].Note = "changed"
	if s.Rows().Verifications[0].Note == "changed" {
		t.Fatal("Rows shares memory with the snapshot")
	}
	if lsSnapshot(t, f, id).Hash() != s.Hash() {
		t.Fatal("two reads of an unchanged ledger differ")
	}
}

// lsSeedDir locates fixtures/entropy-small/ledger-seed like ledgerseed's own tests: PLUMB_FIXTURES, the repository
// root, or the main checkout when running in a linked worktree. A missing fixture skips, or fails with
// PLUMB_REQUIRE_FIXTURES=1.
func lsSeedDir(t *testing.T) string {
	t.Helper()
	var candidates []string
	if p := os.Getenv("PLUMB_FIXTURES"); p != "" {
		candidates = append(candidates, p)
	}
	wd, err := os.Getwd()
	NoErr(t, err, "getwd")
	for dir := wd; ; dir = filepath.Dir(dir) {
		candidates = append(candidates, filepath.Join(dir, "fixtures", "entropy-small"))
		if gitFile, err := os.ReadFile(filepath.Join(dir, ".git")); err == nil { //nolint:gosec // G304: a fixed repository path
			if g, ok := strings.CutPrefix(strings.TrimSpace(string(gitFile)), "gitdir: "); ok {
				if i := strings.Index(g, "/.git/worktrees/"); i > 0 {
					candidates = append(candidates, filepath.Join(g[:i], "fixtures", "entropy-small"))
				}
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	for _, c := range candidates {
		d := filepath.Join(c, "ledger-seed")
		if _, err := os.Stat(d); err == nil { //nolint:gosec // G703: developer-set env path and fixed repository paths
			return d
		}
	}
	msg := "fixtures/entropy-small/ledger-seed is missing: run `make fixtures` (or set PLUMB_FIXTURES)"
	if os.Getenv("PLUMB_REQUIRE_FIXTURES") == "1" {
		t.Fatal(msg)
	}
	t.Skip(msg)
	return ""
}

func lsSeeds(t *testing.T, open func(t *testing.T) LedgerSnapshotFixture) {
	paths, err := filepath.Glob(filepath.Join(lsSeedDir(t), "*.json"))
	NoErr(t, err, "glob")
	if len(paths) != 6 {
		t.Fatalf("found %d seeds, want 6", len(paths))
	}
	for _, p := range paths {
		t.Run(strings.TrimSuffix(filepath.Base(p), ".json"), func(t *testing.T) {
			var hashes [2]string
			for i := range hashes {
				f := open(t)
				id := lsRepo(t, f, 1)
				_, err := ledgerseed.Load(t.Context(), f.DB, p, ledgerseed.Target{RepoID: id, Org: ledgerOwner.Org})
				NoErr(t, err, "Load")
				s := lsSnapshot(t, f, id)
				if s.Hash() == emptyLedgerHash {
					t.Fatal("the seed's rows were not read")
				}
				hashes[i] = s.Hash()
			}
			if hashes[0] != hashes[1] {
				t.Fatalf("the same seed hashes differently in two ledgers: %s vs %s", hashes[0], hashes[1])
			}
		})
	}
}
