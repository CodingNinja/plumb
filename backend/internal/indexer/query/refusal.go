package query

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/claimrules"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refusal"
	"plumb.app/backend/internal/engines/refutation"
	"plumb.app/backend/internal/secrets"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/records/ledger"
)

// Bounds of one refusal analysis (S10): none depends on the length of history.
const (
	// MaxRefusalStated bounds the claims listed as "where stated" and the claims read per lookup.
	MaxRefusalStated = 50
	// MaxRefusalContradicting bounds the owner-stated claims listed as contradicting.
	MaxRefusalContradicting = 10
	// OwnerStatedLabel is the repository epistemic label of a claim the owner stated.
	OwnerStatedLabel = "OWNER-STATED"
)

// RefusalPremise is the premise of a premise-basis refusal. Statement is "unparsed" when the deterministic split
// failed (the AI parse is M9; nothing is guessed here).
type RefusalPremise struct {
	Statement  string
	Clause     string
	Subject    string
	Predicate  string
	Object     string
	PatternKey string
	SubjectKey string
}

// StatedClaim is one claim of the default snapshot that states the premise ("where stated").
type StatedClaim struct {
	// DocUID is the document of the claim.
	DocUID string
	Path   string
	// Line is the 1-based line of the claim, 0 when the document bytes are not available.
	Line int
	Text string
	// Assertion is asserted, hedged or speculative; Label the repository's own epistemic label ("" if none).
	Assertion string
	Label     string
	// Authority is the document's authority label ("" if unknown).
	Authority string
	// State is the claim state in the snapshot ("" if none).
	State string
}

// RefusalFix is a proposed (never recorded) refutation: a human records it from the Refusal Report.
type RefusalFix struct {
	Kind       string // always "record_refutation"
	Statement  string
	PatternKey string
	SubjectKey string
}

// RefusalAnalysis is the answer of Analyse. No refusal text is stored or echoed, and every string of it has its
// secrets masked (APP_DESIGN §13.4): the pasted text before it is parsed, the quoted claims and refutations after.
type RefusalAnalysis struct {
	// Basis is the primary basis and Secondary the other bases that matched.
	Basis     string
	Secondary []string
	// Premise is set for the premise basis only.
	Premise *RefusalPremise
	// Refutations are the active human refutations the premise restates (pattern_key, then subject_object).
	Refutations []RefutedMatch
	// WhereStated lists the claims that state the premise, strongest assertion first.
	WhereStated []StatedClaim
	// Contradicting lists owner-stated claims that state otherwise ("you have stated otherwise").
	Contradicting []StatedClaim
	// WeakestLink is the strongest-asserted downstream claim whose origins are all hedged or proxy; nil if none.
	WeakestLink *StatedClaim
	// Fix is proposed when the premise parsed and no active refutation covers it.
	Fix *RefusalFix
}

// refusalReaders are the stores one analysis reads.
type refusalReaders struct {
	Claims    store.ClaimReader
	Documents store.DocumentReader
	Scores    interface {
		AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
	}
	// Blob reads document bytes; nil or an unavailable blob gives no line numbers.
	Blob func(ctx context.Context, oid core.ContentOID) ([]byte, bool)
}

// RefusalStores are the stores one analysis reads when it is not built from a Service's own files (the daemon's
// service layer hands over the handles of its repository).
type RefusalStores struct {
	RepoID repo.RepoID
	// Index is the repository's index database.
	Index *infra.DB
	// Ledger returns the ledger snapshot; it is only called for a premise that parsed.
	Ledger func(ctx context.Context) (*ledgerview.Snapshot, error)
	// Blob reads document bytes; nil gives no line numbers.
	Blob func(ctx context.Context, oid core.ContentOID) ([]byte, bool)
	// Default is the snapshot the claims are read from.
	Default store.SnapshotKey
	Now     time.Time
}

// Analyse classifies a pasted refusal (refusal.basis@1) and, for a premise basis, extracts the premise
// (refusal.premise@1), then looks up the active refutations it restates, where the premise is stated in the default
// snapshot, owner-stated claims that contradict it and the weakest link. It is deterministic, reads only the human
// ledger view and never stores the text.
func (s *Service) Analyse(ctx context.Context, text string) (*RefusalAnalysis, error) {
	text = secrets.Mask(text)
	b := refusal.Basis(text)
	if b.Primary != refusal.BasisPremise || !refusal.Extract(text).Parsed {
		return premiseless(&b, text), nil
	}
	x, err := s.d.Files.Index(ctx, s.d.RepoID)
	if err != nil {
		return nil, fmt.Errorf("query: open index: %w", err)
	}
	return AnalyseStores(ctx, text, &RefusalStores{
		RepoID: s.d.RepoID, Index: x.DB(), Default: s.d.Default, Now: s.d.Clock.Now(),
		Ledger: func(ctx context.Context) (*ledgerview.Snapshot, error) {
			snaps, err := ledger.NewSnapshots(s.d.Files.Ledger())
			if err != nil {
				return nil, fmt.Errorf("query: ledger: %w", err)
			}
			return snaps.Snapshot(ctx, s.d.RepoID)
		},
		Blob: func(ctx context.Context, oid core.ContentOID) ([]byte, bool) {
			blob, avail, err := s.d.Source.ReadBlob(ctx, oid)
			return blob.Data, err == nil && avail == repo.Present
		}})
}

// premiseless is the answer for a refusal with no premise to look up.
func premiseless(b *refusal.Result, text string) *RefusalAnalysis {
	a := &RefusalAnalysis{Basis: b.Primary, Secondary: b.Secondary}
	if b.Primary == refusal.BasisPremise {
		p := refusal.Extract(text)
		a.Premise = premiseOf(&p)
	}
	return a
}

// AnalyseStores is Analyse over the given stores.
func AnalyseStores(ctx context.Context, text string, st *RefusalStores) (*RefusalAnalysis, error) {
	// A key pasted with the refusal never reaches the parse, so no part of the answer can carry it.
	text = secrets.Mask(text)
	b := refusal.Basis(text)
	a := premiseless(&b, text)
	if a.Premise == nil || a.Premise.Statement == refusal.Unparsed {
		return a, nil
	}
	p := refusal.Extract(text)
	snap, err := st.Ledger(ctx)
	if err != nil {
		return nil, fmt.Errorf("query: ledger snapshot: %w", err)
	}
	rid := st.RepoID.String()
	cl, err := index.NewClaims(st.Index, rid)
	if err != nil {
		return nil, err
	}
	docs, err := index.NewDocuments(st.Index, rid)
	if err != nil {
		return nil, err
	}
	scores, err := index.NewScores(st.Index, rid)
	if err != nil {
		return nil, err
	}
	rd := &refusalReaders{Claims: cl, Documents: docs, Scores: scores, Blob: st.Blob}
	refs := humanRefutations(snap.Human().Rows().Refutations)
	if err := analysePremise(ctx, a, &p, rd, st.Default, refs, st.Now.UnixMilli()); err != nil {
		return nil, err
	}
	maskQuoted(a)
	return a, nil
}

// maskQuoted masks the text the analysis quotes from documents and the ledger: the claims where the premise is
// stated or contradicted, the weakest link and the refutations it restates.
func maskQuoted(a *RefusalAnalysis) {
	m := newMasker()
	claim := func(c *StatedClaim) { m.all(&c.Text) }
	for i := range a.WhereStated {
		claim(&a.WhereStated[i])
	}
	for i := range a.Contradicting {
		claim(&a.Contradicting[i])
	}
	if a.WeakestLink != nil {
		claim(a.WeakestLink)
	}
	for i := range a.Refutations {
		r := &a.Refutations[i]
		m.all(&r.Statement, &r.Reason, &r.Correct, &r.Sentence)
	}
	if a.Fix != nil {
		m.all(&a.Fix.Statement)
	}
}

func premiseOf(p *refusal.Premise) *RefusalPremise {
	return &RefusalPremise{Statement: p.Statement(), Clause: p.Clause, Subject: p.Subject, Predicate: p.Predicate,
		Object: p.Object, PatternKey: p.PatternKey, SubjectKey: p.SubjectKey}
}

func humanRefutations(rows []ledgerview.Refutation) []refutation.Refutation {
	raw := make([]refutation.Refutation, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		raw = append(raw, refutation.Refutation{ID: r.ID, Subject: r.SubjectText, Predicate: r.PredicateText, Object: r.ObjectText,
			PatternKey: r.PatternKey, SubjectKey: r.SubjectKey, Reason: r.Reason, CorrectStatement: r.CorrectStatement,
			At: r.At, RevokedAt: r.RevokedAt})
	}
	return raw
}

// analysePremise fills the lookups of a parsed premise.
func analysePremise(ctx context.Context, a *RefusalAnalysis, p *refusal.Premise, rd *refusalReaders, key store.SnapshotKey, refs []refutation.Refutation, asOf int64) error {
	active := refutation.Active(refs, asOf)
	probe := refutation.Claim{Text: p.Clause, Subject: p.Subject, Predicate: p.Predicate, Object: p.Object, PatternKey: p.PatternKey}
	for _, m := range refutation.MatchClaims([]refutation.Claim{probe}, active) {
		r := &active[m.Ref]
		a.Refutations = append(a.Refutations, RefutedMatch{Statement: r.Statement(), Reason: r.Reason, Correct: r.CorrectStatement,
			At: r.At, By: "human", Match: m.Kind, Sentence: p.Clause, Guidance: RefutedGuidance})
	}
	if len(a.Refutations) == 0 {
		a.Fix = &RefusalFix{Kind: "record_refutation", Statement: p.Statement(), PatternKey: p.PatternKey, SubjectKey: p.SubjectKey}
	}

	byPattern, _, err := rd.Claims.ClaimsByPattern(ctx, p.PatternKey, store.Page{Limit: MaxRefusalStated})
	if err != nil {
		return fmt.Errorf("query: claims by pattern: %w", err)
	}
	bySubject, _, err := rd.Claims.ClaimsBySubject(ctx, p.Subject, store.Page{Limit: MaxRefusalStated})
	if err != nil {
		return fmt.Errorf("query: claims by subject: %w", err)
	}
	owner, err := ownerStatedAbout(ctx, rd.Claims, p.Subject)
	if err != nil {
		return err
	}
	inSnap, err := snapshotDocs(ctx, rd.Documents, key)
	if err != nil {
		return err
	}
	stated, contra := splitClaims(slices.Concat(byPattern, bySubject, owner), p, inSnap)
	lines := lineIndex{rd: rd, cache: map[core.ContentOID][]byte{}}
	var st []refusal.Stated
	for i := range stated {
		c := &stated[i]
		sc := lines.statedClaim(ctx, c, inSnap[c.Doc], rd.Scores, rd.Documents, key)
		a.WhereStated = append(a.WhereStated, sc.view)
		st = append(st, sc.stated(c))
		if len(a.WhereStated) == MaxRefusalStated {
			break
		}
	}
	for i := range contra {
		c := &contra[i]
		a.Contradicting = append(a.Contradicting, lines.statedClaim(ctx, c, inSnap[c.Doc], rd.Scores, rd.Documents, key).view)
		if len(a.Contradicting) == MaxRefusalContradicting {
			break
		}
	}
	// the claim states, read for the few documents involved
	if err := fillStates(ctx, rd.Claims, key, stated, st, a.WhereStated); err != nil {
		return err
	}
	if i, ok := refusal.WeakestLink(st); ok && i < len(a.WhereStated) {
		w := a.WhereStated[i]
		a.WeakestLink = &w
	}
	return nil
}

// ownerLookup is the index store's owner-stated lookup by subject word (records/index.Claims).
type ownerLookup interface {
	ClaimsLabelledBySubjectWord(ctx context.Context, label, word string, p store.Page) ([]store.ClaimRecord, store.Cursor, error)
}

// ownerStatedAbout lists the owner-stated claims whose subject shares a word with the premise subject (§10.18
// refusal.premise@1: "overlapping subject tokens"): the owner's "the binnacle's MCU is unknown and not S12X" is
// stronger evidence against "our binnacle is S12X". A reader without the lookup gives none.
func ownerStatedAbout(ctx context.Context, r store.ClaimReader, subject string) ([]store.ClaimRecord, error) {
	l, ok := r.(ownerLookup)
	if !ok {
		return nil, nil
	}
	var out []store.ClaimRecord
	for _, w := range subjectWords(subject) {
		got, _, err := l.ClaimsLabelledBySubjectWord(ctx, OwnerStatedLabel, w, store.Page{Limit: MaxRefusalContradicting})
		if err != nil {
			return nil, fmt.Errorf("query: owner-stated claims about %q: %w", w, err)
		}
		out = append(out, got...)
	}
	return out, nil
}

// subjectDeterminers are the words of a normalised subject that say whose or which, not what it is about.
var subjectDeterminers = map[string]bool{
	"the": true, "this": true, "that": true, "these": true, "those": true, "our": true, "ours": true, "my": true,
	"your": true, "their": true, "its": true, "his": true, "her": true, "we're": true, "of": true, "and": true,
}

// maxSubjectWords bounds the lookups of one premise.
const maxSubjectWords = 4

// subjectWords are the words of a normalised subject without its determiners, at most maxSubjectWords.
func subjectWords(subject string) []string {
	var out []string
	for _, w := range strings.Fields(subject) {
		if !subjectDeterminers[strings.ToLower(w)] && !slices.Contains(out, w) {
			out = append(out, w)
		}
		if len(out) == maxSubjectWords {
			break
		}
	}
	return out
}

// shareSubjectWord reports whether two normalised subjects are equal or share a word other than a determiner.
func shareSubjectWord(a, b string) bool {
	if a == b {
		return a != ""
	}
	bw := subjectWords(b)
	for _, w := range subjectWords(a) {
		if slices.Contains(bw, w) {
			return true
		}
	}
	return false
}

// snapshotDocs maps each document of the snapshot to its content and path.
func snapshotDocs(ctx context.Context, d store.DocumentReader, key store.SnapshotKey) (map[core.DocUID]store.SnapshotDocumentRecord, error) {
	out := map[core.DocUID]store.SnapshotDocumentRecord{}
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := d.SnapshotDocuments(ctx, key, page)
		if err != nil {
			return nil, fmt.Errorf("query: snapshot documents: %w", err)
		}
		for i := range rows {
			out[rows[i].Doc] = rows[i]
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// splitClaims keeps the claims of the snapshot's current contents that state the premise (same pattern key, or the
// same subject and object) and, apart, the owner-stated ones with the same subject and another object. Order is
// deterministic: asserted first, then by path and ordinal.
func splitClaims(all []store.ClaimRecord, p *refusal.Premise, inSnap map[core.DocUID]store.SnapshotDocumentRecord) (stated, contra []store.ClaimRecord) {
	seen := map[store.ClaimRef]bool{}
	for i := range all {
		c := &all[i]
		ref := store.ClaimRef{Doc: c.Doc, ClaimKey: c.ClaimKey, Ordinal: c.Ordinal}
		d, ok := inSnap[c.Doc]
		if !ok || d.Content != c.Content || seen[ref] {
			continue
		}
		seen[ref] = true
		switch {
		case c.PatternKey != "" && c.PatternKey == p.PatternKey:
			stated = append(stated, *c)
		case c.Subject == p.Subject && c.Object == p.Object:
			stated = append(stated, *c)
		case c.Object != "" && strings.EqualFold(c.EpistemicLabel, OwnerStatedLabel) && strings.EqualFold(strings.TrimSpace(c.Object), strings.TrimSpace(p.Object)) && shareSubjectWord(c.Subject, p.Subject):
			stated = append(stated, *c)
		case c.Object != "" && strings.EqualFold(c.EpistemicLabel, OwnerStatedLabel) && shareSubjectWord(c.Subject, p.Subject):
			contra = append(contra, *c)
		}
	}
	order := func(a, b store.ClaimRecord) int {
		if x, y := a.Assertion == store.Assertion("asserted"), b.Assertion == store.Assertion("asserted"); x != y {
			if x {
				return -1
			}
			return 1
		}
		if c := strings.Compare(inSnap[a.Doc].Path.String(), inSnap[b.Doc].Path.String()); c != 0 {
			return c
		}
		return a.Ordinal - b.Ordinal
	}
	slices.SortStableFunc(stated, order)
	slices.SortStableFunc(contra, order)
	return stated, contra
}

type lineIndex struct {
	rd    *refusalReaders
	cache map[core.ContentOID][]byte
}

type statedResult struct {
	view      StatedClaim
	authority string
	createdMs int64
	proxy     bool
}

func (r *statedResult) stated(c *store.ClaimRecord) refusal.Stated {
	cc := claimrules.Claim{Doc: c.Doc.String(), Path: r.view.Path, ContentOID: c.Content.String(), ClaimKey: c.ClaimKey,
		Ordinal: c.Ordinal, ValueSignature: c.ValueSignature, Text: c.Text, Assertion: string(c.Assertion),
		Label: c.EpistemicLabel, StartByte: c.StartByte, EndByte: c.EndByte, Authority: r.authority, CreatedMs: r.createdMs}
	return refusal.Stated{Claim: cc, Subject: c.Subject, Predicate: c.Predicate, Object: c.Object, Proxy: r.proxy}
}

// proxyLabels are repository labels that mark an inference rather than a reading.
var proxyLabels = []string{"INFERRED", "PROXY", "ASSUMED", "GUESSED"}

func (l *lineIndex) statedClaim(ctx context.Context, c *store.ClaimRecord, d store.SnapshotDocumentRecord, sc interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
}, docs store.DocumentReader, key store.SnapshotKey) statedResult {
	r := statedResult{view: StatedClaim{DocUID: c.Doc.String(), Path: d.Path.String(), Text: c.Text, Assertion: string(c.Assertion), Label: c.EpistemicLabel}}
	r.proxy = slices.ContainsFunc(proxyLabels, func(s string) bool { return strings.EqualFold(s, c.EpistemicLabel) })
	if sc != nil {
		if al, ok, err := sc.AuthorityLabelOf(ctx, key, c.Doc); err == nil && ok {
			r.authority = string(al.Label)
		}
	}
	r.view.Authority = r.authority
	if rec, err := docs.Document(ctx, c.Doc); err == nil && !rec.Created.IsZero() {
		r.createdMs = rec.Created.UnixMilli()
	}
	if l.rd.Blob != nil {
		raw, ok := l.cache[c.Content]
		if !ok {
			if b, got := l.rd.Blob(ctx, c.Content); got {
				raw = b
			}
			l.cache[c.Content] = raw
		}
		if raw != nil && c.StartByte >= 0 && c.StartByte <= len(raw) {
			r.view.Line = 1 + bytes.Count(raw[:c.StartByte], []byte{'\n'})
		}
	}
	return r
}

// fillStates reads the claim states of the documents of the stated claims and puts each into its view (a claim
// carries one state per snapshot); the escalation test needs them through the Stated claims too.
func fillStates(ctx context.Context, cr store.ClaimReader, key store.SnapshotKey, stated []store.ClaimRecord, st []refusal.Stated, views []StatedClaim) error {
	byDoc := map[core.DocUID]map[store.ClaimRef]store.ClaimStateRecord{}
	for i := range stated {
		if i >= len(views) {
			break
		}
		c := &stated[i]
		m, ok := byDoc[c.Doc]
		if !ok {
			m = map[store.ClaimRef]store.ClaimStateRecord{}
			page := store.Page{Limit: store.MaxLimit}
			for {
				rows, next, err := cr.States(ctx, key, store.ClaimStateFilter{Doc: c.Doc}, page)
				if err != nil {
					return fmt.Errorf("query: claim states: %w", err)
				}
				for j := range rows {
					m[rows[j].Claim] = rows[j]
				}
				if next == "" {
					break
				}
				page.Cursor = next
			}
			byDoc[c.Doc] = m
		}
		if rec, ok := m[store.ClaimRef{Doc: c.Doc, ClaimKey: c.ClaimKey, Ordinal: c.Ordinal}]; ok {
			views[i].State = string(rec.State)
			st[i].Claim.State = string(rec.State)
			st[i].Claim.StateJudged = rec.Basis == engine.Judged
		}
	}
	return nil
}
