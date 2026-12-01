package core

import (
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidDocUID reports a string that is not a document identity.
var ErrInvalidDocUID = errors.New("invalid doc uid")

// DocUIDKind says how a document identity was minted (APP_DESIGN §9.1).
type DocUIDKind int

// The three kinds, each with its own prefix.
const (
	// DocCommitted is a doc first seen on the default branch's first-parent history (`d_`).
	DocCommitted DocUIDKind = iota + 1
	// DocBranchOnly is a doc that exists only on a non-default snapshot (`b_`).
	DocBranchOnly
	// DocProvisional is an uncommitted doc (`p_`).
	DocProvisional
)

const docUIDDigestLen = 20

// lowerBase32 is RFC 4648 base32 in lowercase without padding (decisions/m0-base32-alphabet.md).
var lowerBase32 = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// DocUID is a stable document identity: a kind prefix plus the first 20 characters of
// base32(sha256(input)), byte-for-byte the same as the Swift PlumbCore.DocUID. The zero value means "no doc".
type DocUID struct {
	s string
}

// CommittedDocUID mints `d_` + digest(originCommitOID ":" originPath).
func CommittedDocUID(originCommitOID string, originPath RepoPath) DocUID {
	return DocUID{s: "d_" + docDigest(originCommitOID+":"+originPath.String())}
}

// BranchOnlyDocUID mints `b_` + digest(repoID ":" path ":" firstCommitOID).
func BranchOnlyDocUID(repoID string, p RepoPath, firstCommitOID string) DocUID {
	return DocUID{s: "b_" + docDigest(repoID+":"+p.String()+":"+firstCommitOID)}
}

// ProvisionalDocUID mints `p_` + digest(repoID ":" path ":" firstSeen in Unix milliseconds).
func ProvisionalDocUID(repoID string, p RepoPath, firstSeen time.Time) DocUID {
	return DocUID{s: "p_" + docDigest(repoID+":"+p.String()+":"+strconv.FormatInt(firstSeen.UnixMilli(), 10))}
}

func docDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return lowerBase32.EncodeToString(sum[:])[:docUIDDigestLen]
}

// ParseDocUID validates s: a `d_`, `b_` or `p_` prefix and 20 lowercase base32 characters.
func ParseDocUID(s string) (DocUID, error) {
	if kindOf(s) == 0 || len(s) != 2+docUIDDigestLen || !isLowerBase32(s[2:]) {
		return DocUID{}, fmt.Errorf("%w: %q", ErrInvalidDocUID, s)
	}
	return DocUID{s: s}, nil
}

func kindOf(s string) DocUIDKind {
	switch {
	case strings.HasPrefix(s, "d_"):
		return DocCommitted
	case strings.HasPrefix(s, "b_"):
		return DocBranchOnly
	case strings.HasPrefix(s, "p_"):
		return DocProvisional
	default:
		return 0
	}
}

func isLowerBase32(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}

// Kind returns how the identity was minted; the zero value returns 0.
func (d DocUID) Kind() DocUIDKind {
	return kindOf(d.s)
}

// String returns the identity (`d_…`), or "" for the zero value.
func (d DocUID) String() string {
	return d.s
}

// IsZero reports whether d is the zero value.
func (d DocUID) IsZero() bool {
	return d.s == ""
}

// Compare orders identities by their string form; the zero value sorts first.
func (d DocUID) Compare(e DocUID) int {
	return strings.Compare(d.s, e.s)
}

// MarshalText encodes the identity as its string form.
func (d DocUID) MarshalText() ([]byte, error) {
	return []byte(d.s), nil
}

// UnmarshalText decodes and validates an identity. An empty input decodes to the zero value.
func (d *DocUID) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*d = DocUID{}
		return nil
	}
	parsed, err := ParseDocUID(string(text))
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}
