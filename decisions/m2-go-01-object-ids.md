# m2-go-01: commit and tree object ids are a separate core.ObjectID

**Context.** core/repo needs ids for commits, trees and gitlinks (Commit.OID, Parents, Tree, Ref.OID, Worktree.Head,
Facts.RootCommit, Diff and Tree arguments). core.ContentOID already parses git object ids (40 or 64 lowercase hex,
interned), but its contract is "a git blob object id": it names file content and feeds DocUIDs and snapshot rows.

**Decision.** A separate type, `core.ObjectID`, in package core next to ContentOID. It shares ContentOID's parse
rules and helpers (same lengths, the same unexported `isLowerHex`, interning, zero value means none, text
(un)marshal, Compare, Algo) but is a distinct type. Blob ids everywhere (FileChange.Blob/OldBlob, TreeEntry.Blob,
StatusEntry blobs, ReadBlob) stay ContentOID. Error: `ErrInvalidObjectID`.

**Why.** The compiler then stops a commit id being stored as a document's content id, or a blob id being walked as
history, which are easy mistakes in the indexer with both as strings of the same shape. The duplication is about 60
lines of trivial methods; a shared generic would make two exported types harder to read for no gain.

**Revisit if** a third object-id kind appears (for example tag objects needing their own semantics), or converting
between the two becomes common: then consider a generic `oid[K]` with phantom kinds.
