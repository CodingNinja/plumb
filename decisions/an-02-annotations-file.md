# an-02: the shared annotations file in the daemon

Date: 2026-11-28 · Ticket: an-02 · Spec: APP_DESIGN §9.5, §9.1.2; greenfield T6

1. **One entry per line, canonical JSON.** Keys sorted (RFC 8785 per entry, alphabetical top level), entries ordered
   by document path, doc_uid, then the line. A judgment added or removed is one line in the preview and in git.
2. **Only a person's judgments travel.** Human, non-attested rows only; agents' attestations and phone (companion)
   states stay on the Mac. Rows read back from the file are human rows (`actor_id = annotations-file`): the file was
   written by a person's explicit export after a preview.
3. **Newest verification only.** The ledger keeps every verification; the file keeps the one the checks use per
   document (claim, section). Verifications are keyed by doc_uid and carry the full commit oid and lockfile.
4. **Ledger wins per thing judged**, including a revoked refutation (a revocation is a judgment). "Overridden"
   counts file entries the ledger judges differently; equal entries are neither added nor overridden.
5. **Tolerant reader.** Bad JSON or another version: the file is not used (status `in_use = false`), the run goes on.
   An invalid entry is left out; the rest counts. Unknown fields are ignored (forward compatible).
6. **Consent before the write.** Export records `share_annotations` (once while in force), then writes atomically
   inside the repository folder (os.Root, temp + fsync + rename). It is the only repository write.
7. **The working copy's file is the input** (main worktree), read through repo.Source, so CI's checkout counts.
