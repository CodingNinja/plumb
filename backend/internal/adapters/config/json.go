package config

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
)

type jsonReader struct {
	d *jsontext.Decoder
}

func parseJSON(src []byte, depth int) (*Node, error) {
	d := jsontext.NewDecoder(bytes.NewReader(src), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	r := &jsonReader{d: d}
	if d.PeekKind() != '{' {
		if _, err := d.ReadValue(); err != nil && err != io.EOF { //nolint:errorlint // io.EOF is returned unwrapped by the decoder
			return nil, fmt.Errorf("%w: json: %w", ErrSyntax, err)
		}
		return &Node{Kind: Mapping}, nil
	}
	n, err := r.value(depth)
	if err != nil {
		return nil, fmt.Errorf("%w: json: %w", ErrSyntax, err)
	}
	return n, nil
}

func (r *jsonReader) value(depth int) (*Node, error) {
	switch r.d.PeekKind() { //nolint:exhaustive // every other kind is a scalar read below
	case '{':
		if depth < 1 {
			return &Node{Kind: Mapping}, r.d.SkipValue()
		}
		return r.object(depth)
	case '[':
		return &Node{Kind: Sequence}, r.d.SkipValue()
	}
	raw, err := r.d.ReadValue()
	if err != nil {
		return nil, err
	}
	if raw.Kind() == '"' {
		s, err := unquote(raw)
		return &Node{Kind: Scalar, Text: s}, err
	}
	if raw.Kind() == 'n' {
		return &Node{Kind: Scalar}, nil
	}
	return &Node{Kind: Scalar, Text: string(raw)}, nil
}

func (r *jsonReader) object(depth int) (*Node, error) {
	out := &Node{Kind: Mapping}
	if _, err := r.d.ReadToken(); err != nil { // '{'
		return nil, err
	}
	for r.d.PeekKind() != '}' {
		raw, err := r.d.ReadValue() // the key, quotes included
		if err != nil {
			return nil, err
		}
		key, err := unquote(raw)
		if err != nil {
			return nil, err
		}
		e := Entry{Key: key, Start: int(r.d.InputOffset()) - len(raw)}
		if e.Value, err = r.value(depth - 1); err != nil {
			return nil, err
		}
		e.End = int(r.d.InputOffset())
		out.Entries = append(out.Entries, e)
	}
	_, err := r.d.ReadToken() // '}'
	return out, err
}

func unquote(raw jsontext.Value) (string, error) {
	var s string
	err := json.Unmarshal(raw, &s)
	return s, err
}
