package derive

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/claims"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/epistemic"
	mdclaims "plumb.app/backend/internal/markdown/claims"
	"plumb.app/backend/internal/markdown/lang"
	"plumb.app/backend/internal/markdown/parse"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() { Register(claimsEngine{}) }

// claimsEngine is the L1 claims engine (APP_DESIGN §10.9; engines/claims and engines/epistemic): it writes the claim
// rows of every dirty knowledge document from the adapter's claim candidates (Env.Extractor.Output, never a second
// extraction), and in the default snapshot the repository's epistemic vocabulary from the label occurrences of every
// document. Decisions: decisions/m5-07-claims-adapter.md.
//
// Claim rows are content-addressed per (content, doc): a document whose content did not change keeps its rows, so
// only the dirty set is re-derived, plus, when the adopted label set changes, every document that carries a label
// (adoption is repository-wide, so a label adopted because of one document changes the strength of claims in
// another). The vocabulary belongs to the repository, not to a snapshot: only the default snapshot writes it, and
// the others apply the stored one.
type claimsEngine struct{}

// claimsDocBatch is how many documents one ClaimStore.Update replaces, so a full run of a large repository is
// written in bounded units instead of one transaction holding every claim.
const claimsDocBatch = 256

// Spec implements Engine.
func (claimsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "claims", Pack: engine.PackCore, Version: 2, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "contents.doc_language",
		},
		Writes: []engine.Column{
			"claims.content_id", "claims.doc_id", "claims.section_ordinal", "claims.claim_key",
			"claims.value_signature", "claims.text", "claims.checkable_tokens", "claims.assertion", "claims.hedge_cues",
			"claims.start_byte", "claims.end_byte", "claims.quote_prefix", "claims.quote_suffix",
			"claims.assertion_source", "claims.epistemic_label", "claims.subject_norm", "claims.predicate_norm",
			"claims.object_norm", "claims.pattern_key", "claims.extractor", "claims.basis",
			"epistemic_vocab.repo_id", "epistemic_vocab.label", "epistemic_vocab.maps_to",
			"epistemic_vocab.occurrences", "epistemic_vocab.doc_count", "epistemic_vocab.adopted",
			"epistemic_vocab.examples",
		},
		Rules: claims.RuleIDs(),
	}
}

// Run implements Engine.
func (claimsEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Extractor == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: claims needs the Documents store, the Extractor and the index database", ErrInput)
	}
	cs, err := recindex.NewClaims(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("claims: store: %w", err)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("claims: documents: %w", err)
	}
	slices.SortFunc(snap, func(a, b store.SnapshotDocumentRecord) int { return a.Doc.Compare(b.Doc) })

	stored, err := pageAll(func(p store.Page) ([]store.VocabRecord, store.Cursor, error) {
		return cs.Vocab(ctx, env.RepoID, p)
	})
	if err != nil {
		return fmt.Errorf("claims: vocabulary: %w", err)
	}
	vocab := vocabFromRecords(stored)
	relabel := false
	var newVocab []epistemic.Vocab
	labelled := map[core.DocUID]bool{}
	isDefault := env.Key == env.Default
	if isDefault {
		occ, err := claimLabelOccurrences(ctx, env, snap, labelled)
		if err != nil {
			return err
		}
		newVocab = epistemic.Adopt(occ)
		relabel = !slices.Equal(adoptedSet(vocab), adoptedSet(newVocab))
		vocab = newVocab
	}

	var batch []claimDocRows
	flush := func(withVocab bool) error {
		if len(batch) == 0 && !withVocab {
			return nil
		}
		err := cs.Update(ctx, func(tx store.ClaimTx) error {
			for i := range batch {
				if err := tx.ReplaceDocClaims(batch[i].content, batch[i].doc, slices.Values(batch[i].rows)); err != nil {
					return err
				}
			}
			if withVocab {
				return tx.ReplaceVocab(env.RepoID, vocabRecords(newVocab))
			}
			return nil
		})
		batch = batch[:0]
		if err != nil {
			return fmt.Errorf("claims: write: %w", err)
		}
		return nil
	}
	for i := range snap {
		d := &snap[i]
		if !env.Dirty.HasDoc(d.Doc) && !(relabel && labelled[d.Doc]) {
			continue
		}
		rows, ok, err := claimRowsOf(ctx, env, d, vocab)
		if err != nil {
			return err
		}
		if !ok {
			continue // not readable now: keep the rows it has
		}
		same, err := storedClaimsEqual(ctx, cs, d, rows)
		if err != nil {
			return err
		}
		if same {
			continue // shared with another snapshot and unchanged: rewriting would drop that snapshot's L2 rows
		}
		batch = append(batch, claimDocRows{content: d.Content, doc: d.Doc, rows: rows})
		if len(batch) >= claimsDocBatch {
			if err := flush(false); err != nil {
				return err
			}
		}
	}
	return flush(isDefault)
}

// storedClaimsEqual reports whether the stored claim rows of d's (content, doc) pair are exactly rows.
//
// Claim rows are content-addressed and shared by every snapshot that holds the pair (the default branch and a
// worktree copy of it, say). Replacing them deletes and re-inserts them under new ids, and the L2 rows that point at
// a claim id (claim_refutations, claim_states, claim_evidence) cascade away with the old ones, in every snapshot.
// So a pair whose rows did not change is not rewritten: a cold pass of a second snapshot must not wipe the refutation
// matches the first snapshot's L2 recorded (invariant 17, decisions/fp-27b-restated-claims.md).
func storedClaimsEqual(ctx context.Context, cs *recindex.Claims, d *store.SnapshotDocumentRecord, rows []store.ClaimRecord) (bool, error) {
	stored, _, err := cs.ClaimsOfDoc(ctx, d.Content, d.Doc, store.Page{Limit: store.MaxLimit})
	if err != nil {
		return false, fmt.Errorf("claims: %s: stored claims: %w", d.Path, err)
	}
	if len(stored) != len(rows) || len(rows) >= store.MaxLimit { // a full page may not be all of them: rewrite
		return false, nil
	}
	byStart := func(a, b store.ClaimRecord) int {
		return cmp.Or(cmp.Compare(a.StartByte, b.StartByte), strings.Compare(a.ClaimKey, b.ClaimKey))
	}
	want := slices.Clone(rows)
	slices.SortFunc(want, byStart)
	slices.SortFunc(stored, byStart)
	return slices.EqualFunc(stored, want, func(a, b store.ClaimRecord) bool {
		return reflect.DeepEqual(comparableClaim(a), comparableClaim(b))
	}), nil
}

// comparableClaim drops what a stored row fills in on read (doc, content, ordinal) and the nil/empty slice
// difference, so a row built now compares equal to the same row read back.
func comparableClaim(c store.ClaimRecord) store.ClaimRecord {
	c.Doc, c.Content, c.Ordinal = core.DocUID{}, core.ContentOID{}, 0
	if len(c.Tokens) == 0 {
		c.Tokens = nil
	}
	if len(c.HedgeCues) == 0 {
		c.HedgeCues = nil
	}
	return c
}

// claimDocRows are the claim rows of one (content, doc) pair.
type claimDocRows struct {
	content core.ContentOID
	doc     core.DocUID
	rows    []store.ClaimRecord
}

// claimRowsOf builds the claim rows of one snapshot document; ok is false when its content is not readable.
// A document whose intent is not a claims intent, or that is not in English, gets no rows (§10.9, §10.17).
func claimRowsOf(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord, vocab []epistemic.Vocab) ([]store.ClaimRecord, bool, error) {
	if !slices.Contains(claims.ExtractIntents, d.Intent) {
		return nil, true, nil
	}
	out, avail, err := docOutput(ctx, env, d)
	if err != nil {
		return nil, false, fmt.Errorf("claims: %s: adapter output: %w", d.Path, err)
	}
	if avail != repo.Present {
		return nil, false, nil
	}
	if !claims.Eligible(d.Intent, out.Content.Language) || len(out.Claims) == 0 {
		return nil, true, nil
	}
	spec := claims.SpeculationSections(out.Sections)
	var labels *claimLabelEntry
	if len(vocab) > 0 && hasAdopted(vocab) {
		labels, err = claimLabelsFor(ctx, env, d)
		if err != nil {
			return nil, false, err
		}
	}
	rows := make([]store.ClaimRecord, 0, len(out.Claims))
	seen := map[[2]string]bool{}
	for i := range out.Claims {
		c := &out.Claims[i]
		cx := &claims.Context{Intent: d.Intent, InSpeculationSection: spec[c.SectionOrdinal], Vocab: vocab}
		if labels != nil {
			cx.Labels = claims.LabelsFor(c.Range.StartByte, c.Range.EndByte, labels.blocks, labels.labels)
		}
		b := claims.Build(d.Doc, c, cx)
		k := [2]string{b.ClaimKey, fmt.Sprint(b.StartByte)}
		if seen[k] { // a claim's natural key needs (key, start byte) unique in the pair
			continue
		}
		seen[k] = true
		rows = append(rows, claimRecord(d, &b))
		if len(rows) == store.MaxDocClaims {
			env.Logger.WarnContext(ctx, "claims: document has more claims than a document may store; the rest are dropped",
				"path", d.Path.String(), "max", store.MaxDocClaims)
			break
		}
	}
	return rows, true, nil
}

func claimRecord(d *store.SnapshotDocumentRecord, b *claims.Claim) store.ClaimRecord {
	toks := make([]store.CheckableToken, 0, len(b.Tokens))
	for _, t := range b.Tokens {
		toks = append(toks, store.CheckableToken{Kind: string(t.Kind), Value: t.Value})
	}
	return store.ClaimRecord{
		Doc: d.Doc, Content: d.Content, SectionOrdinal: b.SectionOrdinal, ClaimKey: b.ClaimKey,
		ValueSignature: b.ValueSignature, Text: b.Text, Tokens: toks, Assertion: store.Assertion(b.Strength.Assertion),
		HedgeCues: b.HedgeCues, StartByte: b.StartByte, EndByte: b.EndByte, QuotePrefix: b.QuotePrefix,
		QuoteSuffix: b.QuoteSuffix, Source: store.AssertionSource(b.Strength.Source), EpistemicLabel: b.Strength.Label,
		Subject: b.Subject, Predicate: b.Predicate, Object: b.Object, PatternKey: b.PatternKey,
		Extractor: b.Extractor, Basis: engine.Basis(b.Basis),
	}
}

// claimLabelOccurrences returns the label occurrences of every English Markdown document of the snapshot, for the
// repository vocabulary, and marks in labelled the documents that carry a label (not a stray word).
func claimLabelOccurrences(ctx context.Context, env *Env, snap []store.SnapshotDocumentRecord, labelled map[core.DocUID]bool) ([]epistemic.Occurrence, error) {
	var occ []epistemic.Occurrence
	for i := range snap {
		d := &snap[i]
		e, err := claimLabelsFor(ctx, env, d)
		if err != nil {
			return nil, err
		}
		if e.hasLabels() {
			labelled[d.Doc] = true
		}
		for j := range e.labels {
			occ = append(occ, epistemic.Occurrence{
				Label: e.labels[j].Label, DocUID: d.Doc.String(), Path: d.Path.String(), Line: e.lines[j], Form: e.forms[j],
			})
		}
	}
	return occ, nil
}

// claimLabelEntry is what label placement needs from one content: its text blocks and its label occurrences (with
// their lines, for the vocabulary examples). Empty for a content that is not English Markdown or has no lexicon word.
type claimLabelEntry struct {
	blocks []claims.Block
	labels []claims.Label
	lines  []int
	forms  []mdclaims.LabelForm
}

func (e *claimLabelEntry) hasLabels() bool {
	if e == nil {
		return false
	}
	for i := range e.labels {
		if !e.labels[i].Stray {
			return true
		}
	}
	return false
}

// claimLabelCache keeps the label entries by content oid across runs: an entry depends on the bytes only, so an
// incremental run rescans only new contents. It is bounded; when full it starts again empty.
var claimLabelCache = struct {
	sync.Mutex
	m map[core.ContentOID]*claimLabelEntry
}{m: map[core.ContentOID]*claimLabelEntry{}}

const claimLabelCacheMax = 50_000

// claimLabelsFor returns the label entry of d's content, scanning its bytes when the cache does not hold it. The
// adapter output carries no label occurrences (markdown/claims finds them, the markdown adapter drops them), so the
// bytes are parsed again, but only for a content that contains a lexicon word in upper case.
func claimLabelsFor(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord) (*claimLabelEntry, error) {
	claimLabelCache.Lock()
	cached := claimLabelCache.m[d.Content]
	claimLabelCache.Unlock()
	if cached != nil {
		return cached, nil
	}
	e := &claimLabelEntry{}
	if isMarkdownPath(d.Path) {
		b, avail, err := docRead(ctx, env, d)
		if err != nil {
			return nil, fmt.Errorf("claims: %s: bytes: %w", d.Path, err)
		}
		if avail != repo.Present {
			return e, nil // not cached: readable later
		}
		if hasLexiconWord(b) {
			if e, err = scanLabels(ctx, b, d.Path); err != nil {
				return nil, fmt.Errorf("claims: %s: labels: %w", d.Path, err)
			}
		}
	}
	claimLabelCache.Lock()
	if len(claimLabelCache.m) >= claimLabelCacheMax {
		claimLabelCache.m = map[core.ContentOID]*claimLabelEntry{}
	}
	claimLabelCache.m[d.Content] = e
	claimLabelCache.Unlock()
	return e, nil
}

func scanLabels(ctx context.Context, b []byte, p core.RepoPath) (*claimLabelEntry, error) {
	res, err := parse.Parse(ctx, b, parse.Options{Path: p.String()})
	if err != nil {
		return nil, err
	}
	lg := res.Doc.Language
	if lg == "" {
		lg = lang.DetectBlocks(res.Doc.TextBlocks)
	}
	if lg == lang.Unknown {
		lg = ""
	}
	e := &claimLabelEntry{}
	if !claims.English(lg) {
		return e, nil
	}
	r := mdclaims.Extract(res.Doc.TextBlocks, mdclaims.Options{})
	for i := range res.Doc.TextBlocks {
		tb := &res.Doc.TextBlocks[i]
		e.blocks = append(e.blocks, claims.Block{
			Kind: tb.Kind, Section: tb.SectionOrdinal, StartByte: tb.Range.StartByte, EndByte: tb.Range.EndByte,
			StartLine: tb.Range.StartLine,
		})
	}
	for _, l := range r.Labels {
		e.labels = append(e.labels, claims.Label{
			Label: l.Label, Stray: l.Form == mdclaims.FormStray, StartByte: l.Range.StartByte, EndByte: l.Range.EndByte,
		})
		e.lines = append(e.lines, l.Range.StartLine)
		e.forms = append(e.forms, l.Form)
	}
	return e, nil
}

func isMarkdownPath(p core.RepoPath) bool {
	s := strings.ToLower(p.String())
	return strings.HasSuffix(s, ".md") || strings.HasSuffix(s, ".markdown") || strings.HasSuffix(s, ".mdx")
}

var lexiconWords = func() [][]byte {
	var out [][]byte
	for _, w := range mdclaims.LabelLexicon() {
		out = append(out, []byte(w))
	}
	return out
}()

func hasLexiconWord(b []byte) bool {
	for _, w := range lexiconWords {
		if bytes.Contains(b, w) {
			return true
		}
	}
	return false
}

func hasAdopted(v []epistemic.Vocab) bool {
	return slices.ContainsFunc(v, func(x epistemic.Vocab) bool { return x.Adopted })
}

// adoptedSet is the sorted "label=maps_to" of the adopted labels: what claim strengths depend on.
func adoptedSet(v []epistemic.Vocab) []string {
	var out []string
	for i := range v {
		if v[i].Adopted {
			out = append(out, v[i].Label+"="+string(v[i].MapsTo))
		}
	}
	slices.Sort(out)
	return out
}

func vocabFromRecords(rs []store.VocabRecord) []epistemic.Vocab {
	out := make([]epistemic.Vocab, 0, len(rs))
	for i := range rs {
		r := &rs[i]
		v := epistemic.Vocab{
			Label: r.Label, MapsTo: epistemic.MapsTo(r.MapsTo), Occurrences: r.Occurrences, DocCount: r.DocCount,
			Adopted: r.Adopted,
		}
		for _, x := range r.Examples {
			v.Examples = append(v.Examples, epistemic.Example{Path: x.Path, Line: x.Line})
		}
		out = append(out, v)
	}
	return out
}

func vocabRecords(vs []epistemic.Vocab) []store.VocabRecord {
	out := make([]store.VocabRecord, 0, len(vs))
	for i := range vs {
		v := &vs[i]
		r := store.VocabRecord{
			Label: v.Label, MapsTo: store.VocabMapping(v.MapsTo), Occurrences: v.Occurrences, DocCount: v.DocCount,
			Adopted: v.Adopted, Examples: []store.VocabExample{},
		}
		for _, x := range v.Examples {
			r.Examples = append(r.Examples, store.VocabExample{Path: x.Path, Line: x.Line})
		}
		out = append(out, r)
	}
	return out
}
