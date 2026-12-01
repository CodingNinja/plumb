package main

import (
	"bytes"
	"fmt"
	"strings"
)

// Target is one generator output language (AM1 5.8, seam 18). Kotlin or C# later are new Targets, not
// hand-written clients.
type Target interface {
	// Name is the target's flag name, for example "go".
	Name() string
	// Generate returns the files for the model. Paths are relative to the repository root and use "/".
	Generate(m *Model) ([]File, error)
}

// File is one generated output.
type File struct {
	Path    string
	Content []byte
}

// Output directories, relative to the repository root.
const (
	goDir    = "backend/internal/protocol/gen"
	swiftDir = "clients/apple/packages/PlumbClient/Sources/PlumbClient/Generated"
	tsDir    = "clients/web/generated"
)

// catalogueDir is where the catalogue lives, relative to the repository root.
const catalogueDir = "protocol/plumb.v1"

// targets lists every target in output order.
func targets() []Target {
	return []Target{goTarget{}, swiftTarget{}, tsTarget{}, mcpTarget{}}
}

// Generate runs every target and returns all files, sorted by path.
func Generate(m *Model) ([]File, error) {
	var out []File
	seen := map[string]string{}
	for _, t := range targets() {
		files, err := t.Generate(m)
		if err != nil {
			return nil, fmt.Errorf("target %s: %w", t.Name(), err)
		}
		for _, f := range files {
			if other, dup := seen[f.Path]; dup {
				return nil, fmt.Errorf("targets %s and %s both write %s", other, t.Name(), f.Path)
			}
			seen[f.Path] = t.Name()
			out = append(out, f)
		}
	}
	return out, nil
}

// writer builds a source file line by line.
type writer struct{ b bytes.Buffer }

func (w *writer) line(format string, args ...any) {
	if len(args) == 0 {
		w.b.WriteString(format)
	} else {
		fmt.Fprintf(&w.b, format, args...)
	}
	w.b.WriteByte('\n')
}

func (w *writer) blank() { w.b.WriteByte('\n') }

// doc writes text as comment lines with the given prefix ("// ", "/// "), one sentence-preserving paragraph.
func (w *writer) doc(indent, prefix, text string) {
	if text == "" {
		return
	}
	for _, l := range wrap(text, 110-len(indent)-len(prefix)) {
		w.b.WriteString(indent + prefix + l + "\n")
	}
}

func (w *writer) bytes() []byte { return w.b.Bytes() }

// wrap breaks text into lines of at most width characters at spaces.
func wrap(text string, width int) []string {
	var lines []string
	var cur strings.Builder
	for word := range strings.FieldsSeq(text) {
		if cur.Len() > 0 && cur.Len()+1+len(word) > width {
			lines = append(lines, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 {
			cur.WriteByte(' ')
		}
		cur.WriteString(word)
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines
}

// enumConstName is the suffix of an enum constant: past_due -> PastDue, system.tick.v1 -> SystemTickV1.
func enumConstName(value string) string { return pascal(value) }

// sourceNote names where generated files come from.
func sourceNote(m *Model) string {
	return fmt.Sprintf("from %s (%s, catalogue %s)", catalogueDir, m.Protocol, m.Version)
}
