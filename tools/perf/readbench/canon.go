package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// volatileKeys are object members that change between two runs over the same frozen data without the answer
// changing. They are dropped before hashing, so the hash is the answer; everything else counts. Each one says why.
var volatileKeys = map[string]bool{
	// repos.list / index.activity: the wall-clock time plumbd's last job for the repository ended. On a frozen
	// snapshot that is the moment the bench's plumbd opened the repository, so it differs on every run whatever
	// the code does. (Seen 2026-11-29: the only member that differed between two runs on one snapshot.)
	"last_indexed_at": true,
}

// node is a parsed JSON value: map[string]node (object), []node (array), or jsontext.Value (a scalar, as written).
type node any

func parse(raw []byte) (node, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(raw))
	n, err := parseValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.ReadToken(); err != io.EOF {
		return nil, fmt.Errorf("trailing data after the JSON value")
	}
	return n, nil
}

func parseValue(dec *jsontext.Decoder) (node, error) {
	switch dec.PeekKind() {
	case '{':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		m := map[string]node{}
		for dec.PeekKind() != '}' {
			tok, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			name := tok.String() // before the next read voids the token
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			m[name] = v
		}
		_, err := dec.ReadToken()
		return m, err
	case '[':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		a := []node{}
		for dec.PeekKind() != ']' {
			v, err := parseValue(dec)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		_, err := dec.ReadToken()
		return a, err
	default:
		v, err := dec.ReadValue()
		if err != nil {
			return nil, err
		}
		return slices.Clone(v), nil
	}
}

// strip drops the volatile members, everywhere in the tree.
func strip(n node) node {
	switch v := n.(type) {
	case map[string]node:
		out := make(map[string]node, len(v))
		for k, x := range v {
			if !volatileKeys[k] {
				out[k] = strip(x)
			}
		}
		return out
	case []node:
		out := make([]node, len(v))
		for i, x := range v {
			out[i] = strip(x)
		}
		return out
	}
	return n
}

// encode writes n with object members sorted by name and no insignificant space: one answer, one byte string.
func encode(buf *bytes.Buffer, n node) {
	switch v := n.(type) {
	case map[string]node:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			b, _ := json.Marshal(k)
			buf.Write(b)
			buf.WriteByte(':')
			encode(buf, v[k])
		}
		buf.WriteByte('}')
	case []node:
		buf.WriteByte('[')
		for i, x := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			encode(buf, x)
		}
		buf.WriteByte(']')
	case jsontext.Value:
		c := slices.Clone(v)
		if err := c.Canonicalize(); err == nil {
			buf.Write(c)
		} else {
			buf.Write(v)
		}
	}
}

// canonical is the answer as compared: volatile members dropped, members sorted, compact.
func canonical(raw []byte) ([]byte, error) {
	n, err := parse(raw)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	encode(&buf, strip(n))
	return buf.Bytes(), nil
}

// opAnswer is what one page op answered: every call's canonical result in order, as one JSON array.
func opAnswer(results [][]byte) []byte {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i, r := range results {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.Write(r)
	}
	buf.WriteByte(']')
	return buf.Bytes()
}

func hashOf(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:12])
}

// firstDifference names the first place two canonical answers differ, as a path like [2].items[14].title, with
// both values shortened; "" when they are the same.
func firstDifference(a, b []byte) string {
	na, errA := parse(a)
	nb, errB := parse(b)
	if errA != nil || errB != nil {
		return "(not JSON)"
	}
	return diff("", na, nb)
}

func diff(path string, a, b node) string {
	switch va := a.(type) {
	case map[string]node:
		vb, ok := b.(map[string]node)
		if !ok {
			return describe(path, a, b)
		}
		keys := map[string]bool{}
		for k := range va {
			keys[k] = true
		}
		for k := range vb {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		slices.Sort(sorted)
		for _, k := range sorted {
			x, okA := va[k]
			y, okB := vb[k]
			p := path + "." + k
			switch {
			case !okA:
				return p + ": only in the new answer: " + short(y)
			case !okB:
				return p + ": only in the old answer: " + short(x)
			}
			if d := diff(p, x, y); d != "" {
				return d
			}
		}
		return ""
	case []node:
		vb, ok := b.([]node)
		if !ok {
			return describe(path, a, b)
		}
		for i := range min(len(va), len(vb)) {
			if d := diff(path+"["+strconv.Itoa(i)+"]", va[i], vb[i]); d != "" {
				return d
			}
		}
		if len(va) != len(vb) {
			return fmt.Sprintf("%s: %d items before, %d now", path, len(va), len(vb))
		}
		return ""
	default:
		var x, y bytes.Buffer
		encode(&x, a)
		encode(&y, b)
		if bytes.Equal(x.Bytes(), y.Bytes()) {
			return ""
		}
		return describe(path, a, b)
	}
}

func describe(path string, a, b node) string {
	return path + ": " + short(a) + " before, " + short(b) + " now"
}

func short(n node) string {
	var buf bytes.Buffer
	encode(&buf, n)
	s := buf.String()
	if len(s) > 120 {
		s = s[:117] + "..."
	}
	return strings.ReplaceAll(s, "\n", " ")
}
