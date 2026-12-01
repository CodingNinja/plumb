package derivetest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"iter"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func commitSeq(cs ...store.CommitRecord) iter.Seq[store.CommitRecord] { return slices.Values(cs) }

// SectionSpec is one heading of a seeded document.
type SectionSpec struct {
	Heading string
	Level   int
}

// LinkSpec is one link of a seeded document.
type LinkSpec struct {
	// Target is the path as written ("../a.md", "/docs/a.md").
	Target string
	// Section is the ordinal of the section holding the link: 0 is the whole document, 1.. the Sections in order.
	Section  int
	Anchor   string
	Kind     string // inline when empty
	External bool
}

// DocSpec is one document of the default snapshot. Only Path is required.
type DocSpec struct {
	Path string
	// Body is the document's bytes; the default is "# <Title>\n". The harness serves them from the Extractor.
	Body  string
	Title string
	// Sections are the headings after the whole-document section.
	Sections []SectionSpec
	Links    []LinkSpec
	// Commit is the commit that added the document, an storetest.IdxOID number; 1 when 0.
	Commit int
	// Status is store.FileClean when empty.
	Status store.FileStatus
	// Intent, Stance, LifecycleBase override the snapshot document's L1 columns when set.
	Intent, Stance, LifecycleBase string
}

// SeededDoc is what Seed returns for one DocSpec.
type SeededDoc struct {
	UID     core.DocUID
	Path    core.RepoPath
	Content core.ContentOID
}

// Seed adds docs to the default snapshot and returns them. Documents accumulate: every call rewrites the whole
// seeded set through the M3b writers (contents with their sections and links, documents, one added revision each,
// and snapshot_documents), so a test may seed in several steps.
func (h *Harness) Seed(docs ...DocSpec) []SeededDoc {
	t := h.T
	t.Helper()
	h.seeded = append(h.seeded, docs...)
	h.docs = h.docs[:0]
	var contents []store.ContentRecord
	var docRecs []store.DocumentRecord
	var revs []store.RevisionRecord
	var snaps []store.SnapshotDocumentRecord
	for i := range h.seeded {
		d := &h.seeded[i]
		p, err := core.ParseRepoPath(d.Path)
		storetest.NoErr(t, err, "RepoPath "+d.Path)
		body := d.Body
		title := d.Title
		if title == "" {
			title = strings.TrimSuffix(d.Path[strings.LastIndexByte(d.Path, '/')+1:], ".md")
		}
		if body == "" {
			body = "# " + title + "\n"
		}
		c := contentRecord(t, d, title, body)
		commit := max(d.Commit, 1)
		uid := core.CommittedDocUID(storetest.IdxOID(t, commit).String(), p)
		h.docs = append(h.docs, SeededDoc{UID: uid, Path: p, Content: c.OID})
		h.Extractor.setBytes(d.Path, []byte(body))
		contents = append(contents, c)
		docRecs = append(docRecs, store.DocumentRecord{
			UID: uid, Origin: storetest.IdxOID(t, commit), OriginPath: p, AdapterID: "markdown", Basis: store.LineageGit,
			Created: storetest.Epoch.Add(time.Duration(commit) * time.Second),
			Paths:   []store.DocumentPath{{Path: p, From: storetest.IdxOID(t, commit), Via: store.ViaAdd}},
		})
		revs = append(revs, store.RevisionRecord{Doc: uid, Commit: storetest.IdxOID(t, commit), Path: p, Change: store.RevisionAdded, Content: c.OID})
		status := d.Status
		if status == "" {
			status = store.FileClean
		}
		snaps = append(snaps, store.SnapshotDocumentRecord{
			Doc: uid, Path: p, Content: c.OID, Status: status, LastChanged: storetest.IdxOID(t, commit),
			Intent: d.Intent, Stance: d.Stance, LifecycleBase: d.LifecycleBase, Diverges: store.DivergeNone,
		})
	}
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		for i := range contents {
			if err := tx.PutContent(&contents[i]); err != nil {
				return err
			}
		}
		return nil
	}), "PutContent")
	storetest.NoErr(t, h.Documents.Update(t.Context(), func(tx store.DocumentTx) error {
		if err := tx.ReplaceDocuments(slices.Values(docRecs)); err != nil {
			return err
		}
		if err := tx.PutRevisions(slices.Values(revs)); err != nil {
			return err
		}
		return tx.ReplaceSnapshotDocuments(h.Key, slices.Values(snaps))
	}), "seed documents")
	return slices.Clone(h.docs)
}

// contentRecord builds the content row of a document: its sections (ordinal 0 is the whole document) and links.
func contentRecord(t *testing.T, d *DocSpec, title, body string) store.ContentRecord {
	t.Helper()
	sum := sha256.Sum256([]byte(body))
	oid, err := core.ParseContentOID(hex.EncodeToString(sum[:])[:40])
	storetest.NoErr(t, err, "ContentOID")
	lines := strings.Count(body, "\n") + 1
	c := store.ContentRecord{
		OID: oid, AdapterID: "markdown", AdapterVersion: 1, ByteSize: len(body), LineCount: lines,
		WordCount: len(strings.Fields(body)), Title: title, TitleSource: "filename", NormalizedSHA256: hex.EncodeToString(sum[:]),
		ParsedAt: storetest.Epoch,
		Sections: []store.SectionRecord{{Ordinal: 0, ParentOrdinal: store.NoParent, EndLine: lines, EndByte: len(body)}},
	}
	stack := []int{0} // ordinals of the open headings, by level; index 0 is the whole document
	for i, s := range d.Sections {
		level := max(s.Level, 1)
		for len(stack) > level {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1]
		c.Sections = append(c.Sections, store.SectionRecord{
			Ordinal: i + 1, ParentOrdinal: parent, Level: level, Heading: s.Heading, Anchor: anchorOf(s.Heading), Path: s.Heading,
			StartLine: i + 2, EndLine: lines, EndByte: len(body),
		})
		stack = append(stack, i+1)
	}
	for i, l := range d.Links {
		kind := l.Kind
		if kind == "" {
			kind = "inline"
		}
		c.Links = append(c.Links, store.LinkRecord{
			SectionOrdinal: l.Section, Kind: kind, Raw: fmt.Sprintf("[l%d](%s)", i, l.Target), TargetPath: l.Target,
			TargetAnchor: l.Anchor, IsExternal: l.External, Line: i + 1, Col: 1, StartByte: i * 10, EndByte: i*10 + 8,
		})
	}
	return c
}

func anchorOf(heading string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(heading)), " ", "-")
}

// SeedCommit writes a commit and its changed files (the commits and commit_files tables).
func (h *Harness) SeedCommit(c *store.CommitRecord) {
	h.T.Helper()
	storetest.NoErr(h.T, h.Index.Update(h.T.Context(), func(tx store.IndexTx) error {
		return tx.PutCommits(commitSeq(*c))
	}), "PutCommits")
}

// SeedResolutions replaces the link resolutions of content in the default snapshot; each resolution's
// Link.ContentOID is set to content and its Link.Ordinal is the link's position in the document's Links.
func (h *Harness) SeedResolutions(content core.ContentOID, res ...store.LinkResolution) {
	h.T.Helper()
	res = slices.Clone(res)
	for i := range res {
		res[i].Link.ContentOID = content
	}
	storetest.NoErr(h.T, h.Links.Update(h.T.Context(), func(tx store.LinkResolutionTx) error {
		return tx.ReplaceResolutions(h.Key, content, res)
	}), "ReplaceResolutions")
}
