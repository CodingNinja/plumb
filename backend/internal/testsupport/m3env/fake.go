package m3env

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"sync/atomic"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/markdown/doc"
)

// FakeAdapter is a small, deterministic stand-in for the markdown adapter: the title is the first line without its
// '#' marks, there is one section for the whole file, the normalized hash is the SHA-256 of the bytes, and every
// inline link "[text](dest)" becomes a link row (relative destinations resolved against the file's folder).
type FakeAdapter struct {
	version atomic.Int64
	calls   atomic.Int64
	// OnExtract, when set, is called at the start of every extraction (tests use it to cancel a run).
	OnExtract func(ctx context.Context, p core.RepoPath)
}

// FakeSelector sends the knowledge extensions (.md, .markdown, .mdx) to its adapter and nothing else anywhere.
type FakeSelector struct {
	Adapter *FakeAdapter
}

var (
	_ content.Selector     = (*FakeSelector)(nil)
	_ content.FactSelector = (*FakeSelector)(nil)
	_ contract.Adapter     = (*FakeAdapter)(nil)
)

// NewFakeSelector returns a selector over a fresh FakeAdapter at version 1.
func NewFakeSelector() *FakeSelector {
	a := &FakeAdapter{}
	a.version.Store(1)
	return &FakeSelector{Adapter: a}
}

// Select returns the adapter for knowledge extensions.
func (s *FakeSelector) Select(p core.RepoPath, _ []byte) (contract.Adapter, bool) {
	switch strings.ToLower(p.Ext()) {
	case ".md", ".markdown", ".mdx":
		return s.Adapter, true
	default:
		return nil, false
	}
}

// Versions returns the adapter's version.
func (s *FakeSelector) Versions() map[contract.ID]int {
	return map[contract.ID]int{contract.Markdown: s.Adapter.Version()}
}

// ProducesFacts is false: the fake adapter returns no facts.
func (*FakeSelector) ProducesFacts(contract.ID) bool { return false }

// ID is contract.Markdown.
func (*FakeAdapter) ID() contract.ID { return contract.Markdown }

// Version is the current version (1 unless SetVersion changed it).
func (a *FakeAdapter) Version() int { return int(a.version.Load()) }

// SetVersion bumps or sets the version.
func (a *FakeAdapter) SetVersion(v int) { a.version.Store(int64(v)) }

// Calls is the number of extractions so far.
func (a *FakeAdapter) Calls() int64 { return a.calls.Load() }

// Match accepts everything the selector sends.
func (*FakeAdapter) Match(core.RepoPath, contract.Sniff) (int, bool) { return 1, true }

var inlineLink = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)

// Extract builds the Output described on FakeAdapter.
func (a *FakeAdapter) Extract(ctx context.Context, in contract.Input) (contract.Output, error) {
	a.calls.Add(1)
	if a.OnExtract != nil {
		a.OnExtract(ctx, in.Path)
	}
	if err := ctx.Err(); err != nil {
		return contract.Output{}, err
	}
	text := string(in.Bytes)
	first, _, _ := strings.Cut(text, "\n")
	title := strings.TrimSpace(strings.TrimLeft(first, "#"))
	lines := strings.Count(text, "\n") + 1
	sum := sha256.Sum256(in.Bytes)
	out := contract.Output{
		Content: contract.Content{
			ByteSize: len(in.Bytes), LineCount: lines, WordCount: len(strings.Fields(text)), Title: title,
			TitleSource: doc.TitleFromH1, NormalizedSHA256: hex.EncodeToString(sum[:]),
		},
		Sections: []contract.SectionRecord{{
			Ordinal: 0, Parent: doc.NoSection, Level: 1, Heading: title, Anchor: slug(title), Path: title,
			Range: doc.SourceRange{StartLine: 1, EndLine: lines}, HeadingRange: doc.SourceRange{StartLine: 1, EndLine: 1},
		}},
	}
	for _, m := range inlineLink.FindAllStringSubmatch(text, -1) {
		out.Links = append(out.Links, link(m[0], m[1], m[2]))
	}
	return out, nil
}

func link(raw, text, dest string) contract.LinkRecord {
	l := contract.LinkRecord{Kind: doc.LinkInline, SectionOrdinal: 0, Raw: raw, Destination: dest, Text: text}
	if strings.Contains(dest, "://") || strings.HasPrefix(dest, "mailto:") {
		l.IsExternal = true
		return l
	}
	_, anchor, _ := strings.Cut(dest, "#")
	l.TargetAnchor = anchor
	// The target as written, like a real adapter's (the content pass stores linkres.Written of the destination).
	l.TargetPath = linkres.Written(dest)
	return l
}

func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}
