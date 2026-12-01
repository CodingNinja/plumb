package core

import (
	"errors"
	"fmt"
	"strings"
	"unique"
)

// ErrInvalidContentOID reports a string that is not a lowercase hex git object id.
var ErrInvalidContentOID = errors.New("invalid content oid")

// HashAlgo is the object format of a git repository.
type HashAlgo int

// The two object formats git supports.
const (
	HashSHA1   HashAlgo = 1
	HashSHA256 HashAlgo = 2
)

const (
	sha1HexLen   = 40
	sha256HexLen = 64
)

// ContentOID is a git blob object id: 40 lowercase hex characters in SHA-1 repositories, 64 in SHA-256 ones.
// Values are interned, so == is a pointer comparison. The zero value means "no object".
type ContentOID struct {
	h unique.Handle[string]
}

// ParseContentOID validates s (lowercase hex, 40 or 64 characters, as git prints object ids).
func ParseContentOID(s string) (ContentOID, error) {
	if (len(s) != sha1HexLen && len(s) != sha256HexLen) || !isLowerHex(s) {
		return ContentOID{}, fmt.Errorf("%w: %q", ErrInvalidContentOID, s)
	}
	return ContentOID{h: unique.Make(s)}, nil
}

func isLowerHex(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// String returns the hex form, or "" for the zero value.
func (o ContentOID) String() string {
	if o.IsZero() {
		return ""
	}
	return o.h.Value()
}

// IsZero reports whether o is the zero value.
func (o ContentOID) IsZero() bool {
	return o.h == unique.Handle[string]{}
}

// Algo returns the object format the id belongs to; the zero value returns 0.
func (o ContentOID) Algo() HashAlgo {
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
func (o ContentOID) Compare(p ContentOID) int {
	return strings.Compare(o.String(), p.String())
}

// MarshalText encodes the id as hex.
func (o ContentOID) MarshalText() ([]byte, error) {
	return []byte(o.String()), nil
}

// UnmarshalText decodes and validates an id. An empty input decodes to the zero value.
func (o *ContentOID) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*o = ContentOID{}
		return nil
	}
	parsed, err := ParseContentOID(string(text))
	if err != nil {
		return err
	}
	*o = parsed
	return nil
}
