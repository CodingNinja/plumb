package lists

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core/attribution"
	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/rules"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// The snapshot table behind the Systems list and page (decisions/b2-24-system-page.md): what every system's facts
// are computed from, read once per (repository, snapshot, generation, L2 run) and kept for the last few snapshots.
// Every read is capped (S10), so a huge repository costs one bounded read per cache entry, not one per request.
const (
	factsCached     = 4     // snapshot tables kept
	factsDocs       = 50000 // documents and doc scores read
	factsFindings   = 0     // findings read: no cap (0), because every one is judged open or not and counted; a cap under-counted
	factsDirectives = 20000 // directives read
	factsEffective  = 5000  // effective decisions read
	factsClusters   = 20000 // topic clusters read
	competingCap    = 20    // competitors and supersedes listed
	claimDocs       = 30    // member documents whose claims are checked
	claimsCap       = 40    // claims at risk listed
	activityDocs    = 40    // member documents whose revisions are read
	activityRevs    = 30    // revisions read per document
	activityDays    = 14    // days of the activity sparkline
	recentCap       = 10    // recent changes listed
	codeCap         = 8     // entry points listed
	instructionsCap = 50    // instruction files listed
	nonFactsCap     = 20    // known non-facts listed
	dayLen          = 24 * time.Hour
)

// indexFiler is what a repository offers to open stores over its index database (the daemon's RepoRuntime).
type indexFiler interface{ IndexFile() *files.IndexFile }

// snapTable is one snapshot's documents, scores, clusters, open findings, directives and effective decisions.
type snapTable struct {
	key       store.SnapshotKey
	asOf      time.Time
	scored    bool // an L2 pass ran: scores, clusters and findings are real, not defaults
	readers   *query.CapsuleReaders
	views     store.ViewReader
	ledger    *ledgerview.Snapshot
	docs      map[string]*store.SnapshotDocumentRecord
	scores    map[string]*store.DocScoreRecord
	clusterOf map[string][]*store.TopicCluster // doc uid -> the clusters it is in
	findings  []store.FindingRecord            // open, every severity (checks.off is applied per request)
	conflicts map[string]bool                  // instruction files with a conflict finding
	dirs      []store.DirectiveRecord
	effective map[string]store.EffectiveDecision
	verified  map[string]ledgerview.Verification // doc uid -> a person's whole-document verification

	mu      sync.Mutex // guards systems
	systems map[string]*systemFacts
	cmu     sync.Mutex // guards inputs and corpus (loading the corpus is slow; the list does not wait for it)
	inputs  map[string]*capsuleInputs
	corpus  *query.CapsuleCorpus
}

type factsKey struct {
	repo string
	snap store.SnapshotKey
}

type factsEntry struct {
	key factsKey
	gen int64
	run store.RunMeta
	t   *snapTable
}

// factsCache keeps the last few snapshot tables, most recently used last.
type factsCache struct {
	mu      sync.Mutex
	entries []*factsEntry
}

var systemFactsCache factsCache

var errNoIndexFile = errors.New("lists: the repository does not expose its index database")

// tableOf returns the snapshot table of snap, read now if the cached one is of another generation or L2 run. It
// fails with errNoIndexFile when the repository has no index database to read (a test fake): callers then serve
// the rows without facts.
func (c *factsCache) tableOf(ctx context.Context, call *kit.Call, r kit.Repo, snap *store.Snapshot) (*snapTable, error) {
	f, ok := kit.As[indexFiler](r)
	if !ok || f.IndexFile() == nil {
		return nil, errNoIndexFile
	}
	db := f.IndexFile().DB()
	scores, err := recindex.NewScores(db, r.ID().String())
	if err != nil {
		return nil, err
	}
	run, err := scores.RunMeta(ctx, snap.Key)
	scored := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	key := factsKey{repo: r.ID().String(), snap: snap.Key}
	c.mu.Lock()
	for i, e := range c.entries {
		if e.key == key && e.gen == snap.Generation && e.run == run {
			c.entries = append(append(c.entries[:i:i], c.entries[i+1:]...), e)
			c.mu.Unlock()
			return e.t, nil
		}
	}
	c.mu.Unlock()
	t, err := loadTable(ctx, call, r, snap.Key, run, scored)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := c.entries[:0]
	for _, e := range c.entries {
		if e.key != key {
			kept = append(kept, e)
		}
	}
	c.entries = append(kept, &factsEntry{key: key, gen: snap.Generation, run: run, t: t})
	if len(c.entries) > factsCached {
		c.entries = c.entries[len(c.entries)-factsCached:]
	}
	return t, nil
}

// loadTable reads the snapshot-wide inputs of every system's facts.
func loadTable(ctx context.Context, call *kit.Call, r kit.Repo, key store.SnapshotKey, run store.RunMeta, scored bool) (*snapTable, error) {
	db := r.(indexFiler).IndexFile().DB()
	readers, err := query.OpenCapsuleReaders(db, r.ID())
	if err != nil {
		return nil, err
	}
	views, err := recindex.NewViews(db, r.ID().String())
	if err != nil {
		return nil, err
	}
	t := &snapTable{
		key: key, asOf: run.AsOf, scored: scored, readers: readers, views: views,
		docs: map[string]*store.SnapshotDocumentRecord{}, scores: map[string]*store.DocScoreRecord{},
		clusterOf: map[string][]*store.TopicCluster{}, conflicts: map[string]bool{}, effective: map[string]store.EffectiveDecision{},
		verified: map[string]ledgerview.Verification{}, systems: map[string]*systemFacts{}, inputs: map[string]*capsuleInputs{},
	}
	if !scored {
		t.asOf = call.Runtime.Clock().Now().UTC()
	}
	if lr, ok := kit.As[store.LedgerSnapshotReader](call.Runtime.Ledger()); ok {
		if t.ledger, err = lr.Snapshot(ctx, r.ID()); err != nil {
			return nil, err
		}
		rows := t.ledger.Rows()
		for i := range rows.Verifications {
			v := rows.Verifications[i]
			if v.ActorKind == ledgerview.Human && v.ClaimKey == "" && v.SectionAnchor == "" && v.At >= t.verified[v.DocID].At {
				t.verified[v.DocID] = v
			}
		}
	}
	docs, err := capped(factsDocs, func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return readers.Documents.SnapshotDocuments(ctx, key, p)
	})
	if err != nil {
		return nil, err
	}
	for i := range docs {
		t.docs[docs[i].Doc.String()] = &docs[i]
	}
	if scored {
		if err := t.loadScored(ctx); err != nil {
			return nil, err
		}
	}
	if t.dirs, err = capped(factsDirectives, func(p store.Page) ([]store.DirectiveRecord, store.Cursor, error) {
		return readers.Directives.Directives(ctx, key, store.DirectiveFilter{}, p)
	}); err != nil {
		return nil, err
	}
	eff, err := capped(factsEffective, func(p store.Page) ([]store.EffectiveDecision, store.Cursor, error) {
		return readers.Decisions.Effective(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	for _, e := range eff {
		t.effective[e.Key] = e
	}
	return t, nil
}

// loadScored reads what only an L2 pass writes: doc scores, topic clusters and open findings.
func (t *snapTable) loadScored(ctx context.Context) error {
	r := t.readers
	sc, err := capped(factsDocs, func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return r.Scores.DocScores(ctx, t.key, p)
	})
	if err != nil {
		return err
	}
	for i := range sc {
		t.scores[sc[i].Doc.String()] = &sc[i]
	}
	clusters, err := capped(factsClusters, func(p store.Page) ([]store.TopicCluster, store.Cursor, error) {
		return r.Scores.TopicClusters(ctx, t.key, p)
	})
	if err != nil {
		return err
	}
	for i := range clusters {
		for _, m := range clusters[i].Members {
			t.clusterOf[m.Doc.String()] = append(t.clusterOf[m.Doc.String()], &clusters[i])
		}
	}
	return t.loadFindings(ctx)
}

// loadFindings keeps the open findings of every severity, the same ones the Findings list counts: the state is the
// one service/findings.effectiveOf gives (the ledger's newest human or companion row wins over the default state
// unless it asked to reopen on change and the evidence changed; a suppression match settles a finding with no ledger
// row), and only a confirmed or suspected finding is open. A turned-off check (checks.off) is left out later, per
// request, because this table is cached per snapshot (see openCount).
func (t *snapTable) loadFindings(ctx context.Context) error {
	r := t.readers.Findings
	recs, err := capped(factsFindings, func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return r.Findings(ctx, t.key, store.FindingFilter{}, p)
	})
	if err != nil {
		return err
	}
	sup, err := capped(factsFindings, func(p store.Page) ([]store.SuppressionMatch, store.Cursor, error) {
		return r.SuppressionMatches(ctx, t.key, p)
	})
	if err != nil {
		return err
	}
	suppressed := map[string]bool{}
	for _, s := range sup {
		suppressed[s.Fingerprint] = true
	}
	aliases, err := capped(factsFindings, func(p store.Page) ([]store.FingerprintAlias, store.Cursor, error) {
		return r.Aliases(ctx, t.key, p)
	})
	if err != nil {
		return err
	}
	ledgerFP := map[string]string{}
	for _, a := range aliases {
		ledgerFP[a.Fingerprint] = a.LedgerFingerprint
	}
	for i := range recs {
		f := &recs[i]
		if f.Rule.String() == "instructions.conflict@1" && f.Subject.Path != "" {
			t.conflicts[f.Subject.Path] = true
		}
		if !t.open(f, suppressed[f.Fingerprint], cmp.Or(ledgerFP[f.Fingerprint], f.Fingerprint)) {
			continue
		}
		t.findings = append(t.findings, *f)
	}
	return nil
}

// open reports whether the finding is still open (confirmed or suspected) the way the Findings list decides it.
func (t *snapTable) open(f *store.FindingRecord, suppressed bool, ledgerFP string) bool {
	state := f.DefaultState
	humanSet := false
	if t.ledger != nil {
		if row, ok := t.ledger.EffectiveState(ledgerFP); ok && !(row.ReopenOnChange && row.EvidenceHash != "" && row.EvidenceHash != f.EvidenceHash) {
			state, humanSet = row.State, true
		}
	}
	if suppressed && !humanSet {
		return false
	}
	return state == "confirmed" || state == "suspected"
}

// capped reads pages until the list ends or limit rows were read (limit 0 reads them all).
func capped[T any](limit int, list func(store.Page) ([]T, store.Cursor, error)) ([]T, error) {
	var out []T
	page := store.Page{Limit: store.MaxLimit}
	for limit <= 0 || len(out) < limit {
		rows, next, err := list(page)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// systemFacts are the list's facts of one system, computed from its members and the snapshot table.
type systemFacts struct {
	members   []*store.SnapshotDocumentRecord // member documents present in the snapshot, nearest first
	tier      map[string]string               // doc uid -> member tier
	sot       *sourceFacts
	sotNote   string // why there is no source of truth although a document was the best match ("not sure"); else empty
	band      string
	hits      []*store.FindingRecord // the snapshot's open findings about the system (before checks.off is applied)
	changed7d int
}

// openCount is how many of the system's open findings the Findings list would show: a finding of a check the user
// turned off (checks.off) is left out by the same rule as the findings view (rules.IsOff), so Systems, Findings and
// Today agree. The snapshot table is cached, so the switch is applied here, per request, never stored in it.
func (f *systemFacts) openCount(off []string) int { return openCount(f.hits, off) }

// openCount counts recs minus those of a turned-off check.
func openCount(recs []*store.FindingRecord, off []string) int {
	n := 0
	for _, r := range recs {
		if !rules.IsOff(off, r.Rule.Name()) {
			n++
		}
	}
	return n
}

// sourceFacts is the system's source of truth and what competes with it.
type sourceFacts struct {
	doc        *store.SnapshotDocumentRecord
	verified   bool
	chosen     bool // a person chose it (chosenSource)
	competing  []*store.SnapshotDocumentRecord
	supersedes []*store.SnapshotDocumentRecord
}

func (t *snapTable) authority(uid string) int {
	if s := t.scores[uid]; s != nil {
		return s.Authority
	}
	return store.DefaultAuthority
}

func under(root, p string) bool {
	return root == "" || root == "." || p == root || strings.HasPrefix(p, root+"/")
}

func inRoots(roots []string, p string) bool {
	return slices.ContainsFunc(roots, func(r string) bool { return under(r, p) })
}

// factsOf returns the facts of rec, computing them on first use.
func (t *snapTable) factsOf(ctx context.Context, sr store.SubsystemReader, rec *store.SubsystemRecord) (*systemFacts, error) {
	t.mu.Lock()
	f := t.systems[rec.Key]
	t.mu.Unlock()
	if f != nil {
		return f, nil
	}
	members, err := capped(memberScan, func(p store.Page) ([]store.MemberRecord, store.Cursor, error) {
		return sr.Members(ctx, t.key, store.OwnerRef{Kind: store.OwnerSubsystem, Key: rec.Key}, p)
	})
	if err != nil {
		return nil, err
	}
	f = &systemFacts{tier: map[string]string{}}
	weight := map[string]float64{}
	for i := range members {
		m := &members[i]
		if m.MemberKind != store.MemberDoc {
			continue
		}
		if d := t.docs[m.MemberID]; d != nil {
			f.members = append(f.members, d)
			f.tier[m.MemberID] = m.Tier
			weight[m.MemberID] = m.Weight
		}
	}
	slices.SortStableFunc(f.members, func(a, b *store.SnapshotDocumentRecord) int {
		ua, ub := a.Doc.String(), b.Doc.String()
		return cmp.Or(cmp.Compare(tierRank(f.tier[ua]), tierRank(f.tier[ub])), -cmp.Compare(weight[ua], weight[ub]), cmp.Compare(a.Path.String(), b.Path.String()))
	})
	f.sot, f.sotNote = t.sourceOf(rec, f)
	f.band = t.bandOf(f)
	paths := map[string]bool{}
	for _, d := range f.members {
		paths[d.Path.String()] = true
		if s := t.scores[d.Doc.String()]; s != nil && s.BaselineKind == store.BaselineLastChange && s.AgeDays < 7 {
			f.changed7d++
		}
	}
	for i := range t.findings {
		if p := t.findings[i].Subject.Path; p != "" && (inRoots(rec.RootPaths, p) || paths[p]) {
			f.hits = append(f.hits, &t.findings[i])
		}
	}
	t.mu.Lock()
	t.systems[rec.Key] = f
	t.mu.Unlock()
	return f, nil
}

// trusted reports whether a document may be a source of truth: not superseded, historical, a proposal, working
// notes, or with broken evidence (the capsule's rule, engines/capsule).
func (t *snapTable) trusted(d *store.SnapshotDocumentRecord) bool {
	switch {
	case d.LifecycleBase == "superseded", d.LifecycleBase == "archived", d.LifecycleBase == "historical":
		return false
	case strings.Contains(d.Intent, "proposal"), d.Intent == "investigation", d.Intent == "session_notes":
		return false
	}
	s := t.scores[d.Doc.String()]
	return s == nil || s.Validity != store.ValidityEvidenceBroken
}

// sourceOf picks the source of truth: the canonical document of a topic cluster among the members, the one with the
// highest authority; without one, the trusted member with the highest authority at or above the default (only when
// an L2 pass scored them). A contested cluster's other members compete with it.
//
// The best match is then put to the shared rule (decideSource): a document outside the system's folders and not
// named for it, or one that barely beats its rival, is not shown as the source of truth. The second result is the
// plain-words reason then; the first is nil.
func (t *snapTable) sourceOf(rec *store.SubsystemRecord, f *systemFacts) (*sourceFacts, string) {
	if s, note, ok := t.chosenSource(rec); ok {
		return s, note // a person's choice wins outright (.plumb/curation.json)
	}
	if !t.scored {
		return nil, ""
	}
	in := map[string]*store.SnapshotDocumentRecord{}
	for _, d := range f.members {
		in[d.Doc.String()] = d
	}
	var best *store.SnapshotDocumentRecord
	var cluster *store.TopicCluster
	consider := func(d *store.SnapshotDocumentRecord, c *store.TopicCluster) {
		if best == nil || t.authority(d.Doc.String()) > t.authority(best.Doc.String()) {
			best, cluster = d, c
		}
	}
	if rec.CanonicalDoc != "" && in[rec.CanonicalDoc] != nil {
		consider(in[rec.CanonicalDoc], nil)
	}
	for _, d := range f.members {
		for _, c := range t.clusterOf[d.Doc.String()] {
			if c.Canonical.String() == d.Doc.String() {
				consider(d, c)
			}
		}
	}
	fallback := false
	if best == nil {
		fallback = true
		for _, d := range f.members {
			if t.trusted(d) && t.authority(d.Doc.String()) >= store.DefaultAuthority && (best == nil || t.authority(d.Doc.String()) > t.authority(best.Doc.String())) {
				best = d
			}
		}
	}
	if best == nil {
		return nil, ""
	}
	gap := -1
	switch {
	case cluster != nil && cluster.AuthorityGap != nil:
		gap = *cluster.AuthorityGap
	case fallback:
		for _, d := range f.members {
			if d != best && t.trusted(d) && t.authority(d.Doc.String()) >= store.DefaultAuthority {
				g := t.authority(best.Doc.String()) - t.authority(d.Doc.String())
				if gap < 0 || g < gap {
					gap = g
				}
			}
		}
	}
	sys, sd := sureSystemOf(rec), sureDocOf(best)
	if dec := decideSource(sys, sd, gap); dec.Verdict != attribution.Show {
		return nil, notSureSource(sys, sd, dec)
	}
	s := &sourceFacts{doc: best}
	_, s.verified = t.verified[best.Doc.String()]
	if cluster != nil {
		for _, m := range cluster.Members {
			d := t.docs[m.Doc.String()]
			if d == nil || d == best {
				continue
			}
			switch {
			case m.Role == store.RoleSupersededCandidate || d.LifecycleBase == "superseded":
				if len(s.supersedes) < competingCap {
					s.supersedes = append(s.supersedes, d)
				}
			case cluster.IsContested && t.trusted(d):
				s.competing = append(s.competing, d)
			}
		}
		slices.SortStableFunc(s.competing, func(a, b *store.SnapshotDocumentRecord) int {
			return cmp.Or(-cmp.Compare(t.authority(a.Doc.String()), t.authority(b.Doc.String())), cmp.Compare(a.Path.String(), b.Path.String()))
		})
		if len(s.competing) > competingCap {
			s.competing = s.competing[:competingCap]
		}
	}
	return s, ""
}

func sureSystemOf(rec *store.SubsystemRecord) sureSystem {
	return sureSystem{key: rec.Key, title: rec.Title, roots: rec.RootPaths}
}

func sureDocOf(d *store.SnapshotDocumentRecord) sureDoc {
	return sureDoc{uid: d.Doc.String(), path: d.Path.String(), intent: d.Intent}
}

// bandRank orders the bands from best to worst; unknown and exempt are not ranked.
func bandRank(b store.FreshnessBand) int {
	switch b {
	case store.BandFresh:
		return 1
	case store.BandDrifting:
		return 2
	case store.BandStale:
		return 3
	}
	return 0
}

// bandOf is the system's freshness: its source of truth's band, else the worst band of its direct documents, else
// unknown. Empty before an L2 pass.
func (t *snapTable) bandOf(f *systemFacts) string {
	if !t.scored {
		return ""
	}
	if f.sot != nil {
		if s := t.scores[f.sot.doc.Doc.String()]; s != nil {
			return string(s.Band)
		}
	}
	worst := store.BandUnknown
	for _, d := range f.members {
		if f.tier[d.Doc.String()] != "direct" {
			continue
		}
		if s := t.scores[d.Doc.String()]; s != nil && bandRank(s.Band) > bandRank(worst) {
			worst = s.Band
		}
	}
	return string(worst)
}

// sourceState is the list's word for the source of truth.
func (s *sourceFacts) state() string {
	switch {
	case s == nil:
		return "none"
	case len(s.competing) > 0:
		return "competing"
	case s.verified:
		return "verified"
	}
	return "inferred"
}

// capsuleInputs are the capsule engine's inputs of one system, built once per table (entry points read symbols and
// graph edges, so they are not rebuilt per request).
type capsuleInputs struct {
	in  capsule.Inputs
	err error
}

// inputsOf returns the capsule inputs of rec. The corpus is loaded on first use, once per table.
func (t *snapTable) inputsOf(ctx context.Context, rec *store.SubsystemRecord, label string) (*capsule.Inputs, error) {
	t.cmu.Lock()
	defer t.cmu.Unlock()
	if ci := t.inputs[rec.Key]; ci != nil {
		return &ci.in, ci.err
	}
	if t.corpus == nil {
		c, err := query.LoadCapsuleCorpus(ctx, t.readers, t.key, query.CapsuleMeta{Snapshot: label, AsOf: t.asOf, Ledger: t.ledger})
		if err != nil {
			return nil, err
		}
		t.corpus = c
	}
	in, err := t.corpus.Inputs(ctx, rec)
	t.inputs[rec.Key] = &capsuleInputs{in: in, err: err}
	return &t.inputs[rec.Key].in, err
}

// instructionFiles lists the instruction files whose rules apply in rec (the capsule's rule: the file sits at or
// above a root, or a directive is scoped inside it), with how many rules apply and whether Plumb found a conflict.
func (t *snapTable) instructionFiles(rec *store.SubsystemRecord) []instructionFile {
	by := map[string]*instructionFile{}
	var order []string
	for i := range t.dirs {
		d := &t.dirs[i]
		doc := t.docs[d.Doc.String()]
		if doc == nil || d.Modality == store.ModalityInfo || !query.DirectiveApplies(d.ScopeGlob, doc.Path.String(), rec.RootPaths) {
			continue
		}
		p := doc.Path.String()
		f := by[p]
		if f == nil {
			f = &instructionFile{doc: doc, conflicts: t.conflicts[p]}
			by[p] = f
			order = append(order, p)
		}
		f.rules++
	}
	slices.Sort(order)
	out := make([]instructionFile, 0, len(order))
	for _, p := range order {
		if len(out) == instructionsCap {
			break
		}
		out = append(out, *by[p])
	}
	return out
}

type instructionFile struct {
	doc       *store.SnapshotDocumentRecord
	rules     int
	conflicts bool
}

// docUID is a document's uid as the wire sends it.
func docUID(d *store.SnapshotDocumentRecord) string { return d.Doc.String() }
