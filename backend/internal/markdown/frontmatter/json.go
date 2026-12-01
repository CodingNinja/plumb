package frontmatter

import (
	"encoding/json/v2"
	"fmt"

	"plumb.app/backend/internal/markdown/doc"
)

// JSON encodes fm for the contents.frontmatter column: deterministic, keys in
// document order, empty collections as [] never null. nil gives nil (SQL NULL).
func JSON(fm *doc.Frontmatter) ([]byte, error) {
	if fm == nil {
		return nil, nil
	}
	b, err := json.Marshal(fm, json.Deterministic(true), json.FormatNilSliceAsNull(false))
	if err != nil {
		return nil, fmt.Errorf("frontmatter: encode: %w", err)
	}
	return b, nil
}

// ErrorJSON encodes a frontmatter_error message for its column; "" gives nil.
func ErrorJSON(msg string) ([]byte, error) {
	if msg == "" {
		return nil, nil
	}
	b, err := json.Marshal(msg, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("frontmatter: encode error: %w", err)
	}
	return b, nil
}
