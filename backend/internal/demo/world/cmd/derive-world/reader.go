package main

import (
	"embed"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

//go:embed assets/READER_ELEMENTS.md assets/trim-diagram.svg
var assets embed.FS

const (
	demoElementsPath = "demo/READER_ELEMENTS.md"
	demoLongPath     = "demo/LONG_DOC.md"
	demoEmptyPath    = "demo/EMPTY.md"
	demoSVGPath      = "demo/assets/trim-diagram.svg"
	longDocMinLines  = 5200
	overLimitBytes   = 2*1024*1024 + 524288 // 2.5 MiB: over the 2 MB reader limit
	unreadablePath   = "docs/vendor-evaluation.md"
)

// readerSet is the curated set of telltale docs whose raw markdown is committed for the reader.
var readerSet = []string{
	"README.md", "CLAUDE.md", "SETUP.md", "TRIM_CONTROL.md",
	"docs/architecture-final-v2.md", "docs/architecture.md", "design/gateway-flow.md", "src/trim/README.md", "docs/can/rates.md",
	"docs/decisions/0007-use-redis-for-rate-limiting.md", "docs/legacy-telemetry/overview.md", "docs/flashing.md",
	"docs/telemetry-pipeline.md", "docs/hardware-support.md", "reports/CAPTURE_SUMMARY.md", "docs/field-notes/bench-session-3.md",
}

var mdLinkRe = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// addDemoDocs adds the three demo-authored docs to the telltale source. They are labelled in their
// frontmatter (or by the doc's demo flag when empty) as demo fixtures, and are not part of the repository.
func addDemoDocs(s *source) error {
	elements, err := assets.ReadFile("assets/READER_ELEMENTS.md")
	if err != nil {
		return err
	}
	s.docs[demoElementsPath] = &rawDoc{Path: demoElementsPath, Branch: s.defaultName, Status: "clean", Content: elements, Demo: true}
	s.docs[demoEmptyPath] = &rawDoc{Path: demoEmptyPath, Branch: s.defaultName, Status: "clean", Content: []byte{}, Demo: true}
	var paths []string
	for p, d := range s.docs {
		if !d.Demo && !d.Deleted && d.Branch == s.defaultName && !strings.HasSuffix(p, ".mdc") {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	s.docs[demoLongPath] = &rawDoc{Path: demoLongPath, Branch: s.defaultName, Status: "clean", Content: []byte(longDoc(s, paths)), Demo: true}
	for _, p := range []string{demoElementsPath, demoLongPath, demoEmptyPath, demoSVGPath} {
		s.files[p] = true
		s.lowerFiles[strings.ToLower(p)] = p
	}
	return nil
}

// longDoc builds demo/LONG_DOC.md deterministically from telltale sections, for the first-paint budget.
func longDoc(s *source, paths []string) string {
	var b strings.Builder
	b.WriteString("---\ntitle: Long document\ndemo_fixture: true\ndemo_note: Built deterministically from telltale sections for Plumb's demo. Not a document of the telltale repository.\ntype: other\ntags: [demo, long, fixture]\nstatus: active\n---\n\n")
	b.WriteString("# Long document (demo fixture)\n\nEvery part below repeats a section of a telltale document, so the reader has thousands of lines to lay out.\n\n")
	lines := strings.Count(b.String(), "\n")
	for cycle := 1; lines < longDocMinLines; cycle++ {
		for i, p := range paths {
			body := strings.TrimSpace(string(s.docs[p].Content))
			if body == "" {
				continue
			}
			body = mdLinkRe.ReplaceAllString(body, "$1")
			var sec strings.Builder
			fmt.Fprintf(&sec, "## Part %d.%d · %s\n\nSource: %s\n\n", cycle, i+1, path.Base(p), p)
			inFence := false
			for l := range strings.SplitSeq(body, "\n") {
				if strings.HasPrefix(l, "```") {
					inFence = !inFence
				}
				if !inFence && strings.HasPrefix(l, "#") {
					l = "##" + l
				}
				sec.WriteString(l + "\n")
			}
			sec.WriteString("\n")
			b.WriteString(sec.String())
			lines += strings.Count(sec.String(), "\n")
			if lines >= longDocMinLines {
				break
			}
		}
	}
	return b.String()
}

// attachSources commits the raw markdown of the reader set and sets the reader flags.
func (b *builder) attachSources(rc *repoCtx) error {
	add := func(dc *docCtx) {
		rel := path.Join(rc.spec.name, dc.raw.Path)
		dc.d.Source = rel
		b.w.sources[rel] = dc.raw.Content
	}
	for _, p := range readerSet {
		dc := rc.byPath[p]
		if dc == nil {
			return fmt.Errorf("reader set doc %s is not in %s", p, rc.spec.name)
		}
		dc.d.ReaderSet = true
		add(dc)
	}
	for _, p := range []string{demoElementsPath, demoLongPath, demoEmptyPath} {
		dc := rc.byPath[p]
		if dc == nil {
			return fmt.Errorf("demo doc %s is missing", p)
		}
		dc.d.ReaderSet = true
		add(dc)
	}
	svg, err := assets.ReadFile("assets/trim-diagram.svg")
	if err != nil {
		return err
	}
	b.w.sources[path.Join(rc.spec.name, demoSVGPath)] = svg
	// Two reader states by world flags, not by real files: permission denied, and over 2 MB (source only).
	if dc := rc.byPath[unreadablePath]; dc != nil {
		dc.d.Unreadable, dc.d.ReaderSet = true, true
		add(dc)
	}
	var big *docCtx
	for _, dc := range rc.docs {
		if strings.HasPrefix(dc.raw.Path, "docs/reference/") && (big == nil || dc.raw.Path < big.raw.Path) {
			big = dc
		}
	}
	if big == nil {
		return errors.New("no docs/reference doc to flag as over 2 MB")
	}
	big.d.SourceOnly, big.d.ReaderSet = true, true
	big.d.Bytes, big.d.Words, big.d.ReadingMinutes = overLimitBytes, overLimitBytes/6, readingMinutes(overLimitBytes/6)
	add(big)
	return nil
}

func (rc *repoCtx) pathOf(docID string) string {
	if dc := rc.docByID(docID); dc != nil {
		return dc.raw.Path
	}
	return ""
}

func (rc *repoCtx) docByID(id string) *docCtx {
	for _, dc := range rc.docs {
		if dc.d.ID == id {
			return dc
		}
	}
	return nil
}

type recentDoc struct {
	*docCtx
	recent int
}

// mostChangedRecently is the doc with the most commits in the 14 days before the last commit of the history.
func (rc *repoCtx) mostChangedRecently() *recentDoc {
	cut := rc.src.byHash[rc.src.head].At.AddDate(0, 0, -14)
	var best *recentDoc
	for _, dc := range rc.docs {
		if dc.d.Demo || dc.raw.Branch != rc.src.defaultName {
			continue
		}
		n := 0
		for _, c := range rc.commitsOf(dc.raw.Path) {
			if c.At.After(cut) {
				n++
			}
		}
		if n > 0 && (best == nil || n > best.recent || n == best.recent && dc.raw.Path < best.raw.Path) {
			best = &recentDoc{dc, n}
		}
	}
	return best
}
