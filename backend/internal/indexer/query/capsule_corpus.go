package query

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/records/index"
)

// Caps that keep capsule input loading bounded (S10): none of them depends on the length of history.
const (
	capDocs        = 50000
	capFiles       = 200000
	capFindings    = 5000
	capDirectives  = 20000
	capMembers     = 5000
	capClaimDocs   = 30
	capClaims      = 40
	capSymbolFiles = 40
	capSymbols     = 24
	capInbound     = 200
	capChangeDocs  = 40
	maxDirectives  = 10
	maxChanges     = 10
)

// CapsuleReaders are the stores a capsule reads, all from one index database.
type CapsuleReaders struct {
	Subsystems store.SubsystemReader
	Documents  store.DocumentReader
	Index      store.IndexReader
	// Overlays reads the files a snapshot shows; nil reads the snapshot's own rows (full snapshots only).
	Overlays   store.OverlayReader
	Contents   store.ContentReader
	Scores     store.ScoreReader
	Claims     store.ClaimReader
	Decisions  store.DecisionReader
	Directives store.DirectiveReader
	Findings   store.FindingReader
	Graph      store.GraphReader
}

// OpenCapsuleReaders opens every reader on db for the repository.
func OpenCapsuleReaders(db *infra.DB, id repo.RepoID) (*CapsuleReaders, error) {
	rid := id.String()
	var r CapsuleReaders
	var err error
	open := func(f func() error) {
		if err == nil {
			err = f()
		}
	}
	open(func() (e error) { r.Subsystems, e = index.NewSubsystems(db, rid); return })
	open(func() (e error) { r.Documents, e = index.NewDocuments(db, rid); return })
	open(func() (e error) { r.Index, e = index.New(db, id); return })
	open(func() (e error) {
		o, e := index.NewOverlays(db, rid)
		if e == nil {
			r.Overlays = o
		}
		return e
	})
	open(func() (e error) { r.Contents, e = index.NewContents(db, rid); return })
	open(func() (e error) { r.Scores, e = index.NewScores(db, rid); return })
	open(func() (e error) { r.Claims, e = index.NewClaims(db, rid); return })
	open(func() (e error) { r.Decisions, e = index.NewDecisions(db, rid); return })
	open(func() (e error) { r.Directives, e = index.NewDirectives(db, rid); return })
	open(func() (e error) { r.Findings, e = index.NewFindings(db, rid); return })
	open(func() (e error) { r.Graph, e = index.NewGraph(db, rid); return })
	if err != nil {
		return nil, fmt.Errorf("query: capsule readers: %w", err)
	}
	return &r, nil
}

// CapsuleMeta is what the header says about the snapshot and run.
type CapsuleMeta struct {
	// Snapshot is the label of the header ("main a83f21d").
	Snapshot string
	// AsOf is the run's as_of (L2) or the call time; it is only formatted, never compared.
	AsOf time.Time
	// Ledger is the human-and-companion ledger snapshot: refutations, verifications and finding states. Nil
	// means none (no refutations, nothing verified, every unsuppressed finding open).
	Ledger *ledgerview.Snapshot
}

// CapsuleCorpus holds the snapshot-wide data every subsystem's capsule draws from, loaded once.
type CapsuleCorpus struct {
	r    *CapsuleReaders
	key  store.SnapshotKey
	meta CapsuleMeta
	asOf string

	docs      []store.SnapshotDocumentRecord
	docByUID  map[string]*store.SnapshotDocumentRecord
	scores    map[core.DocUID]store.DocScoreRecord
	filePaths []store.SnapshotFile
	findings  []scopedFinding
	dirs      []store.DirectiveRecord
	effective map[string]store.EffectiveDecision
	verified  map[string]ledgerview.Verification
	conflicts map[string]bool
	rows      ledgerview.Rows
	restated  map[string][]string // refutation id -> document paths that restate it
}

type scopedFinding struct {
	rec    store.FindingRecord
	closed bool
	reason string
}

// LoadCapsuleCorpus reads the snapshot-wide inputs.
func LoadCapsuleCorpus(ctx context.Context, r *CapsuleReaders, key store.SnapshotKey, meta CapsuleMeta) (*CapsuleCorpus, error) { //nolint:gocritic // hugeParam: built once per run.
	c := &CapsuleCorpus{r: r, key: key, meta: meta, asOf: meta.AsOf.UTC().Format("2006-01-02T15:04Z"),
		docByUID: map[string]*store.SnapshotDocumentRecord{}, scores: map[core.DocUID]store.DocScoreRecord{},
		effective: map[string]store.EffectiveDecision{}, verified: map[string]ledgerview.Verification{}, conflicts: map[string]bool{}, restated: map[string][]string{}}
	var err error
	if c.docs, err = pageCap(capDocs, func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return r.Documents.SnapshotDocuments(ctx, key, p)
	}); err != nil {
		return nil, fmt.Errorf("query: capsule docs: %w", err)
	}
	for i := range c.docs {
		c.docByUID[c.docs[i].Doc.String()] = &c.docs[i]
	}
	sc, err := pageCap(capDocs, func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return r.Scores.DocScores(ctx, key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("query: capsule scores: %w", err)
	}
	for _, s := range sc {
		c.scores[s.Doc] = s
	}
	if c.filePaths, err = capsuleFiles(ctx, r, key); err != nil {
		return nil, fmt.Errorf("query: capsule files: %w", err)
	}
	if c.dirs, err = pageCap(capDirectives, func(p store.Page) ([]store.DirectiveRecord, store.Cursor, error) {
		return r.Directives.Directives(ctx, key, store.DirectiveFilter{}, p)
	}); err != nil {
		return nil, fmt.Errorf("query: capsule directives: %w", err)
	}
	eff, err := pageCap(capMembers, func(p store.Page) ([]store.EffectiveDecision, store.Cursor, error) {
		return r.Decisions.Effective(ctx, p)
	})
	if err != nil {
		return nil, fmt.Errorf("query: capsule effective decisions: %w", err)
	}
	for _, e := range eff {
		c.effective[e.Key] = e
	}
	refs, err := pageCap(capFindings, func(p store.Page) ([]store.ClaimRefutation, store.Cursor, error) {
		return r.Claims.Refutations(ctx, key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("query: capsule refutations: %w", err)
	}
	for _, x := range refs {
		if d := c.docByUID[x.Claim.Doc.String()]; d != nil && !slices.Contains(c.restated[x.RefutationID], d.Path.String()) {
			c.restated[x.RefutationID] = append(c.restated[x.RefutationID], d.Path.String())
		}
	}
	if meta.Ledger != nil {
		c.rows = meta.Ledger.Rows()
		for i := range c.rows.Verifications {
			v := c.rows.Verifications[i]
			if v.ActorKind == ledgerview.Human && v.ClaimKey == "" && v.SectionAnchor == "" {
				c.verified[v.DocID] = v
			}
		}
	}
	return c, c.loadFindings(ctx)
}

func (c *CapsuleCorpus) loadFindings(ctx context.Context) error {
	recs, err := pageCap(capFindings, func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return c.r.Findings.Findings(ctx, c.key, store.FindingFilter{Severities: []engine.Severity{engine.Medium, engine.High, engine.Critical}}, p)
	})
	if err != nil {
		return fmt.Errorf("query: capsule findings: %w", err)
	}
	sup, err := pageCap(capFindings, func(p store.Page) ([]store.SuppressionMatch, store.Cursor, error) {
		return c.r.Findings.SuppressionMatches(ctx, c.key, p)
	})
	if err != nil {
		return fmt.Errorf("query: capsule suppressions: %w", err)
	}
	suppressed := map[string]bool{}
	for _, s := range sup {
		suppressed[s.Fingerprint] = true
	}
	aliases, err := pageCap(capFindings, func(p store.Page) ([]store.FingerprintAlias, store.Cursor, error) {
		return c.r.Findings.Aliases(ctx, c.key, p)
	})
	if err != nil {
		return fmt.Errorf("query: capsule aliases: %w", err)
	}
	ledgerFP := map[string]string{}
	for _, a := range aliases {
		ledgerFP[a.Fingerprint] = a.LedgerFingerprint
	}
	for i := range recs {
		f := &recs[i]
		if suppressed[f.Fingerprint] {
			continue
		}
		sf := scopedFinding{rec: *f}
		if c.meta.Ledger != nil {
			fp := cmp.Or(ledgerFP[f.Fingerprint], f.Fingerprint)
			if st, ok := c.meta.Ledger.EffectiveState(fp); ok && st.State != "confirmed" && st.State != "suspected" {
				if st.ActorKind != ledgerview.Companion {
					continue // closed at the Mac: not a known issue
				}
				sf.closed, sf.reason = true, st.Reason
			}
		}
		if f.Rule.String() == "instructions.conflict@1" && f.Subject.Path != "" {
			c.conflicts[f.Subject.Path] = true
		}
		c.findings = append(c.findings, sf)
	}
	return nil
}

// pageCap reads pages until the list ends or limit rows were read.
func pageCap[T any](limit int, list func(store.Page) ([]T, store.Cursor, error)) ([]T, error) {
	var out []T
	page := store.Page{Limit: store.MaxLimit}
	for len(out) < limit {
		rows, next, err := list(page)
		if err != nil {
			return out, err
		}
		out = append(out, rows...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Subsystems lists the subsystems of the snapshot (those not removed), by key.
func (c *CapsuleCorpus) Subsystems(ctx context.Context) ([]store.SubsystemRecord, error) {
	all, err := pageCap(capMembers, func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return c.r.Subsystems.Subsystems(ctx, c.key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("query: capsule subsystems: %w", err)
	}
	return slices.DeleteFunc(all, func(s store.SubsystemRecord) bool { return s.Status == store.SubsystemRemoved }), nil
}

func under(root, p string) bool { return p == root || strings.HasPrefix(p, root+"/") }

func inRoots(roots []string, p string) bool {
	return slices.ContainsFunc(roots, func(r string) bool { return under(r, p) })
}

// Inputs builds the capsule inputs of one subsystem.
func (c *CapsuleCorpus) Inputs(ctx context.Context, sub *store.SubsystemRecord) (capsule.Inputs, error) {
	return c.InputsFor(ctx, sub, nil)
}

// InputsFor builds the capsule inputs of one subsystem as seen from paths (the paths a get_context call named; none
// for the subsystem as a whole): the rules and documents that name those paths come first.
func (c *CapsuleCorpus) InputsFor(ctx context.Context, sub *store.SubsystemRecord, paths []string) (capsule.Inputs, error) {
	in := capsule.Inputs{}
	area := newCapsuleArea(sub, paths)
	named, err := c.mentioners(ctx, area)
	if err != nil {
		return in, err
	}
	members, err := pageCap(capMembers, func(p store.Page) ([]store.MemberRecord, store.Cursor, error) {
		return c.r.Subsystems.Members(ctx, c.key, store.OwnerRef{Kind: store.OwnerSubsystem, Key: sub.Key}, p)
	})
	if err != nil {
		return in, fmt.Errorf("query: capsule members: %w", err)
	}
	var memberDocs []*store.SnapshotDocumentRecord
	inScope := map[string]bool{}
	for i := range members {
		if members[i].MemberKind != store.MemberDoc {
			continue
		}
		if d := c.docByUID[members[i].MemberID]; d != nil {
			memberDocs = append(memberDocs, d)
			inScope[d.Path.String()] = true
		}
	}
	slices.SortFunc(memberDocs, func(a, b *store.SnapshotDocumentRecord) int {
		if x, y := c.scores[a.Doc].Authority, c.scores[b.Doc].Authority; x != y {
			return y - x
		}
		return cmp.Compare(a.Path.String(), b.Path.String())
	})

	in.Sources = c.sources(ctx, sub, area, named, memberDocs)
	in.Refutations = c.refutations(inScope)
	rules, general := c.directives(sub, area)
	if in.Constraints, err = c.constraints(ctx, area, named, memberDocs); err != nil {
		return in, err
	}
	in.Constraints = append(rules, in.Constraints...)
	if err = c.decisionsAndIdeas(ctx, sub, &in); err != nil {
		return in, err
	}
	if in.EntryPoints, err = c.entryPoints(ctx, sub); err != nil {
		return in, err
	}
	in.Directives = general
	in.Findings, in.Identity.OpenHigh = c.issues(sub, inScope)
	if in.RecentChanges, err = c.changes(ctx, memberDocs); err != nil {
		return in, err
	}
	in.Identity.Name = sub.Key
	in.Identity.Roots = sub.RootPaths
	in.Identity.Status = sub.Status
	in.Identity.Docs = len(memberDocs)
	in.Identity.Files = sub.SourceFiles
	in.Identity.Snapshot = c.meta.Snapshot
	in.Identity.AsOf = c.asOf
	return in, nil
}

// sources lists the source of truth and the documents not to trust. A source of truth is a document about this
// part: one that names it (its path names the subsystem), then one that names the area's files directly (as
// docs_for_paths lists), ahead of index pages that link everything and of instruction files (their rules are
// quoted as constraints); authority orders the rest. At most three are listed, each one current and of at least
// the default authority (or the subsystem's canonical document).
func (c *CapsuleCorpus) sources(ctx context.Context, sub *store.SubsystemRecord, a *capsuleArea, named map[string]int, docs []*store.SnapshotDocumentRecord) []capsule.SourceDoc {
	type cand struct {
		d                     *store.SnapshotDocumentRecord
		mention               int
		canon, name, hub, ins bool
	}
	var out []capsule.SourceDoc
	var trusted []cand
	seen := map[string]bool{}
	consider := func(d *store.SnapshotDocumentRecord, member bool) {
		uid := d.Doc.String()
		if seen[uid] {
			return
		}
		seen[uid] = true
		sc := c.scores[d.Doc]
		sd := capsule.SourceDoc{Path: d.Path.String(), Intent: d.Intent, Band: string(sc.Band), Basis: "observed"}
		switch {
		case d.LifecycleBase == "superseded":
			sd.Distrust = "superseded"
			if sub.CanonicalDoc != "" && sub.CanonicalDoc != uid {
				if cd := c.docByUID[sub.CanonicalDoc]; cd != nil {
					sd.ReplacedBy = cd.Path.String()
				}
			}
		case d.LifecycleBase == "archived" || d.LifecycleBase == "historical":
			sd.Distrust = "historical"
		case strings.Contains(d.Intent, "proposal"):
			sd.Distrust = "proposal"
		case d.Intent == "investigation" || d.Intent == "session_notes":
			sd.Distrust = "working notes"
		case sc.Validity == store.ValidityEvidenceBroken:
			sd.Distrust = "evidence broken"
		default:
			if isExampleData(sd.Path) || sc.Authority < store.DefaultAuthority && uid != sub.CanonicalDoc {
				return
			}
			k := cand{d: d, canon: uid == sub.CanonicalDoc, name: a.namedByPath(sd.Path), mention: named[uid], ins: d.Intent == "agent_instructions"}
			if k.name || k.mention > 0 {
				k.hub = c.isHub(ctx, d)
			}
			trusted = append(trusted, k)
			return
		}
		if member {
			out = append(out, sd)
		}
	}
	for _, d := range docs {
		consider(d, true)
	}
	// Documents outside the subsystem that name its files are sources too, never do-not-trust lines.
	var extra []string
	for uid := range named {
		extra = append(extra, uid)
	}
	slices.Sort(extra)
	for _, uid := range extra {
		if d := c.docByUID[uid]; d != nil && d.Status != store.FileTombstone && !d.Content.IsZero() {
			consider(d, false)
		}
	}
	slices.SortStableFunc(trusted, func(x, y cand) int {
		if r := cmp.Or(boolInt(y.canon)-boolInt(x.canon), boolInt(y.name)-boolInt(x.name),
			boolInt(x.hub || x.ins)-boolInt(y.hub || y.ins), y.mention-x.mention); r != 0 {
			return r
		}
		if ax, ay := c.scores[x.d.Doc].Authority, c.scores[y.d.Doc].Authority; ax != ay {
			return ay - ax
		}
		return cmp.Compare(x.d.Path.String(), y.d.Path.String())
	})
	var list []capsule.SourceDoc
	for _, k := range trusted[:min(3, len(trusted))] {
		sd := capsule.SourceDoc{Path: k.d.Path.String(), Intent: k.d.Intent, Band: string(c.scores[k.d.Doc].Band), Basis: "observed"}
		if v, ok := c.verified[k.d.Doc.String()]; ok {
			sd.Verified = time.UnixMilli(v.At).UTC().Format("2006-01-02") + " @ " + short(v.VerifiedCommitOID)
		}
		list = append(list, sd)
	}
	return append(list, out...)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func short(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

// refutations returns the human refutations in force whose subject tokens fall in scope: the subject or the
// object text occurs in a claim of a document of the subsystem, or the source doc is in scope.
func (c *CapsuleCorpus) refutations(inScope map[string]bool) []capsule.Refutation {
	var out []capsule.Refutation
	for i := range c.rows.Refutations {
		r := &c.rows.Refutations[i]
		if r.ActorKind != ledgerview.Human || r.RevokedAt != 0 {
			continue
		}
		var restated []string
		for _, p := range c.restated[r.ID] {
			if inScope[p] {
				restated = append(restated, p)
			}
		}
		if !inScope[c.docPathByID(r.SourceDocID)] && len(restated) == 0 {
			continue
		}
		out = append(out, capsule.Refutation{
			Subject: r.SubjectText, Predicate: r.PredicateText, Object: r.ObjectText, Reason: r.Reason,
			Actor: "you", Date: time.UnixMilli(r.At).UTC().Format("2006-01-02"), Correct: r.CorrectStatement, RestatedIn: restated,
		})
	}
	return out
}

func (c *CapsuleCorpus) docPathByID(id string) string {
	if d := c.docByUID[c.meta.Ledger.Canonical(id)]; d != nil {
		return d.Path.String()
	}
	return ""
}

var constraintKinds = map[string]bool{"number_unit": true, "hex": true, "endpoint": true, "config_key": true, "identifier": true, "version": true}

// constraints returns the supported or verified claims of interface or constant kind that constrain the area. The
// documents that name the area's files are read first, then the subsystem's documents by authority; instruction
// files are left to their rules (directives) and example or fixture documents state no rule of the code. A claim is
// kept only when it is a statement (not a name or a list of names) and it is about the area: it names one of the
// area's paths or its name, or its evidence supports it at a real line of a file in the area. A claim of a
// document that names the area's files, that itself names the area, ranks before the others. "supported" is shown
// only with such a location; a claim without one is quoted without the tag rather than with a false one.
func (c *CapsuleCorpus) constraints(ctx context.Context, a *capsuleArea, named map[string]int, docs []*store.SnapshotDocumentRecord) ([]capsule.Constraint, error) {
	var order []*store.SnapshotDocumentRecord
	seen := map[string]bool{}
	add := func(d *store.SnapshotDocumentRecord) {
		if d == nil || seen[d.Doc.String()] || d.Content.IsZero() || d.Intent == "agent_instructions" || isExampleData(d.Path.String()) {
			return
		}
		seen[d.Doc.String()] = true
		order = append(order, d)
	}
	var first []string
	for uid := range named {
		first = append(first, uid)
	}
	slices.SortFunc(first, func(x, y string) int { return cmp.Or(named[y]-named[x], strings.Compare(x, y)) })
	for _, uid := range first {
		add(c.docByUID[uid])
	}
	for _, d := range docs {
		add(d)
	}
	var out []capsule.Constraint
	for i, d := range order {
		if i >= capClaimDocs || len(out) >= capClaims {
			break
		}
		states, err := pageCap(capClaims, func(p store.Page) ([]store.ClaimStateRecord, store.Cursor, error) {
			return c.r.Claims.States(ctx, c.key, store.ClaimStateFilter{States: []store.ClaimState{store.StateSupported, store.StateVerified}, Doc: d.Doc}, p)
		})
		if err != nil {
			return nil, fmt.Errorf("query: capsule claim states: %w", err)
		}
		if len(states) == 0 {
			continue
		}
		type k struct {
			key string
			ord int
		}
		st := map[k]store.ClaimState{}
		for _, s := range states {
			st[k{s.Claim.ClaimKey, s.Claim.Ordinal}] = s.State
		}
		claims, err := pageCap(capClaims*4, func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
			return c.r.Claims.ClaimsOfDoc(ctx, d.Content, d.Doc, p)
		})
		if err != nil {
			return nil, fmt.Errorf("query: capsule claims: %w", err)
		}
		for j := range claims {
			cl := &claims[j]
			state, ok := st[k{cl.ClaimKey, cl.Ordinal}]
			if !ok || !statesSomething(cl.Text) {
				continue
			}
			var tokens []string
			kind := false
			for _, t := range cl.Tokens {
				tokens = append(tokens, t.Value)
				kind = kind || constraintKinds[t.Kind] || t.Kind == "path" && a.namesPath(t.Value)
			}
			if !kind {
				continue
			}
			ev, _, err := c.r.Claims.Evidence(ctx, c.key, store.ClaimRef{Doc: cl.Doc, ClaimKey: cl.ClaimKey, Ordinal: cl.Ordinal}, store.Page{Limit: store.MaxLimit})
			if err != nil {
				return nil, fmt.Errorf("query: capsule evidence: %w", err)
			}
			about := a.names(cl.Text, tokens)
			loc := a.supportIn(ev)
			if !about && loc == "" {
				continue // about another part of the repository, or "supported" only by sharing words
			}
			con := capsule.Constraint{Text: cl.Text, Source: d.Path.String(), State: string(state), Assertion: string(cl.Assertion),
				Investigation: d.Intent == "investigation", EvidenceLoc: loc, Rank: capsule.RankMined}
			if state == store.StateSupported && loc == "" {
				con.State = ""
			}
			// A statement of a document that names the area's files, naming them itself, ranks first; when the caller
			// named paths, it must name one of those.
			if named[d.Doc.String()] > 0 && about && (len(a.focus) == 0 || a.namesFocus(cl.Text, tokens)) {
				con.Rank = capsule.RankNamed
			}
			for x := range ev {
				if e := &ev[x].Evidence; ev[x].Stance == "supports" && e.StartLine > 0 && !isExampleData(e.Path) && a.holds(e.Path) {
					con.EvidenceRows++
				}
			}
			out = append(out, con)
			if len(out) >= capClaims {
				break
			}
		}
	}
	return out, nil
}

func (c *CapsuleCorpus) decisionsAndIdeas(ctx context.Context, sub *store.SubsystemRecord, in *capsule.Inputs) error {
	ds, err := pageCap(capMembers, func(p store.Page) ([]store.DecisionRecord, store.Cursor, error) {
		return c.r.Decisions.Visible(ctx, c.key, store.DecisionFilter{Subsystem: sub.Key}, p)
	})
	if err != nil {
		return fmt.Errorf("query: capsule decisions: %w", err)
	}
	for i := range ds {
		d := &ds[i]
		status := d.Status
		if e, ok := c.effective[d.Key]; ok && e.Status != "" {
			status = e.Status
		}
		if status != store.DecisionAccepted && status != store.DecisionRejected && status != store.DecisionDeferred {
			continue
		}
		cd := capsule.Decision{Title: d.Title, Status: string(status), Source: srcRef(d.SourcePath, d.SourceLine, d.DecidedCommit)}
		if status != store.DecisionAccepted {
			full, err := c.r.Decisions.Options(ctx, c.key, d.Key)
			if err == nil {
				for _, o := range full {
					if o.Outcome != "chosen" && o.Reason != "" {
						cd.Reason = o.Reason
						break
					}
				}
			}
			cd.Reason = cmp.Or(cd.Reason, d.Rationale)
		}
		in.Decisions = append(in.Decisions, cd)
	}
	ids, err := pageCap(capMembers, func(p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
		return c.r.Decisions.Ideas(ctx, c.key, store.IdeaFilter{Subsystem: sub.Key, Statuses: []store.IdeaStatus{store.IdeaOpenQuestion, store.IdeaDeferred}}, p)
	})
	if err != nil {
		return fmt.Errorf("query: capsule ideas: %w", err)
	}
	for i := range ids {
		in.Questions = append(in.Questions, capsule.Question{Text: cmp.Or(ids[i].Title, ids[i].Summary), Basis: string(ids[i].Basis), Revisit: ids[i].RevisitWhen})
	}
	return nil
}

func srcRef(p string, line int, commit core.ObjectID) string {
	if p == "" {
		return ""
	}
	s := p
	if line > 0 {
		s += fmt.Sprintf(":%d", line)
	}
	if !commit.IsZero() {
		s += " @" + short(commit.String())
	}
	return s
}

// inboundCounter counts the inbound edges of many nodes at once (index.Graph does); a GraphReader without it is
// asked one node at a time.
type inboundCounter interface {
	InboundCounts(ctx context.Context, key store.SnapshotKey, kind engine.NodeKind, ids []string) (map[string]int, error)
}

// entryPointCandidate is a symbol of a subsystem file, before its inbound edges are counted.
type entryPointCandidate struct {
	ep  capsule.EntryPoint
	key string
}

// entryPoints ranks the symbols of the subsystem's first source files by inbound references. The symbols are
// gathered first and their inbound edges counted in one batched read (pf-07: one query per symbol was the busiest
// indexer path); a symbol with no inbound edge is left out, and a count is capped at capInbound as Inbound's page.
func (c *CapsuleCorpus) entryPoints(ctx context.Context, sub *store.SubsystemRecord) ([]capsule.EntryPoint, error) {
	cands := c.entryPointCandidates(ctx, sub)
	if len(cands) == 0 {
		return nil, nil
	}
	counter, ok := c.r.Graph.(inboundCounter)
	if !ok {
		return c.entryPointsOneByOne(ctx, cands), nil
	}
	keys := make([]string, len(cands))
	for i := range cands {
		keys[i] = cands[i].key
	}
	counts, err := counter.InboundCounts(ctx, c.key, engine.NodeSymbol, keys)
	if err != nil {
		return nil, nil //nolint:nilerr // as one Inbound failing drops its symbol, a failed count drops them all
	}
	var out []capsule.EntryPoint
	for i := range cands {
		if n := min(counts[cands[i].key], capInbound); n > 0 {
			ep := cands[i].ep
			ep.Inbound = n
			out = append(out, ep)
		}
	}
	return out, nil
}

// entryPointsOneByOne counts each candidate's inbound edges with its own Inbound read.
func (c *CapsuleCorpus) entryPointsOneByOne(ctx context.Context, cands []entryPointCandidate) []capsule.EntryPoint {
	var out []capsule.EntryPoint
	for i := range cands {
		edges, _, err := c.r.Graph.Inbound(ctx, c.key, engine.Node{Kind: engine.NodeSymbol, ID: cands[i].key}, store.Page{Limit: capInbound})
		if err != nil || len(edges) == 0 {
			continue
		}
		ep := cands[i].ep
		ep.Inbound = len(edges)
		out = append(out, ep)
	}
	return out
}

// entryPointCandidates lists the symbols of the subsystem's first capSymbolFiles source files, in file order.
func (c *CapsuleCorpus) entryPointCandidates(ctx context.Context, sub *store.SubsystemRecord) []entryPointCandidate {
	var out []entryPointCandidate
	nFiles := 0
	for i := range c.filePaths {
		f := &c.filePaths[i]
		if f.Content.IsZero() || f.Kind == store.FileKnowledge || !inRoots(sub.RootPaths, f.Path.String()) {
			continue
		}
		if nFiles++; nFiles > capSymbolFiles {
			break
		}
		syms, _, err := c.r.Contents.Symbols(ctx, f.Content, store.Page{Limit: capSymbols})
		if err != nil {
			continue // a content without symbols is not an error of the capsule
		}
		for _, s := range syms {
			out = append(out, entryPointCandidate{
				ep:  capsule.EntryPoint{Name: cmp.Or(s.QualifiedName, s.Name), Path: f.Path.String(), Line: s.StartLine},
				key: contract.SymbolKey(f.Path, s.QualifiedName, s.SignatureHash, false),
			})
		}
	}
	return out
}

// directives splits the directives of instruction files that apply to the subsystem (the file sits at or above a
// root, or the directive's scope overlaps one) into the rules that name the area, which are its constraints and
// come first, and the general instructions, listed in their own section. A repository-wide rule is not a
// constraint of every part it happens to apply to.
func (c *CapsuleCorpus) directives(sub *store.SubsystemRecord, a *capsuleArea) (rules []capsule.Constraint, general []capsule.Directive) {
	for i := range c.dirs {
		d := &c.dirs[i]
		doc := c.docByUID[d.Doc.String()]
		if doc == nil || d.Modality == store.ModalityInfo || !DirectiveApplies(d.ScopeGlob, doc.Path.String(), sub.RootPaths) {
			continue
		}
		if a.names(d.Text, d.SubjectTokens) {
			src := doc.Path.String()
			if d.Line > 0 {
				src += fmt.Sprintf(":%d", d.Line)
			}
			rules = append(rules, capsule.Constraint{Text: d.Text, Source: src, Rule: true, Rank: capsule.RankRule})
			continue
		}
		general = append(general, capsule.Directive{Path: doc.Path.String(), Text: d.Text, Modality: d.Modality, Conflict: c.conflicts[doc.Path.String()]})
	}
	rank := func(m string) int {
		switch m {
		case store.ModalityMust, store.ModalityMustNot:
			return 0
		}
		return 1
	}
	slices.SortStableFunc(general, func(a, b capsule.Directive) int { return rank(a.Modality) - rank(b.Modality) })
	if len(general) > maxDirectives {
		general = general[:maxDirectives]
	}
	// The rules that name a path asked about come before the rules of the rest of the area, each in file order.
	slices.SortStableFunc(rules, func(x, y capsule.Constraint) int {
		return boolInt(!a.namesFocus(x.Text, nil)) - boolInt(!a.namesFocus(y.Text, nil))
	})
	if len(rules) > maxDirectives {
		rules = rules[:maxDirectives]
	}
	return rules, general
}

// issues returns the open findings of severity medium or higher in scope, high first, and how many are high or
// critical.
func (c *CapsuleCorpus) issues(sub *store.SubsystemRecord, inScope map[string]bool) (list []capsule.Finding, high int) {
	sev := func(s engine.Severity) int {
		switch s {
		case engine.Critical:
			return 0
		case engine.High:
			return 1
		}
		return 2
	}
	var sel []scopedFinding
	for i := range c.findings {
		f := &c.findings[i]
		p := f.rec.Subject.Path
		if p != "" && (inRoots(sub.RootPaths, p) || inScope[p]) {
			sel = append(sel, *f)
		}
	}
	slices.SortStableFunc(sel, func(a, b scopedFinding) int { return sev(a.rec.Severity) - sev(b.rec.Severity) })
	for i := range sel {
		f := &sel[i]
		if !f.closed && sev(f.rec.Severity) < 2 {
			high++
		}
		list = append(list, capsule.Finding{Title: f.rec.Title, Severity: string(f.rec.Severity), Basis: string(f.rec.Basis),
			Path: f.rec.Subject.Path, ClosedViaCompanion: f.closed, Reason: f.reason})
	}
	return list, high
}

// changes lists the newest changes of the subsystem's documents: each document's last-changing commit, newest
// first. It reads one commit per document (capped), never the history.
func (c *CapsuleCorpus) changes(ctx context.Context, docs []*store.SnapshotDocumentRecord) ([]capsule.Change, error) {
	type ch struct {
		c capsule.Change
		t time.Time
	}
	var all []ch
	for i, d := range docs {
		if i >= capChangeDocs {
			break
		}
		if d.LastChanged.IsZero() {
			continue
		}
		sc, err := c.r.Index.Commit(ctx, d.LastChanged)
		if err != nil {
			continue
		}
		all = append(all, ch{capsule.Change{Ref: short(d.LastChanged.String()), Date: sc.Commit.CommittedAt.UTC().Format("2006-01-02"), Path: d.Path.String()}, sc.Commit.CommittedAt})
	}
	slices.SortStableFunc(all, func(a, b ch) int { return b.t.Compare(a.t) })
	var out []capsule.Change
	for i := 0; i < len(all) && i < maxChanges; i++ {
		out = append(out, all[i].c)
	}
	return out, nil
}

// capsuleFiles returns the files the snapshot shows, at most capFiles. A checked-out copy stores only what differs
// from the default branch, so its own rows are not its tree: the overlay reader gives the whole tree.
func capsuleFiles(ctx context.Context, r *CapsuleReaders, key store.SnapshotKey) ([]store.SnapshotFile, error) {
	if r.Overlays == nil {
		return pageCap(capFiles, func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
			return r.Index.SnapshotFiles(ctx, key, p)
		})
	}
	var out []store.SnapshotFile
	for f, err := range r.Overlays.EffectiveFiles(ctx, key) {
		if err != nil {
			return nil, err
		}
		if out = append(out, f); len(out) == capFiles {
			break
		}
	}
	return out, nil
}
