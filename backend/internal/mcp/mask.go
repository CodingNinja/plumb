package mcp

import (
	"bytes"
	"encoding/json/jsontext"
	"io"
	"strings"

	"plumb.app/backend/internal/secrets"
)

// maskResult is the one secret boundary of the bridge (APP_DESIGN §13.4): every string of an op result (document
// content, snippets, capsule text, excerpts) has each secret the scanner flags replaced by its placeholder
// ⟦REDACTED:<rule>#n⟧, before the result becomes structuredContent or is rendered as text. Numbering is per result:
// the same value gets the same number wherever it appears. A result with no secret comes back unchanged; one the
// bridge cannot read also comes back unchanged (it is then refused by the caller's own decode).
func maskResult(raw jsontext.Value) jsontext.Value {
	m := masker{}
	dec := jsontext.NewDecoder(bytes.NewReader(raw))
	var out bytes.Buffer
	enc := jsontext.NewEncoder(&out)
	changed := false
	for {
		tok, err := dec.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return raw
		}
		if tok.Kind() == '"' {
			if s := tok.String(); s != "" {
				if ms := m.mask(s); ms != s {
					tok = jsontext.String(ms)
					changed = true
				}
			}
		}
		if enc.WriteToken(tok) != nil {
			return raw
		}
	}
	if !changed {
		return raw
	}
	return jsontext.Value(bytes.TrimSpace(out.Bytes()))
}

// masker numbers secrets across the strings of one result.
type masker struct{ seen map[string]map[string]int }

func (m *masker) mask(s string) string {
	hits := secrets.Scan(s)
	if len(hits) == 0 {
		return s
	}
	if m.seen == nil {
		m.seen = map[string]map[string]int{}
	}
	var b strings.Builder
	cur := 0
	for _, h := range hits {
		byValue := m.seen[h.Rule]
		if byValue == nil {
			byValue = map[string]int{}
			m.seen[h.Rule] = byValue
		}
		v := s[h.Start:h.End]
		n, ok := byValue[v]
		if !ok {
			n = len(byValue) + 1
			byValue[v] = n
		}
		b.WriteString(s[cur:h.Start])
		b.WriteString(secrets.Placeholder(h.Rule, n))
		cur = h.End
	}
	b.WriteString(s[cur:])
	return b.String()
}
