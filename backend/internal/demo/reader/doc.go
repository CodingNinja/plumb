// Package reader is the demo's reader area: every reader op and the documents.detail topic, served from the demo
// world (fixtures-demo) instead of an index (AM1 §12 S25).
//
// The Markdown converter in this package (convert.go, inline.go, links.go, highlight.go) is demo-only. It builds
// RenderPage values from the committed Markdown with goldmark and a small post-pass, so the Mac reader can be
// built and tested before M3a's real converter (backend/internal/markdown) exists. It is deliberately not
// polished: it must produce schema-valid, realistic trees with correct source ranges and nothing more. Nothing
// outside internal/demo may import this package.
package reader
