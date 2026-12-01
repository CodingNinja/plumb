package core

import (
	"crypto/sha1" //nolint:gosec // G505: git's SHA-1 object format, not a security use
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"strconv"
	"unique"
)

// HashBlob returns the git blob object id of data under the given object format: the hash of
// "blob <decimal length>\x00" followed by data, exactly what `git hash-object` prints for that content. Uncommitted
// worktree files get their content oid from it, so the same bytes have the same oid whether committed or not. An
// algorithm other than HashSHA1 or HashSHA256 returns the zero value.
func HashBlob(algo HashAlgo, data []byte) ContentOID {
	var h hash.Hash
	switch algo {
	case HashSHA1:
		h = sha1.New() //nolint:gosec // G401: git's SHA-1 object format, not a security use
	case HashSHA256:
		h = sha256.New()
	default:
		return ContentOID{}
	}
	header := make([]byte, 0, 32)
	header = append(header, "blob "...)
	header = strconv.AppendInt(header, int64(len(data)), 10)
	header = append(header, 0)
	h.Write(header)
	h.Write(data)
	return ContentOID{h: unique.Make(hex.EncodeToString(h.Sum(nil)))}
}
