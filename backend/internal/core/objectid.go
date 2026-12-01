package core

import (
	"errors"
	"fmt"
	"strings"
	"unique"
)

// ErrInvalidObjectID reports a string that is not a lowercase hex git object id.
var ErrInvalidObjectID = errors.New("invalid object id")

// ObjectID is the id of a git commit, tree or tag object. It follows ContentOID's rules (40 or 64 lowercase hex
// characters, interned, zero value means "none") but is a separate type, so a commit id cannot be passed where a
// blob id is expected (decisions/m2-go-01-object-ids.md).
type ObjectID struct {
	h unique.Handle[string]
}

// ParseObjectID validates s (lowercase hex, 40 or 64 characters, as git prints object ids).
func ParseObjectID(s string) (ObjectID, error) {
	if (len(s) != sha1HexLen && len(s) != sha256HexLen) || !isLowerHex(s) {
		return ObjectID{}, fmt.Errorf("%w: %q", ErrInvalidObjectID, s)
	}
	return ObjectID{h: unique.Make(s)}, nil
}

// String returns the hex form, or "" for the zero value.
func (o ObjectID) String() string {
	if o.IsZero() {
		return ""
	}
	return o.h.Value()
}

// IsZero reports whether o is the zero value.
func (o ObjectID) IsZero() bool {
	return o.h == unique.Handle[string]{}
}

// Algo returns the object format the id belongs to; the zero value returns 0.
func (o ObjectID) Algo() HashAlgo {
	switch len(o.String()) {
	case sha1HexLen:
		return HashSHA1
	case sha256HexLen:
		return HashSHA256
	default:
		return 0
	}
}

// Compare orders ids by their hex form; the zero value sorts first.
func (o ObjectID) Compare(p ObjectID) int {
	return strings.Compare(o.String(), p.String())
}

// MarshalText encodes the id as hex.
func (o ObjectID) MarshalText() ([]byte, error) {
	return []byte(o.String()), nil
}

// UnmarshalText decodes and validates an id. An empty input decodes to the zero value.
func (o *ObjectID) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*o = ObjectID{}
		return nil
	}
	parsed, err := ParseObjectID(string(text))
	if err != nil {
		return err
	}
	*o = parsed
	return nil
}
