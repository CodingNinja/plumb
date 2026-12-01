package ignore

import (
	"bytes"
	"path"
	"strings"
)

// The content limits of §10.2's always-ignored list.
const (
	// MaxKnowledgeSize: a knowledge file (Markdown and the like) larger than this is never indexed.
	MaxKnowledgeSize = 5 << 20
	// MaxSourceSize: a source file larger than this is source-only. Plain folders skip nothing between the two
	// limits: the indexer marks such a file source-only itself.
	MaxSourceSize = 2 << 20
	// BinaryWindow is how much of the start of a file is searched for a NUL byte.
	BinaryWindow = 8 << 10

	lfsFirstLine = "version https://git-lfs.github.com/spec/v1"
)

// Skip says why a file's content is never indexed.
type Skip string

// The skip reasons.
const (
	SkipNone     Skip = ""
	SkipTooLarge Skip = "too_large"
	SkipBinary   Skip = "binary"
	SkipLFS      Skip = "lfs_pointer"
)

// SkipContent applies the content rules of §10.2 to a file of the given size whose first bytes are head (at most
// BinaryWindow of them are looked at): larger than MaxKnowledgeSize, a NUL byte in the first BinaryWindow bytes, or
// a Git LFS pointer. It returns SkipNone for a file that is to be read.
func SkipContent(size int64, head []byte) Skip {
	if size > MaxKnowledgeSize {
		return SkipTooLarge
	}
	head = head[:min(len(head), BinaryWindow)]
	if bytes.IndexByte(head, 0) >= 0 {
		return SkipBinary
	}
	if rest, ok := bytes.CutPrefix(head, []byte(lfsFirstLine)); ok && (len(rest) == 0 || rest[0] == '\n' || rest[0] == '\r') {
		return SkipLFS
	}
	return SkipNone
}

// AlwaysIgnored reports whether the slash-separated relative path is on top of every ignore file: the name of any
// path element is ".git" (the git directory, or a worktree's .git file), or the last element is a secret-looking
// file name (Secret). A secret is never read. isDir says the path is a directory; secret names apply to files only.
func AlwaysIgnored(p string, isDir bool) bool {
	for el := range strings.SplitSeq(p, "/") {
		if el == ".git" {
			return true
		}
	}
	return !isDir && Secret(p)
}

// Secret reports whether the last element of p names a file that may hold credentials: .env (and .env.* except the
// documentation variants .env.example, .env.sample and .env.template), *.pem, *.p12, *.key, *.keystore, id_rsa*,
// credentials*.json. Names compare case-insensitively.
func Secret(p string) bool {
	name := strings.ToLower(path.Base(p))
	switch {
	case name == ".env":
		return true
	case strings.HasPrefix(name, ".env."):
		switch name {
		case ".env.example", ".env.sample", ".env.template":
			return false
		}
		return true
	case strings.HasSuffix(name, ".pem"), strings.HasSuffix(name, ".p12"), strings.HasSuffix(name, ".key"),
		strings.HasSuffix(name, ".keystore"):
		return true
	case strings.HasPrefix(name, "id_rsa"):
		return true
	case strings.HasPrefix(name, "credentials") && strings.HasSuffix(name, ".json"):
		return true
	default:
		return false
	}
}
