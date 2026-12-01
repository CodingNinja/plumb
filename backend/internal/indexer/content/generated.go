package content

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
)

// TemplateMinDocs is the number of knowledge documents in one directory sharing a heading skeleton above which
// they count as generated (§10.17: more than 200).
const TemplateMinDocs = 200

// GeneratedResult says what MarkGenerated did.
type GeneratedResult struct {
	// Docs is the number of knowledge documents of the snapshot that have a stored content.
	Docs int
	// Linguist, Template and Marker count the contents that are generated afterwards, by reason.
	Linguist, Template, Marker int
	// Cleared counts contents whose earlier linguist or template mark no longer holds.
	Cleared int
	// Written counts the SetGenerated calls made (changed marks only).
	Written int
}

// MarkGenerated finds the generated documents of a snapshot beyond the adapter's marker and writes the result
// with ContentTx.SetGenerated: .gitattributes linguist-generated and the template signature. Call it after Ingest,
// on the default snapshot (the rule for contents shared by several paths is in decisions/m3b-19-gitattributes.md
// and decisions/m3b-19-generated-rule.md). A mark the adapter set (marker) is never replaced.
func (p *Pass) MarkGenerated(ctx context.Context, key store.SnapshotKey) (GeneratedResult, error) {
	var (
		res   GeneratedResult
		attrs []attrFile
		docs  []docPath
	)
	for f, err := range p.d.Overlays.EffectiveFiles(ctx, key) {
		if err != nil {
			return res, fmt.Errorf("content: files of %s: %w", key.ViewID(), err)
		}
		if f.Status == store.FileTombstone || f.Content.IsZero() || (f.Availability != "" && f.Availability != repo.Present) {
			continue
		}
		name := f.Path.String()
		switch {
		case path.Base(name) == ".gitattributes" && f.Status == store.FileClean:
			b, avail, err := p.d.Source.ReadBlob(ctx, f.Content)
			if err != nil || avail != repo.Present {
				continue // an unreadable attributes file contributes nothing
			}
			dir := path.Dir(name)
			if dir == "." {
				dir = ""
			}
			attrs = append(attrs, parseAttrFile(dir, b.Data))
		case isKnowledgePath(name):
			docs = append(docs, docPath{path: name, oid: f.Content})
		}
	}
	m := newAttrMatcher(attrs)

	// The skeleton signature of every distinct content.
	sigs := map[core.ContentOID]string{}
	stored := map[core.ContentOID]string{} // the generated reason now stored
	var live []docPath
	for _, d := range docs {
		if _, seen := stored[d.oid]; !seen {
			rec, err := p.d.Content.Content(ctx, d.oid)
			if errors.Is(err, store.ErrNotFound) {
				stored[d.oid] = "\x00" // no stored content: nothing to mark
				continue
			}
			if err != nil {
				return res, fmt.Errorf("content: read %s: %w", d.oid, err)
			}
			stored[d.oid] = rec.GeneratedReason
			sig, err := p.signature(ctx, d.oid)
			if err != nil {
				return res, err
			}
			sigs[d.oid] = sig
		}
		if stored[d.oid] == "\x00" {
			continue
		}
		live = append(live, d)
	}
	res.Docs = len(live)

	// Template groups: directory plus signature.
	type group struct{ dir, sig string }
	size := map[group]int{}
	for _, d := range live {
		if s := sigs[d.oid]; s != "" {
			size[group{path.Dir(d.path), s}]++
		}
	}

	// Per content: does every path holding it carry a path-based reason?
	type verdict struct {
		paths, linguist, template int
	}
	verdicts := map[core.ContentOID]*verdict{}
	for _, d := range live {
		v := verdicts[d.oid]
		if v == nil {
			v = &verdict{}
			verdicts[d.oid] = v
		}
		v.paths++
		switch {
		case m.Generated(d.path):
			v.linguist++
		case size[group{path.Dir(d.path), sigs[d.oid]}] > TemplateMinDocs && sigs[d.oid] != "":
			v.template++
		}
	}

	oids := make([]core.ContentOID, 0, len(verdicts))
	for oid := range verdicts {
		oids = append(oids, oid)
	}
	sort.Slice(oids, func(i, j int) bool { return oids[i].String() < oids[j].String() })

	type change struct {
		oid    core.ContentOID
		reason string
	}
	var changes []change
	for _, oid := range oids {
		v, old := verdicts[oid], stored[oid]
		want := ""
		switch {
		case old == string(doc.GeneratedMarker):
			res.Marker++
			continue
		case v.linguist+v.template < v.paths:
			// some path is not generated: the content is not
		case v.linguist > 0:
			want = string(doc.GeneratedLinguist) // linguist-generated outranks the template signature
		default:
			want = string(doc.GeneratedTemplateSignature)
		}
		switch want {
		case string(doc.GeneratedLinguist):
			res.Linguist++
		case string(doc.GeneratedTemplateSignature):
			res.Template++
		}
		if want == old {
			continue
		}
		if want == "" {
			res.Cleared++
		}
		changes = append(changes, change{oid, want})
	}
	for len(changes) > 0 {
		n := min(len(changes), store.ContentUnitRows)
		chunk := changes[:n]
		changes = changes[n:]
		err := p.d.Content.Update(ctx, func(tx store.ContentTx) error {
			for _, c := range chunk {
				if err := tx.SetGenerated(c.oid, c.reason); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return res, fmt.Errorf("content: mark generated: %w", err)
		}
		res.Written += n
	}
	return res, nil
}

type docPath struct {
	path string
	oid  core.ContentOID
}

// isKnowledgePath says whether a path is a Markdown knowledge document by its extension.
func isKnowledgePath(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown", ".mdx":
		return true
	}
	return false
}

// signature is the heading skeleton signature of a stored content, "" when it has no headings.
func (p *Pass) signature(ctx context.Context, oid core.ContentOID) (string, error) {
	var heads []skeletonHeading
	var cur store.Cursor
	for {
		secs, next, err := p.d.Content.Sections(ctx, oid, store.Page{Cursor: cur, Limit: store.MaxLimit})
		if err != nil {
			return "", fmt.Errorf("content: sections of %s: %w", oid, err)
		}
		for i := range secs {
			if secs[i].Level > 0 {
				heads = append(heads, skeletonHeading{level: secs[i].Level, text: secs[i].Heading})
			}
		}
		if next == "" {
			break
		}
		cur = next
	}
	return skeletonSignature(heads), nil
}

type skeletonHeading struct {
	level int
	text  string
}

// skeletonSignature hashes the ordered heading levels and normalised texts (decisions/m3b-19-generated-rule.md).
func skeletonSignature(heads []skeletonHeading) string {
	if len(heads) == 0 {
		return ""
	}
	h := sha256.New()
	for _, x := range heads {
		_, _ = io.WriteString(h, strconv.Itoa(x.level)+":"+normalizeHeading(x.level, x.text)+"\n")
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// normalizeHeading lowercases the words of a heading and masks what varies between generated pages: a word with a
// digit becomes "#", an identifier-like word (snake_case, camelCase, dotted or slashed) becomes "id". A level-1
// heading is the page's name, so only its first word is kept.
func normalizeHeading(level int, text string) string {
	var out []string
	for w := range strings.FieldsSeq(text) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if w == "" {
			continue
		}
		out = append(out, maskWord(w))
		if level == 1 {
			break
		}
	}
	return strings.Join(out, " ")
}

func maskWord(w string) string {
	hasDigit, lowerThenUpper, prevLower := false, false, false
	for _, r := range w {
		switch {
		case unicode.IsDigit(r):
			hasDigit = true
		case unicode.IsUpper(r) && prevLower:
			lowerThenUpper = true
		}
		prevLower = unicode.IsLower(r)
	}
	switch {
	case hasDigit:
		return "#"
	case lowerThenUpper || strings.ContainsAny(w, "_./\\"):
		return "id"
	}
	return strings.ToLower(w)
}
