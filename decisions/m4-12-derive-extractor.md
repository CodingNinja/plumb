# m4-12: derive Extractor choices

Context: the card says "committed blobs via ReadBlob, uncommitted via ReadFile" but the Extractor interface (m4-01)
is `Output(ctx, oid, path)`; it has no flag for uncommitted.

Decision:
- A zero content id means an uncommitted file: it is read with Source.ReadFile(Worktree, path). Its bytes are filed
  under their own HashBlob id (algorithm from Source.Facts), so equal bytes share one cache entry and one extraction.
  An uncommitted read always reads the file (it may have changed); only extraction is shared.
- No adapter for the file, or bytes over content.HugeBytes (the pass stores those as source only): zero Output,
  Present, nil error. Bytes still returns the bytes of a huge file.
- Any availability other than Present is returned as is, not cached, with no read of the file.
- Cache: LRU, MaxEntries 64 and MaxBytes 64 MiB (bytes only; outputs are small and bounded by the entry count). A
  content over MaxBytes alone is served but not kept. Same-content callers are serialised per entry, so one read and
  one extraction per (oid, adapter id, adapter version). A global semaphore (Concurrency, default 4) bounds reads and
  extractions in flight (S10).
- Returned bytes are shared with the cache and must not be modified.
- No per-extraction timeout: the caller's context bounds it (the content pass's own timeout is its concern).

Revisit if: engines need adapter Context (snapshot file list) in Input; or outputs get large enough to count in bytes.
