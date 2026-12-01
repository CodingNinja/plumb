// Package ledgerview is the LedgerSnapshot of APP_DESIGN §10.0: an immutable, sorted copy of the ledger rows the L2
// engines read, taken once per L2 pass so that L2 output is a function of (L1, ledger_hash, as_of).
//
// It holds one row type per ledger table it copies (§10.0 line 4260: verifications and their lockfile entries,
// finding states of every actor kind, doc and subsystem overrides, suppressions, refutations with revoked_at,
// accepted registrations, agent session windows, attention marks, alignment marks, the latest doc anchor per doc
// and doc aliases) plus the inbox marks, decision tripwires and directive confirmations that M5 reads, so M5 never
// edits this package.
//
// Rows are plain values: ids, oids and paths are strings, instants are int64 Unix ms UTC, and the snapshot is per
// repository, so rows carry no repo_id or org_id. A NULL TEXT column is "" and a NULL instant is 0 (every real
// instant is after 1970); the field comments name the nullable columns.
//
// This package is pure (enginepurity applies). It has constructors only: the canonical encoding, the hash
// (meta.ledger_hash) and the derivation views (human-only rows, effective states) are m4-04's; the store reader
// that fills a snapshot is m4-11's.
package ledgerview
