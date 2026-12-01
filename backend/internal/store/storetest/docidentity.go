package storetest

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// DocIdentityFixture is one backend's doc-identity ledger under test. The Ledger registers repositories; Feed is the
// change feed of the same database.
type DocIdentityFixture struct {
	Ledger   store.LedgerStore
	Identity store.DocIdentityLedger
	Feed     store.ChangeFeed
	IDs      ids.Source
}

// RunDocIdentity runs the store.DocIdentityLedger contract (§9.1.2) against fresh fixtures from open.
func RunDocIdentity(t *testing.T, open func(t *testing.T) DocIdentityFixture) {
	t.Helper()
	cases := []struct {
		name string
		run  func(*testing.T, DocIdentityFixture, repo.RepoID)
	}{
		{"anchors append and latest", diAnchors},
		{"anchor validation and conflict", diAnchorRules},
		{"automatic and user rows against the CHECK", diMethods},
		{"chain collapse", diChains},
		{"cycle refused", diCycles},
		{"resolve", diResolve},
		{"orphans", diOrphans},
		{"paging", diPaging},
		{"feed rows with org and actor", diFeed},
		{"rollback leaves no feed row", diRollback},
		{"unknown repository and wrong org", diUnknownRepo},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := open(t)
			r := ledgerRepo(LedgerFixture{IDs: f.IDs}, 1)
			NoErr(t, f.Ledger.Update(t.Context(), ledgerOwner, func(tx store.LedgerTx) error { return tx.InsertRepository(&r) }), "insert repo")
			c.run(t, f, r.ID)
		})
	}
}

func diDoc(n int) core.DocUID {
	return core.CommittedDocUID(fmt.Sprintf("%040x", n), diPath(n))
}

func diAnchor(n int, at time.Duration) *store.Anchor {
	p, _ := core.ParseRepoPath(fmt.Sprintf("docs/d%d.md", n))
	oid, _ := core.ParseContentOID(fmt.Sprintf("%040x", n+1000))
	sig := make([]uint32, store.AnchorMinHashValues)
	for i := range uint32(store.AnchorMinHashValues) {
		sig[i] = (uint32(n&0xffff)*100 + i) * 2654435761
	}
	return &store.Anchor{
		Doc: diDoc(n), Path: p, ContentOID: oid, NormalizedSHA256: fmt.Sprintf("%064x", n),
		MinHash: sig, CapturedAt: Epoch.Add(at),
	}
}

func diAuto(a, b int, m store.AliasMethod, at time.Duration) *store.Alias {
	return &store.Alias{Doc: diDoc(a), Canonical: diDoc(b), Reason: store.ReasonSquashMerge, Method: m, At: Epoch.Add(at)}
}

func diUser(a, b int) *store.Alias {
	return &store.Alias{Doc: diDoc(a), Canonical: diDoc(b), Reason: store.ReasonUserReattach, Method: store.MethodUser, At: Epoch}
}

func diAuto1(t *testing.T, f DocIdentityFixture, r repo.RepoID, as ...*store.Alias) error {
	t.Helper()
	return f.Identity.UpdateAliases(t.Context(), r, ledgerOwner.Org, func(tx store.AliasTx) error {
		for _, a := range as {
			if err := tx.Add(a); err != nil {
				return err
			}
		}
		return nil
	})
}

func diAllAliases(t *testing.T, f DocIdentityFixture, r repo.RepoID) map[string]string {
	t.Helper()
	out := map[string]string{}
	got, next, err := f.Identity.Aliases(t.Context(), r, store.Page{Limit: store.MaxLimit})
	NoErr(t, err, "Aliases")
	if next != "" {
		t.Fatalf("unexpected cursor %q", next)
	}
	for i := range got {
		out[got[i].Doc.String()] = got[i].Canonical.String()
	}
	return out
}

func diAnchors(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	for _, a := range []*store.Anchor{diAnchor(1, 0), diAnchor(1, time.Minute), diAnchor(2, 2*time.Minute), diAnchor(1, 3*time.Minute)} {
		NoErr(t, f.Identity.CaptureAnchor(t.Context(), r, a), "CaptureAnchor")
	}
	all, next, err := f.Identity.Anchors(t.Context(), r, store.Page{})
	NoErr(t, err, "Anchors")
	if len(all) != 4 || next != "" {
		t.Fatalf("Anchors = %d rows, cursor %q; want 4 (append-only)", len(all), next)
	}
	want := diAnchor(1, 0)
	if all[0].Doc != want.Doc || all[0].Path != want.Path || all[0].ContentOID != want.ContentOID ||
		all[0].NormalizedSHA256 != want.NormalizedSHA256 || !slices.Equal(all[0].MinHash, want.MinHash) ||
		!all[0].CapturedAt.Equal(want.CapturedAt) {
		t.Fatalf("first anchor read back as %+v, want %+v", all[0], want)
	}
	var latest []store.Anchor
	for a, err := range f.Identity.LatestAnchors(t.Context(), r) {
		NoErr(t, err, "LatestAnchors")
		latest = append(latest, a)
	}
	if len(latest) != 2 || !slices.IsSortedFunc(latest, func(a, b store.Anchor) int { return a.Doc.Compare(b.Doc) }) {
		t.Fatalf("LatestAnchors = %+v, want 2 anchors ordered by doc id", latest)
	}
	for i := range latest {
		wantAt := Epoch.Add(3 * time.Minute)
		if latest[i].Doc == diDoc(2) {
			wantAt = Epoch.Add(2 * time.Minute)
		}
		if !latest[i].CapturedAt.Equal(wantAt) {
			t.Errorf("latest anchor of %s captured at %v, want %v", latest[i].Doc, latest[i].CapturedAt, wantAt)
		}
	}
}

func diAnchorRules(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	a := diAnchor(1, 0)
	NoErr(t, f.Identity.CaptureAnchor(t.Context(), r, a), "first")
	NoErr(t, f.Identity.CaptureAnchor(t.Context(), r, a), "identical again is a no-op")
	b := *a
	b.NormalizedSHA256 = fmt.Sprintf("%064x", 99)
	IsErr(t, f.Identity.CaptureAnchor(t.Context(), r, &b), store.ErrAnchorConflict, "other values at the same time")
	short := *a
	short.CapturedAt = Epoch.Add(time.Hour)
	short.MinHash = short.MinHash[:3]
	IsErr(t, f.Identity.CaptureAnchor(t.Context(), r, &short), store.ErrInvalidAnchor, "short signature")
	empty := *a
	empty.NormalizedSHA256 = ""
	IsErr(t, f.Identity.CaptureAnchor(t.Context(), r, &empty), store.ErrInvalidAnchor, "missing hash")
	all, _, err := f.Identity.Anchors(t.Context(), r, store.Page{})
	NoErr(t, err, "Anchors")
	if len(all) != 1 {
		t.Fatalf("%d anchors, want 1", len(all))
	}
}

func diMethods(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	for i, m := range []store.AliasMethod{store.MethodExact, store.MethodPath, store.MethodLineage} {
		NoErr(t, diAuto1(t, f, r, diAuto(10+i, 20+i, m, 0)), "automatic "+string(m))
	}
	IsErr(t, diAuto1(t, f, r, diAuto(30, 31, store.MethodUser, 0)), store.ErrInvalidAlias, "automatic writer, method user")
	bad := diAuto(30, 31, store.MethodExact, 0)
	bad.Reason = store.ReasonUserReattach
	IsErr(t, diAuto1(t, f, r, bad), store.ErrInvalidAlias, "automatic writer, user reason")
	bad.Reason = "nonsense"
	IsErr(t, diAuto1(t, f, r, bad), store.ErrInvalidAlias, "unknown reason")
	NoErr(t, f.Identity.UserAlias(t.Context(), ledgerOwner, r, diUser(40, 41)), "user alias")
	auto := diUser(42, 43)
	auto.Method, auto.Reason = store.MethodExact, store.ReasonRebase
	IsErr(t, f.Identity.UserAlias(t.Context(), ledgerOwner, r, auto), store.ErrInvalidAlias, "user writer, automatic method")
	auto.Method = store.MethodUser
	IsErr(t, f.Identity.UserAlias(t.Context(), ledgerOwner, r, auto), store.ErrInvalidAlias, "user writer, automatic reason")
	bot := actor.Actor{Org: ledgerOwner.Org, Subject: "agent:bot", Kind: actor.Agent}
	if err := f.Identity.UserAlias(t.Context(), bot, r, diUser(44, 45)); err == nil {
		t.Fatal("an agent recorded a user alias")
	}
	got, _, err := f.Identity.Aliases(t.Context(), r, store.Page{})
	NoErr(t, err, "Aliases")
	if len(got) != 4 {
		t.Fatalf("%d aliases, want 4", len(got))
	}
	for i := range got {
		a := &got[i]
		isUser := a.Method == store.MethodUser
		if isUser != (a.ActorID != "") || (isUser && a.ActorID != ledgerOwner.Subject) || a.OrgID != ledgerOwner.Org {
			t.Errorf("alias %s: method %s actor %q org %q", a.Doc, a.Method, a.ActorID, a.OrgID)
		}
	}
	// A user decision replaces the automatic row of the same alias.
	NoErr(t, f.Identity.UserAlias(t.Context(), ledgerOwner, r, diUser(10, 50)), "user overrides automatic")
	if m := diAllAliases(t, f, r); m[diDoc(10).String()] != diDoc(50).String() {
		t.Fatalf("override not stored: %v", m)
	}
	// An automatic write over a user row is a no-op: the decision and its actor stay.
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	NoErr(t, diAuto1(t, f, r, diAuto(10, 60, store.MethodPath, 0)), "automatic over user")
	if m := diAllAliases(t, f, r); m[diDoc(10).String()] != diDoc(50).String() {
		t.Fatalf("automatic write replaced a user decision: %v", m)
	}
	got, _, err = f.Identity.Aliases(t.Context(), r, store.Page{})
	NoErr(t, err, "Aliases")
	for i := range got {
		if got[i].Doc == diDoc(10) && (got[i].Method != store.MethodUser || got[i].ActorID != ledgerOwner.Subject) {
			t.Errorf("user row changed: %+v", got[i])
		}
	}
	if rows := diFeedRows(t, f, head); len(rows) != 0 {
		t.Fatalf("automatic write over a user row emitted %d feed rows", len(rows))
	}
}

func diChains(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	// a -> b, then b -> c: a is repointed to c in the same unit.
	NoErr(t, diAuto1(t, f, r, diAuto(1, 2, store.MethodExact, 0), diAuto(3, 2, store.MethodPath, 0)), "a->b, x->b")
	NoErr(t, diAuto1(t, f, r, diAuto(2, 4, store.MethodExact, time.Minute)), "b->c")
	m := diAllAliases(t, f, r)
	for _, x := range []int{1, 2, 3} {
		if m[diDoc(x).String()] != diDoc(4).String() {
			t.Errorf("doc %d resolves to %q, want %s (%v)", x, m[diDoc(x).String()], diDoc(4), m)
		}
	}
	// Writing y -> a where a is itself an alias stores y -> canonical(a).
	NoErr(t, diAuto1(t, f, r, diAuto(5, 1, store.MethodLineage, 2*time.Minute)), "y->a")
	if m := diAllAliases(t, f, r); m[diDoc(5).String()] != diDoc(4).String() {
		t.Errorf("y stored as %q, want canonical %s", m[diDoc(5).String()], diDoc(4))
	}
	// The same chain written in one unit, in either order.
	NoErr(t, diAuto1(t, f, r, diAuto(7, 8, store.MethodExact, 0), diAuto(6, 7, store.MethodExact, 0)), "6->7, 7->8 order 1")
	NoErr(t, diAuto1(t, f, r, diAuto(9, 10, store.MethodExact, 0), diAuto(11, 9, store.MethodExact, 0)), "11->9 after 9->10")
	m = diAllAliases(t, f, r)
	if m[diDoc(6).String()] != diDoc(8).String() || m[diDoc(11).String()] != diDoc(10).String() {
		t.Errorf("chains not collapsed: %v", m)
	}
}

func diCycles(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	IsErr(t, diAuto1(t, f, r, diAuto(1, 1, store.MethodExact, 0)), store.ErrAliasCycle, "self alias")
	NoErr(t, diAuto1(t, f, r, diAuto(1, 2, store.MethodExact, 0), diAuto(2, 3, store.MethodExact, 0)), "1->2->3")
	IsErr(t, diAuto1(t, f, r, diAuto(3, 1, store.MethodExact, 0)), store.ErrAliasCycle, "3->1 closes the chain")
	IsErr(t, diAuto1(t, f, r, diAuto(3, 2, store.MethodExact, 0)), store.ErrAliasCycle, "3->2 closes the chain")
	IsErr(t, f.Identity.UserAlias(t.Context(), ledgerOwner, r, diUser(3, 1)), store.ErrAliasCycle, "user cycle")
	m := diAllAliases(t, f, r)
	if len(m) != 2 || m[diDoc(1).String()] != diDoc(3).String() || m[diDoc(2).String()] != diDoc(3).String() {
		t.Errorf("rows after refused cycles: %v", m)
	}
}

func diResolve(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	NoErr(t, diAuto1(t, f, r, diAuto(1, 2, store.MethodExact, 0)), "alias")
	for _, c := range []struct{ in, want int }{{1, 2}, {2, 2}, {9, 9}} {
		got, err := f.Identity.Resolve(t.Context(), r, diDoc(c.in))
		NoErr(t, err, "Resolve")
		if got != diDoc(c.want) {
			t.Errorf("Resolve(%d) = %s, want %s", c.in, got, diDoc(c.want))
		}
	}
}

func diOrphans(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	for _, n := range []int{1, 2, 3, 4} {
		NoErr(t, f.Identity.CaptureAnchor(t.Context(), r, diAnchor(n, 0)), "anchor")
	}
	NoErr(t, diAuto1(t, f, r, diAuto(2, 9, store.MethodExact, 0)), "alias 2")
	live := slices.Values([]core.DocUID{diDoc(3), diDoc(9)})
	got, err := f.Identity.Orphans(t.Context(), r, live)
	NoErr(t, err, "Orphans")
	want := []core.DocUID{diDoc(1), diDoc(4)}
	slices.SortFunc(want, core.DocUID.Compare)
	if !slices.Equal(got, want) {
		t.Fatalf("Orphans = %v, want %v", got, want)
	}
	var refs []core.DocUID
	for u, err := range f.Identity.Referenced(t.Context(), r) {
		NoErr(t, err, "Referenced")
		refs = append(refs, u)
	}
	if len(refs) != 4 || !slices.IsSortedFunc(refs, core.DocUID.Compare) {
		t.Fatalf("Referenced = %v", refs)
	}
}

func diPaging(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	const n = 7
	for i := range n {
		NoErr(t, f.Identity.CaptureAnchor(t.Context(), r, diAnchor(i, time.Duration(i/2)*time.Second)), "anchor")
		NoErr(t, diAuto1(t, f, r, diAuto(100+i, 200+i, store.MethodExact, time.Duration(i/2)*time.Second)), "alias")
	}
	var anchors, aliases int
	var cur store.Cursor
	for {
		got, next, err := f.Identity.Anchors(t.Context(), r, store.Page{Cursor: cur, Limit: 3})
		NoErr(t, err, "Anchors page")
		anchors += len(got)
		if next == "" {
			break
		}
		cur = next
	}
	for cur = ""; ; {
		got, next, err := f.Identity.Aliases(t.Context(), r, store.Page{Cursor: cur, Limit: 3})
		NoErr(t, err, "Aliases page")
		aliases += len(got)
		if next == "" {
			break
		}
		cur = next
	}
	if anchors != n || aliases != n {
		t.Fatalf("paged %d anchors and %d aliases, want %d each", anchors, aliases, n)
	}
	_, next, err := f.Identity.Anchors(t.Context(), r, store.Page{Limit: 3})
	NoErr(t, err, "first page")
	_, _, err = f.Identity.Aliases(t.Context(), r, store.Page{Cursor: next})
	IsErr(t, err, store.ErrInvalidCursor, "anchor cursor on the alias list")
	_, _, err = f.Identity.Anchors(t.Context(), r, store.Page{Cursor: "junk"})
	IsErr(t, err, store.ErrInvalidCursor, "junk cursor")
}

func diFeedRows(t *testing.T, f DocIdentityFixture, from store.Cursor) []store.Change {
	t.Helper()
	got, _, err := f.Feed.Since(t.Context(), store.Page{Cursor: from, Limit: store.MaxLimit})
	NoErr(t, err, "Since")
	return got
}

func diFeed(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	NoErr(t, f.Identity.CaptureAnchor(t.Context(), r, diAnchor(1, 0)), "anchor")
	NoErr(t, diAuto1(t, f, r, diAuto(1, 2, store.MethodExact, 0), diAuto(3, 1, store.MethodPath, 0)), "automatic")
	NoErr(t, f.Identity.UserAlias(t.Context(), ledgerOwner, r, diUser(4, 5)), "user")
	NoErr(t, diAuto1(t, f, r, diAuto(2, 6, store.MethodLineage, time.Minute)), "repoint")
	rows := diFeedRows(t, f, head)
	type row struct{ kind, doc, actor string }
	var have []row
	for i := range rows {
		c := &rows[i]
		if c.OrgID != string(ledgerOwner.Org) || c.RepoID != r.String() || c.Op != store.OpUpsert {
			t.Errorf("feed row %+v: wrong org, repo or op", *c)
		}
		have = append(have, row{c.EntityKind, c.EntityID, c.ActorID})
	}
	// Add(3->1) stores 3->2 (1 is an alias of 2); b->c (2->6) repoints 1 and 3.
	want := []row{
		{store.EntityDocAnchor, diDoc(1).String(), ""},
		{store.EntityDocAlias, diDoc(1).String(), ""},
		{store.EntityDocAlias, diDoc(3).String(), ""},
		{store.EntityDocAlias, diDoc(4).String(), string(ledgerOwner.Subject)},
		{store.EntityDocAlias, diDoc(2).String(), ""},
		{store.EntityDocAlias, diDoc(1).String(), ""},
		{store.EntityDocAlias, diDoc(3).String(), ""},
	}
	slices.SortFunc(have[4:], func(a, b row) int { return compareStrings(a.doc, b.doc) })
	slices.SortFunc(want[4:], func(a, b row) int { return compareStrings(a.doc, b.doc) })
	if !slices.Equal(have, want) {
		t.Fatalf("feed rows = %v\nwant %v", have, want)
	}
	// A no-op rewrite emits nothing.
	head2, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	NoErr(t, f.Identity.CaptureAnchor(t.Context(), r, diAnchor(1, 0)), "identical anchor")
	NoErr(t, diAuto1(t, f, r, diAuto(1, 6, store.MethodExact, 0)), "identical alias")
	if more := diFeedRows(t, f, head2); len(more) != 0 {
		t.Errorf("no-op writes emitted %d feed rows", len(more))
	}
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func diRollback(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	boom := errors.New("boom")
	err = f.Identity.UpdateAliases(t.Context(), r, ledgerOwner.Org, func(tx store.AliasTx) error {
		if err := tx.Add(diAuto(1, 2, store.MethodExact, 0)); err != nil {
			return err
		}
		if err := tx.Add(diAuto(3, 2, store.MethodExact, 0)); err != nil {
			return err
		}
		return boom
	})
	IsErr(t, err, boom, "failing unit")
	// A refused cycle inside a unit rolls back the rows before it.
	IsErr(t, diAuto1(t, f, r, diAuto(1, 2, store.MethodExact, 0), diAuto(2, 1, store.MethodExact, 0)), store.ErrAliasCycle, "cycle in unit")
	if m := diAllAliases(t, f, r); len(m) != 0 {
		t.Errorf("rows survived a failed unit: %v", m)
	}
	if rows := diFeedRows(t, f, head); len(rows) != 0 {
		t.Errorf("%d feed rows survived a failed unit", len(rows))
	}
}

func diUnknownRepo(t *testing.T, f DocIdentityFixture, r repo.RepoID) {
	other := f.IDs.New()
	IsErr(t, f.Identity.CaptureAnchor(t.Context(), other, diAnchor(1, 0)), store.ErrNotFound, "anchor, unknown repo")
	IsErr(t, diAuto1(t, f, other, diAuto(1, 2, store.MethodExact, 0)), store.ErrNotFound, "alias, unknown repo")
	err := f.Identity.UpdateAliases(t.Context(), r, "other-org", func(store.AliasTx) error { return nil })
	if err == nil {
		t.Error("UpdateAliases accepted another org")
	}
	stranger := actor.Actor{Org: "other-org", Subject: "user:eve", Kind: actor.Human}
	if err := f.Identity.UserAlias(t.Context(), stranger, r, diUser(1, 2)); err == nil {
		t.Error("UserAlias accepted another org")
	}
}

func diPath(n int) core.RepoPath {
	p, err := core.ParseRepoPath(fmt.Sprintf("origin/o%d.md", n))
	if err != nil {
		panic(err)
	}
	return p
}
