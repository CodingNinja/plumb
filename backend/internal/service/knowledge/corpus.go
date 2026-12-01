package knowledge

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/prior"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// corpusScanCap bounds the snapshot documents (and doc_scores rows) one read tool call reads (S10): twenty pages of
// the store maximum. A larger repository is read in path order up to the cap, and the result says it was cut.
const corpusScanCap = 20 * store.MaxLimit

// corpusDoc is one snapshot document with the names an overlap ranking reads: path, title and section headings.
type corpusDoc struct {
	rec      store.SnapshotDocumentRecord
	title    string
	headings []string
}

// docCorpus reads the snapshot's documents with their names, at most corpusScanCap. Names come from the search
// projection in batches; a content the projection has not reached falls back to its stored title.
func docCorpus(ctx context.Context, t *Target) (docs []corpusDoc, truncated bool, err error) {
	rd := t.Repo.Readers()
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := rd.Documents.SnapshotDocuments(ctx, t.Snapshot.Key, page)
		if err != nil {
			return nil, false, err
		}
		for i := range rows {
			if rows[i].Status != store.FileTombstone && !rows[i].Content.IsZero() {
				docs = append(docs, corpusDoc{rec: rows[i]})
			}
		}
		if next == "" {
			break
		}
		if len(docs) >= corpusScanCap {
			truncated = true
			break
		}
		page.Cursor = next
	}
	names := map[core.ContentOID]store.ContentNames{}
	if idx, ok := searchOf(t.Repo); ok {
		for i := 0; i < len(docs); i += store.MaxLimit {
			oids := make([]core.ContentOID, 0, store.MaxLimit)
			for j := i; j < min(i+store.MaxLimit, len(docs)); j++ {
				oids = append(oids, docs[j].rec.Content)
			}
			got, err := idx.Names(ctx, oids)
			if err != nil {
				break // the projection is optional here: fall back to stored titles
			}
			for _, n := range got {
				names[n.OID] = n
			}
		}
	}
	for i := range docs {
		d := &docs[i]
		if n, ok := names[d.rec.Content]; ok {
			d.title = Clean(n.Title)
			for _, h := range n.Headings {
				d.headings = append(d.headings, h.Heading)
			}
		} else if c, err := rd.Contents.Content(ctx, d.rec.Content); err == nil {
			d.title = Clean(c.Title)
			// The search projection is built on the first search; until then the stored sections name the headings.
			for page := (store.Page{Limit: store.MaxLimit}); ; {
				secs, next, err := rd.Contents.Sections(ctx, d.rec.Content, page)
				if err != nil {
					break
				}
				for _, s := range secs {
					if s.Heading != "" {
						d.headings = append(d.headings, s.Heading)
					}
				}
				if next == "" {
					break
				}
				page.Cursor = next
			}
		}
		if d.title == "" {
			d.title = path.Base(d.rec.Path.String())
		}
	}
	return docs, truncated, nil
}

func (d *corpusDoc) ref() gen.KnowledgeDocRef {
	return gen.KnowledgeDocRef{DocID: d.rec.Doc.String(), Path: d.rec.Path.String(), Title: d.title}
}

// overlap is the share of terms the document names: a word in its title or file name counts fully, one only in a
// heading counts half. shared lists the matched words. Deterministic, no AI.
func (d *corpusDoc) overlap(terms []string) (score float64, shared []string) {
	if len(terms) == 0 {
		return 0, nil
	}
	strong := set(prior.Tokens(d.title + " " + stem(d.rec.Path.String())))
	weak := set(prior.Tokens(strings.Join(d.headings, " ")))
	var sum float64
	for _, w := range terms {
		switch {
		case strong[w]:
			sum++
			shared = append(shared, w)
		case weak[w]:
			sum += 0.5
			shared = append(shared, w)
		}
	}
	return sum / float64(len(terms)), shared
}

// matches counts the distinct terms the document names: named in its title, file name or path, and inHeadings only in
// a section heading. A word in the body counts for nothing here.
func (d *corpusDoc) matches(terms []string) (named, inHeadings int) {
	strong := set(prior.Tokens(d.title + " " + stem(d.rec.Path.String())))
	weak := set(prior.Tokens(strings.Join(d.headings, " ")))
	for _, w := range dedupe(terms) {
		switch {
		case strong[w]:
			named++
		case weak[w]:
			inHeadings++
		}
	}
	return named, inHeadings
}

// stem is a file name without directory, extension or a version suffix (_v2, -old, -new, -final, -draft, -copy, a
// trailing number), lower-cased, with separators as spaces: OVERVIEW_v2.md and overview-old.md share the stem
// "overview" (a version family, §12.2.1 before_create_doc).
func stem(p string) string {
	b := strings.ToLower(path.Base(p))
	b = strings.TrimSuffix(b, path.Ext(b))
	for {
		cut := false
		for _, suf := range []string{"old", "new", "final", "draft", "copy", "backup", "bak"} {
			for _, sep := range []string{"_", "-", " ", "."} {
				if s, ok := strings.CutSuffix(b, sep+suf); ok && s != "" {
					b, cut = s, true
				}
			}
		}
		if i := strings.LastIndexAny(b, "_- ."); i > 0 {
			tail := strings.TrimPrefix(b[i+1:], "v")
			if tail != "" && strings.Trim(tail, "0123456789") == "" {
				b, cut = b[:i], true
			}
		}
		if !cut {
			break
		}
	}
	return strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(b)
}

// scoreTable reads the snapshot's doc_scores rows by document, at most corpusScanCap. store.ScoreReader has no
// point read, so one call reads the table once.
func scoreTable(ctx context.Context, sr store.ScoreReader, key store.SnapshotKey) (map[core.DocUID]*store.DocScoreRecord, error) {
	out := map[core.DocUID]*store.DocScoreRecord{}
	page := store.Page{Limit: store.MaxLimit}
	for len(out) < corpusScanCap {
		rows, next, err := sr.DocScores(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			out[rows[i].Doc] = &rows[i]
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return out, nil
}

// labelReader reads the authority label and final lifecycle of one document (the SQLite score store has both; the
// same two methods service/scores reads).
type labelReader interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
	LifecycleL2(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.LifecycleL2, bool, error)
}

// labels are what the engines concluded about one document's standing.
type labels struct {
	label     gen.AuthorityLabel
	contested bool
	final     store.LifecycleFinal
}

func labelsOf(ctx context.Context, sr store.ScoreReader, key store.SnapshotKey, doc core.DocUID) (labels, error) {
	out := labels{label: gen.AuthorityLabelUnknown}
	lr, ok := kit.As[labelReader](sr)
	if !ok {
		return out, nil
	}
	if l, ok, err := lr.AuthorityLabelOf(ctx, key, doc); err != nil {
		return out, err
	} else if ok {
		if v := gen.AuthorityLabel(l.Label); v.Known() {
			out.label = v
		}
		out.contested = l.Contested
	}
	if l, ok, err := lr.LifecycleL2(ctx, key, doc); err != nil {
		return out, err
	} else if ok {
		out.final = l.Final
	}
	return out, nil
}

// explained is the part of doc_scores.explanation the read tools quote: the engines' own reasons, as stored.
type explained struct {
	Freshness *struct {
		Reason  string   `json:"reason"`
		Signals []signal `json:"signals"`
	} `json:"freshness"`
	Validity *struct {
		Reason string `json:"reason"`
	} `json:"validity"`
	Authority *struct {
		Terms []struct {
			Name   string  `json:"name"`
			Points float64 `json:"points"`
			Detail string  `json:"detail"`
		} `json:"terms"`
	} `json:"authority"`
}

// signal is one freshness signal of the explanation. Items are the things a "missing" signal counts and Top the most
// changed things a "churn" signal counts: a count nobody can check is not an answer, so the tools name them.
type signal struct {
	ID     string   `json:"id"`
	Points float64  `json:"points"`
	Detail string   `json:"detail"`
	Items  []string `json:"items"`
	Top    []struct {
		Path   string `json:"path"`
		Symbol string `json:"symbol"`
		Key    string `json:"key"`
	} `json:"top"`
}

// signalNamesMax is how many names a signal's text lists before "and N more".
const signalNamesMax = 8

// text is the signal as the read tools print it: the engine's own sentence, then the names it counted.
func (s *signal) text() string {
	txt := Clean(cmp.Or(s.Detail, s.ID))
	names := slices.Clone(s.Items)
	lead := ": "
	if len(names) == 0 {
		lead = "; most changed: "
		for _, t := range s.Top {
			if n := cmp.Or(t.Path, t.Symbol, t.Key); n != "" {
				names = append(names, n)
			}
		}
	}
	if txt == "" || len(names) == 0 {
		return txt
	}
	more := ""
	if len(names) > signalNamesMax {
		more = fmt.Sprintf(" and %d more", len(names)-signalNamesMax)
		names = names[:signalNamesMax]
	}
	for i := range names {
		names[i] = Clean(names[i])
	}
	return txt + lead + strings.Join(names, ", ") + more
}

func explain(s string) explained {
	var e explained
	if s != "" {
		_ = json.Unmarshal([]byte(s), &e) // an unreadable explanation is none; the columns still stand
	}
	return e
}

func bandOf(rec *store.DocScoreRecord) gen.FreshnessBand {
	if rec == nil {
		return gen.FreshnessBandUnknown
	}
	if b := gen.FreshnessBand(rec.Band); b.Known() {
		return b
	}
	return gen.FreshnessBandUnknown
}

func subsystemsOf(r kit.Repo) (store.SubsystemReader, bool) {
	return storeOf(r, func(f *files.IndexFile, id string) (store.SubsystemReader, error) {
		return recindex.NewSubsystems(f.DB(), id)
	})
}

func directivesOf(r kit.Repo) (store.DirectiveReader, bool) {
	return storeOf(r, func(f *files.IndexFile, id string) (store.DirectiveReader, error) {
		return recindex.NewDirectives(f.DB(), id)
	})
}

func searchOf(r kit.Repo) (store.SearchIndex, bool) {
	return storeOf(r, func(f *files.IndexFile, _ string) (store.SearchIndex, error) { return recindex.NewSearch(f.DB()) })
}
