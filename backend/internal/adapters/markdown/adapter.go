// Package markdown is the "markdown" knowledge adapter (APP_DESIGN §10.4): it
// reads *.md, *.markdown and *.mdx files into an Output: the contents summary,
// sections, links and mentions (including Mermaid labels), claim candidates,
// fingerprints, structure features and the intent hints that only the bytes
// can give (generated marker, Git LFS pointer). Decisions in
// decisions/m3a-16-markdown-adapter.md.
//
// MDX is read as Markdown with its JSX opaque: goldmark sees JSX as raw HTML,
// so JSX is never parsed, its text is not prose and its tags are links only
// where they carry an href or src.
package markdown

import (
	"context"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	adaptermermaid "plumb.app/backend/internal/adapters/mermaid"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/claims"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/fingerprint"
	"plumb.app/backend/internal/markdown/lang"
	"plumb.app/backend/internal/markdown/parse"
	"plumb.app/backend/internal/markdown/text"
)

// Version is bumped whenever the Output for some Input can change. The
// embedded sub-extractors (Embedded) are part of it: a change to claims,
// lang, fingerprint, the parser or the Mermaid label reader bumps this too.
const Version = 2

// MatchScore is the Match score of a Markdown file: the baseline that every
// more specific adapter (agent-instructions, adr, mermaid, …) outbids.
const MatchScore = 10

// Intent hint ids and weights (consumed by M4's classifier). The weight is
// decisive (APP_DESIGN §10.7: +6 is decisive).
const (
	IntentGeneratedReference = "generated_reference"
	IntentLFSPointer         = "lfs_pointer"
	RuleGeneratedMarker      = "generated.marker@1"
	RuleLFSPointer           = "lfs.pointer@1"
	hintWeight               = 10
)

// Adapter is the markdown adapter. The zero value is ready to use.
type Adapter struct{}

var _ contract.Adapter = Adapter{}

// ID returns contract.Markdown.
func (Adapter) ID() contract.ID { return contract.Markdown }

// Version returns Version.
func (Adapter) Version() int { return Version }

// Embedded lists the sub-extractors folded into this adapter's version, for
// the registry's manifest golden (decisions/m3a-01-adapter-contract.md).
func (Adapter) Embedded() []contract.Ref {
	claimsRef, _ := contract.ParseRef(claims.ExtractorID)
	return []contract.Ref{
		claimsRef,
		{Name: "mermaid", Version: adaptermermaid.Version},
	}
}

// Match claims .md, .markdown and .mdx files (any case).
func (Adapter) Match(path core.RepoPath, _ contract.Sniff) (int, bool) {
	p := strings.ToLower(path.String())
	for _, ext := range []string{".md", ".markdown", ".mdx"} {
		if strings.HasSuffix(p, ext) {
			return MatchScore, true
		}
	}
	return 0, false
}

// Extract reads one Markdown content. A file over text.SourceOnlyThreshold is
// source-only and a Git LFS pointer is never parsed: both give a Content with
// counts and no records. Malformed Markdown never fails; a deadline that
// fires during the parse gives parse_status partial_timeout.
func (Adapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	if err := ctx.Err(); err != nil {
		return contract.Output{}, err
	}
	switch {
	case text.IsLFSPointer(in.Bytes):
		return opaque(in, true), nil
	case len(in.Bytes) > text.SourceOnlyThreshold:
		return opaque(in, false), nil
	}
	src := in.Bytes
	if isMDX(in.Path) {
		src = maskESM(src)
	}
	res, err := parse.Parse(ctx, src, parse.Options{Path: in.Path.String()})
	if err != nil {
		return contract.Output{}, err
	}
	return build(in, res), nil
}

func emptyOutput() contract.Output {
	return contract.Output{
		Sections:    []contract.SectionRecord{},
		Links:       []contract.LinkRecord{},
		Symbols:     []contract.SymbolRecord{},
		Entities:    []contract.EntityRecord{},
		Claims:      []contract.ClaimCandidate{},
		Directives:  []contract.DirectiveRecord{},
		Decisions:   []contract.DecisionRecord{},
		Ideas:       []contract.IdeaRecord{},
		Facts:       []contract.Fact{},
		Edges:       []contract.Edge{},
		IntentHints: []contract.IntentHint{},
		Extractors:  []contract.Ref{},
	}
}

// opaque is the output for a content that is not parsed: an LFS pointer or a
// source-only file. Only what the bytes give cheaply is filled in.
func opaque(in contract.Input, lfs bool) contract.Output {
	n := text.Normalise(in.Bytes)
	out := emptyOutput()
	out.Content = contract.Content{
		ByteSize:          len(in.Bytes),
		LineCount:         n.Map.LineCount(),
		Title:             fileTitle(in.Path),
		TitleSource:       doc.TitleFromFilename,
		NormalizedSHA256:  fingerprint.NormalizedSHA256(string(n.Text)),
		StructureFeatures: []contract.Feature{},
		Encoding:          n.Encoding,
		LineEndings:       n.LineEndings,
		IsLFSPointer:      lfs,
		ParseStatus:       doc.ParseSourceOnly,
	}
	if lfs {
		out.IntentHints = append(out.IntentHints, contract.IntentHint{
			Intent: IntentLFSPointer, Weight: hintWeight, RuleID: RuleLFSPointer,
		})
	}
	return out
}

// build turns a parse into the output.
func build(in contract.Input, res *parse.Result) contract.Output {
	d := res.Doc
	norm := res.Tree.Normalised()
	body := string(norm.Text)
	if isMDX(in.Path) { // fingerprints cover the real text, not the masked ESM blocks
		body = string(text.Normalise(in.Bytes).Text)
	}

	lg := d.Language
	if lg == "" {
		lg = lang.DetectBlocks(d.TextBlocks)
	}
	if lg == lang.Unknown {
		lg = ""
	}
	proseRules := lg == "" || lg == "en"

	out := emptyOutput()
	out.Sections = withSimHashes(d.Sections, d.TextBlocks)
	out.Links = append(out.Links, d.Links...)
	mermaidLinks := mermaidMentions(in.Bytes, d.CodeBlocks)
	out.Links = append(out.Links, mermaidLinks...)

	var hedgeDensity float64
	if proseRules {
		spec := map[int]bool{}
		for i := range d.Sections {
			if claims.IsSpeculationHeading(d.Sections[i].Heading) {
				spec[d.Sections[i].Ordinal] = true
			}
		}
		r := claims.Extract(d.TextBlocks, claims.Options{SpeculationSections: spec})
		hedgeDensity = r.HedgeDensity
		for i := range r.Candidates {
			out.Claims = append(out.Claims, r.Candidates[i].Claim)
		}
	}

	tasks := doc.TaskCounts{}
	for i := range d.Sections {
		tasks.Total += d.Sections[i].Tasks.Total
		tasks.Checked += d.Sections[i].Tasks.Checked
	}

	fp := fingerprint.ForDocument(body)
	sim := fingerprint.ForSection(fingerprint.NormalizedText(body))
	c := contract.Content{
		ByteSize:          d.ByteSize,
		LineCount:         d.LineCount,
		WordCount:         d.WordCount,
		Title:             d.Title,
		TitleSource:       d.TitleSource,
		FirstParagraph:    d.FirstParagraph,
		Frontmatter:       d.Frontmatter,
		FrontmatterError:  d.FrontmatterError,
		NormalizedSHA256:  fp.NormalizedSHA256,
		MinHash:           fp.MinHash[:],
		TasksTotal:        tasks.Total,
		TasksChecked:      tasks.Checked,
		HasMermaid:        hasMermaid(d.CodeBlocks),
		HasMath:           len(d.Math) > 0,
		StructureFeatures: features(d, body, tasks, proseRules),
		HedgeDensity:      hedgeDensity,
		Encoding:          d.Encoding,
		LineEndings:       d.LineEndings,
		Language:          lg,
		Generated:         d.Generated,
		ParseStatus:       d.ParseStatus,
	}
	if sim.HasSimHash {
		c.SimHash = sim.SimHash
	}
	out.Content = c

	if d.Generated == doc.GeneratedMarker {
		out.IntentHints = append(out.IntentHints, contract.IntentHint{
			Intent: IntentGeneratedReference, Weight: hintWeight, RuleID: RuleGeneratedMarker,
		})
	}
	out.Decisions = append(out.Decisions, sectionDecisions(in, d)...)
	out.Extractors = extractors(len(out.Claims) > 0, len(mermaidLinks) > 0)
	return out
}

// extractors lists the sub-extractors that contributed records, sorted.
func extractors(claimed, mermaided bool) []contract.Ref {
	refs := []contract.Ref{}
	for _, r := range (Adapter{}).Embedded() {
		switch {
		case r.Name == "mermaid" && mermaided, r.Name != "mermaid" && claimed:
			refs = append(refs, r)
		}
	}
	return refs
}

func hasMermaid(blocks []doc.CodeBlock) bool {
	for i := range blocks {
		if blocks[i].IsMermaid {
			return true
		}
	}
	return false
}

// fileTitle is the file name without its directory or extension.
func fileTitle(p core.RepoPath) string {
	s := p.String()
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndexByte(s, '.'); i > 0 {
		s = s[:i]
	}
	return s
}

// withSimHashes returns a copy of sections with SimHash set for every section
// whose own prose has enough words: the SimHash covers the section's text
// blocks (headings excluded), the same own-content rule as BodySHA256.
func withSimHashes(sections []doc.Section, blocks []doc.TextBlock) []doc.Section {
	out := make([]doc.Section, len(sections))
	copy(out, sections)
	bySection := map[int][]string{}
	for i := range blocks {
		if blocks[i].Kind != doc.TextHeading {
			bySection[blocks[i].SectionOrdinal] = append(bySection[blocks[i].SectionOrdinal], blocks[i].Text)
		}
	}
	for i := range out {
		if parts := bySection[out[i].Ordinal]; len(parts) > 0 {
			if f := fingerprint.ForSection(strings.Join(parts, "\n")); f.HasSimHash {
				out[i].SimHash = f.SimHash
			}
		}
	}
	return out
}
