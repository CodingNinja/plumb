package markdown

import (
	"bytes"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/mermaid"
	"plumb.app/backend/internal/markdown/text"
)

// mermaidMentions reads the labels of every fenced mermaid block as
// symbol_mention links (decisions/m3a-13-diagram-mentions.md). Each range
// covers the label in the original bytes when the block's source lines are
// exactly the block's text (the usual case); a block inside a quote or list
// item, or in a UTF-16 file, gives the whole content range instead.
func mermaidMentions(orig []byte, blocks []doc.CodeBlock) []doc.Link {
	links := []doc.Link{}
	for i := range blocks {
		cb := &blocks[i]
		if !cb.IsMermaid {
			continue
		}
		ms := mermaid.Parse([]byte(cb.Text))
		if len(ms) == 0 {
			continue
		}
		rng := func(int, int) doc.SourceRange { return cb.ContentRange }
		if s, e := cb.ContentRange.StartByte, cb.ContentRange.EndByte; s >= 0 && e <= len(orig) && s <= e {
			if n := text.Normalise(orig[s:e]); bytes.Equal(n.Text, []byte(cb.Text)) {
				rng = func(start, end int) doc.SourceRange {
					r := n.Map.Range(start, end)
					r.StartByte += s
					r.EndByte += s
					r.StartLine += cb.ContentRange.StartLine - 1
					r.EndLine += cb.ContentRange.StartLine - 1
					return r
				}
			}
		}
		links = append(links, mermaid.ToLinks(ms, cb.SectionOrdinal, rng)...)
	}
	return links
}
