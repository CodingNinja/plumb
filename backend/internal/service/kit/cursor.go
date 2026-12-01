package kit

import (
	"encoding/base64"
	"fmt"
	"strings"

	"plumb.app/backend/internal/store"
)

// cursorPrefix versions the cursor encoding, so a later format can tell its own cursors from these.
const cursorPrefix = "c1."

// EncodeCursor wraps a store cursor for list (an op method, optionally with what the list is of) into an opaque
// client cursor (S9). The empty store cursor (the last page) encodes as "".
func EncodeCursor(list string, c store.Cursor) string {
	if c == "" {
		return ""
	}
	return cursorPrefix + base64.RawURLEncoding.EncodeToString([]byte(list+"\x00"+string(c)))
}

// DecodeCursor unwraps a client cursor issued by EncodeCursor for the same list. "" is the start. A cursor that is
// malformed or was issued for another list fails with an error wrapping store.ErrInvalidCursor.
func DecodeCursor(list, cursor string) (store.Cursor, error) {
	if cursor == "" {
		return "", nil
	}
	raw, ok := strings.CutPrefix(cursor, cursorPrefix)
	if !ok {
		return "", fmt.Errorf("%w: unknown cursor format", store.ErrInvalidCursor)
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %w", store.ErrInvalidCursor, err)
	}
	got, sc, ok := strings.Cut(string(b), "\x00")
	if !ok || got != list || sc == "" {
		return "", fmt.Errorf("%w: cursor of another list", store.ErrInvalidCursor)
	}
	return store.Cursor(sc), nil
}
