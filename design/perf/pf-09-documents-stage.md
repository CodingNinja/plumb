# pf-09: where the documents stage spends its time

Ticket pf-09, 2026-11-30. No code change: the profile (log evidence below) shows the documents pass is not the cost.

## What the brief assumed vs what the log shows

The brief read `cold_documents` (8.5 min for 655 documents) as "the documents pass is slow, ~0.8 s per document".
`cold_documents` is not the documents pass: it is the time from the start of the run to the end of the whole tip stage
(`stages.go` `tipStage`: knowledge contents, documents, other files, links, L1, L2 derive, publish).

The installed plumbd's own log (`plumbd.log`, a cold index of the 703-document repository, 2026-11-30 02:31, read only;
the data dir was not touched):

| Time | What | Elapsed since start |
|---|---|---|
| 02:31:11.1 | cold index starts | 0 |
| 02:31:12.3 | history ingested (tip commit, 1.2 s) | 1.2 s |
| 02:31:14.9 | `docs pass done` cold=true, 768 commits, 703 documents; `first_useful` published | 3.9 s |
| 02:32:54 | links and derive still running (reattach step ends) | ~103 s |
| 02:33:13 | snapshot published | ~122 s |
| 02:33:46 | `cold_documents` published | 155.6 s |

So the documents pass (docs/*.go, `docs pass done`) took about 2.5 s of the 155.6 s (1.6 %). The other ~98 % is after
the documents are published: links, the L1 and L2 derive engines and their publishes (and, on the same machine, the
other repository's symbol parsing running at the same time). The same shape holds for the other cold runs in the log
(cold_documents 140 to 184 s, first_useful 3 to 6 s). The 8.5 minute figure in the brief is the same stage on a more
loaded machine.

## What I read in the documents pass

`docs/pass.go`, `chain.go`, `output.go`, `write.go`, `snapshots.go`, `tip.go`: no child processes (no `exec` anywhere in the
package; the `wait4` in the brief's sample comes from the git ingest and content passes, not from here). Its queries are
paged reads, one `CommitFiles` per knowledge-touching commit (768 at most here) and one `Revisions` read per stored
document only when a recompute replaces stored non-provisional documents. Nothing in it is quadratic in documents. I changed
none of it: with the pass at ~2.5 s, a change here cannot move `cold_documents` and would risk the
incremental-equals-cold reference tests for nothing.

## Next hotspot (not this ticket)

Profile the derive stage (`completeStage` -> `links`, `deriveAndPublish`) with pf-01's pprof socket on a copy of the
data dir under `.build/` while a cold index runs; pf-07 already fixed `entryPoints` and named `constraints` as next.
Measure before and after with the read bench and `-compare`.
