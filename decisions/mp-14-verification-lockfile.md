# mp-14: how documents.verification and documents.verify read the graph and the ledger

## Context
documents.verification proposes dependencies and diffs a stored lockfile against the snapshot now; documents.verify
records one. The protocol's dependency kinds are file, symbol and literal; the ledger also stores doc, config_key and so on.

## Decision
- Proposed dependencies are the document's outbound L1 edges (any rule, any edge type) whose target is a file or a
  symbol node; a document target is left out (the protocol has no document dependency). The id is "<kind>:<path or
  symbol key>"; a direct edge to a file that exists in the snapshot is checked by default, the rest are optional.
- A lockfile entry diverges when its file's content id differs from the one stored, or the file is gone. Symbol entries
  never diverge here: the graph holds no symbol hashes.
- "Last verification" is the newest whole-document verification with basis judged (a human's); agent attestations,
  claim and section verifications do not give the seal or the "verified" diff base.
- documents.verify is idempotent by outcome: the same document content, head commit, dependency set and note as the
  last verification returns that verification and records nothing (no second judgment, no refresh).
- A commit other than the scope's head fails with conflict (error.verify.head_moved), as the demo reader does.

## Why
Matches the demo semantics and uses only stores the kit reaches with kit.As; nothing here names a concrete store.

## Revisit if
Symbol hashes reach the index (then symbol entries can diverge), or the protocol gains a document dependency kind.
