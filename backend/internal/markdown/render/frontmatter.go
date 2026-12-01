package render

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/frontmatter"
	"plumb.app/backend/internal/protocol/gen"
)

// frontmatter is the Properties strip: the block's format and range, each
// top-level key with its value as display text and the range of its line, or
// the parse error.
func (c *conv) frontmatter() *gen.RenderFrontmatter {
	norm := c.tree.Normalised()
	length := frontmatter.Parse(norm.Text, norm.Map.Range).Length
	if length == 0 {
		return nil
	}
	end := length
	for end > 0 && norm.Text[end-1] == '\n' {
		end--
	}
	out := &gen.RenderFrontmatter{Range: c.rng(0, end), Properties: []gen.FrontmatterProperty{}}
	out.Format = gen.FrontmatterFormatYaml
	if bytes.HasPrefix(norm.Text, []byte("+++")) {
		out.Format = gen.FrontmatterFormatToml
	}
	fm := c.d.Frontmatter
	if fm == nil {
		msg := c.d.FrontmatterError
		if msg == "" {
			msg = "front matter could not be read"
		}
		out.Error = &gen.FrontmatterError{Message: msg, Line: errorLine(msg, out.Range.StartLine)}
		return out
	}
	starts := lineStarts(norm.Text[:length])
	for i := range fm.Fields {
		f := &fm.Fields[i]
		if len(out.Properties) == maxProperties {
			break
		}
		if f.Key == "" {
			continue
		}
		p := gen.FrontmatterProperty{Key: f.Key, Value: display(&f.Value), Range: out.Range}
		if f.Line >= 1 && f.Line <= len(starts) {
			s := starts[f.Line-1]
			e := length
			if f.Line < len(starts) {
				e = starts[f.Line] - 1
			}
			for s < e && (norm.Text[s] == ' ' || norm.Text[s] == '\t') {
				s++
			}
			p.Range = c.rng(s, e)
		}
		out.Properties = append(out.Properties, p)
	}
	return out
}

// yamlErrAt is the position prefix of a YAML decoder error: "yaml: [line:col]",
// the line counted from the first line inside the fences.
var yamlErrAt = regexp.MustCompile(`^yaml: \[(\d+):\d+\]`)

// errorLine is the file line of a front matter error: the line a YAML error
// names, else the opening fence's line (the parser keeps only the message;
// decisions/m3a-23-render-tree.md).
func errorLine(msg string, fence int64) int64 {
	if m := yamlErrAt.FindStringSubmatch(msg); m != nil {
		if n, err := strconv.ParseInt(m[1], 10, 64); err == nil && n >= 1 {
			return fence + n
		}
	}
	return fence
}

// lineStarts returns the offset at which each line of b starts.
func lineStarts(b []byte) []int {
	starts := []int{0}
	for i, ch := range b {
		if ch == '\n' && i+1 < len(b) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// display is a value as the Properties strip shows it: scalars as written,
// lists joined with ", ", maps as "key: value" pairs, null as "".
func display(v *doc.Value) string {
	switch v.Kind {
	case doc.ValueBool, doc.ValueInt, doc.ValueFloat, doc.ValueString, doc.ValueDateTime:
		return v.Text
	case doc.ValueNull:
		return ""
	case doc.ValueList:
		parts := make([]string, 0, len(v.Items))
		for i := range v.Items {
			parts = append(parts, display(&v.Items[i]))
		}
		return strings.Join(parts, ", ")
	case doc.ValueMap:
		parts := make([]string, 0, len(v.Fields))
		for i := range v.Fields {
			parts = append(parts, v.Fields[i].Key+": "+display(&v.Fields[i].Value))
		}
		return strings.Join(parts, ", ")
	}
	return v.Text
}
