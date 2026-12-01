package text

import (
	"bytes"
	"regexp"

	"plumb.app/backend/internal/markdown/doc"
)

const (
	// SourceOnlyThreshold: a file larger than this many bytes is source-only
	// (parse_status source_only); 2 MiB.
	SourceOnlyThreshold = 2 << 20
	// GeneratedWindow is how much of the start of the text is searched for a
	// generated marker.
	GeneratedWindow = 4096

	lfsFirstLine = "version https://git-lfs.github.com/spec/v1"
)

// Sniff is what the content says about how it is to be treated.
type Sniff struct {
	// SourceOnly: the original is larger than SourceOnlyThreshold.
	SourceOnly bool
	// LFSPointer: the original is a Git LFS pointer file.
	LFSPointer bool
	// Generated is doc.GeneratedMarker when a marker is found in the first 4 KB,
	// else doc.NotGenerated. The other reasons (linguist-generated, template
	// signature) are decided elsewhere.
	Generated doc.GeneratedReason
}

// Exact patterns: see decisions/m3a-03-sniff-rules.md.
var (
	markerGenerated = regexp.MustCompile(`(?i)<!--\s*generated\b[^>]*-->`)
	markerDoNotEdit = regexp.MustCompile(`(?is)<!--.{0,512}?\bdo not edit\b.{0,512}?-->`)
)

func sniff(orig, text []byte) Sniff {
	s := Sniff{SourceOnly: len(orig) > SourceOnlyThreshold, LFSPointer: IsLFSPointer(orig)}
	if !s.LFSPointer {
		s.Generated = generatedMarker(text)
	}
	return s
}

// IsLFSPointer reports whether b starts with the Git LFS pointer's version
// line, followed by a line break or the end of the file.
func IsLFSPointer(b []byte) bool {
	rest, ok := bytes.CutPrefix(b, []byte(lfsFirstLine))
	if !ok {
		return false
	}
	return len(rest) == 0 || rest[0] == '\n' || rest[0] == '\r'
}

func generatedMarker(text []byte) doc.GeneratedReason {
	head := text[:min(len(text), GeneratedWindow)]
	if markerGenerated.Match(head) || markerDoNotEdit.Match(head) {
		return doc.GeneratedMarker
	}
	return doc.NotGenerated
}
