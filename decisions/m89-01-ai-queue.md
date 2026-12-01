# m89-01: the Go AI job queue (decisions)

Spec: APP_DESIGN §11.1-11.5, §11.12, §11.13; AM1 §5.7. Code: backend/internal/intelligence, backend/internal/service/ai.

1. **Offers ride a subscription, not a new server notification.** AM1 §5.7 says workers "receive `ai.job.offer`
   notifications". plumb.v1's only server notifications are `sub.event`/`sub.reset` (AM1 §5.5), so a worker
   subscribes to topic `ai.jobs {worker_id}` and each offer is a `sub.event` of kind `ai.job.offer.v1`. Same
   message, no session change, back-pressure and resume for free, and the event kind is a versioned catalogue
   entry (seam 21). The worker's lifetime is that subscription: when it ends (app quits, socket drops) the worker
   is unregistered and its claimed jobs go back to the queue.
2. **Worker ops are idempotent writes with `x-permission principal`, `x-human-only`.** The generator requires every
   non-read op to be an idempotent write with `_meta` WriteMeta. Human-only keeps agents (MCP) from registering as a
   worker and receiving repository text. A worker is bound to the principal that registered it; other principals'
   claim/complete calls answer `accepted: false`.
3. **`ai.activity` takes a required `repo_id`.** Reads in area shell must carry `_meta` ResultMeta, which needs a
   repository snapshot. Settings › Intelligence shows router activity per repository anyway (§11.5).
4. **x-area shell** for all ai.* ops: the generator's area list is fixed (cmd/plumb-protogen, not in scope). An
   `ai` area would be cleaner; it is a generator change for later.
5. **Cache migration 0003_ai_queue** (lead grant, additive): `ai_jobs` gains `input`, `state`, `worker_id`,
   `lease_until` so the queue survives a restart; new `ai_subject_results` maps (repo, subject, task, audience) to the
   analysis of the subject's latest input, because `ai_analyses` is keyed by content only (two documents with the
   same text share one result; branch switches are cache hits).
6. **Cache lookup ignores the model generation.** The spec's CacheKey includes provider model and generation, and
   results are stored under that key. On enqueue the router serves the newest ok result for (task, prompt version,
   input hash, audience) from any generation: §11.2 says an old generation's results keep showing until recomputed.
   Marking them `superseded_by_version` and the lazy "refreshing" recompute are not built (see the handoff).
7. **Scheduler v1:** interactive and visible jobs run whenever the model is ready (someone is waiting); inbox,
   agent review, backfill and speculative run only on power and after 2 min idle. The worker signals power, idle
   and model state (`ai.worker.register` conditions, then `ai.worker.conditions` on every change). One job at a time
   per worker (§11.2 ≤ 1 in-flight). Thermal, battery, Low Power Mode and budgets stay v1.1.
   **Amended 2026-11-28 (PO):** the power and idle rules are off. Every job runs as soon as the model is ready, on
   battery and while the user is active; pre-emption still puts interactive work first. The old rule is commented
   out in `Conditions.Allows` (router.go) for the coming Low Power Mode. The worker still reports power and idle.
8. **Validator rules** (validate.go): every citation must resolve to the input's evidence (role-checked for
   change.explain old/new); bad citations are removed, and an item with none left is dropped; a sentence that cites
   only hedged evidence ("might", "proposed", "should", …) must keep an uncertainty word or quote the hedging words,
   else it is dropped (answers, fix prompts, changes) or the whole summary is rejected; contradiction verdicts need
   an exact (case/whitespace/quote-folded) quote of cited evidence; fix prompts need a cited acceptance check;
   every model string is control-stripped, whitespace-folded and capped at 600 characters (§11.13). A rejected
   output is stored as `failed` (never shown) with the reason in notes.
9. **AI off = nothing queued.** `Policy.Enabled=false` makes Enqueue return `skipped: ai_off` without writing any row,
   and `ai.results.get` returns no results even if older ones are cached. There is no Settings key for AI yet
   (settings package not in scope); `daemon.Config.AIOff` turns the router off entirely.
10. **Replay recordings** live at `backend/tests/ai/testdata/replay/<task>/v<prompt version>/<input hash>.json`; a
    prompt version bump finds no recording and fails `make eval-replay` until re-recorded (`-update`).
11. **Index-time enqueue reads the index change feed** (daemon/ai_feed.go), not pipeline.Settled (which carries only
    counts and is outside scope). A settle pokes a per-repository listener; it waits 20 s after the last settle (at
    most 2 min while settles keep coming: §11.5's "inbox jobs debounced 20 s", applied per repository rather than
    per path), then reads the feed from its cursor. Only the default snapshot (feed view `primary`) counts:
    `snapshot_document` upserts → `doc.summarize` (backfill); a `findings` row → `duplicate.adjudicate` (inbox) /
    `contradiction.check` (backfill) for the candidate rules `duplication.exact@1`, `duplication.near@2`,
    `consistency.claim_value_conflict@1`. The feed only shows committed rows, so facts commit before enqueue (P4).
12. **One pass queues at most 200 documents** (the most recently changed) and 200 candidate findings; a cold index
    of a large repository therefore does not queue a summary per document. The rest are summarised on demand
    (ai.request, or when a card or the reader asks; spec line 4922 "card, reader or briefing needs a summary").
13. **The listener's cursor starts at the feed head when the runtime opens** and is not persisted: what changed
    while plumbd was down is queued the next time it changes, or on demand. An index swap (rebuild) restarts the
    cursor at the new feed's head. An expired cursor (compacted feed) restarts at the head, logged.
14. **`Router.EnqueueChanged`** skips a subject already bound to the same input hash (queued, running or answered),
    so a settle that leaves a document as it was writes no job and no activity row. A skipped binding is retried.
15. **change.explain is not queued at index time yet**: the feed row carries no previous content, and diffing the
    newest 50 doc commits needs a commit-level reader; left as Remaining.
16. **`ai.request` (plumb.v1 1.4.0)**: the app asks for one hypothesis now. The daemon builds the input from the index
    (the caller sends no text, so nothing unindexed reaches a model): doc.summarize (subject doc), fix.prompt.draft,
    duplicate.adjudicate, contradiction.check (subject finding; the adjudication task must match the finding's rule,
    else invalid_params), answer.cite (subject area = a folder path; the first 10 documents under it, 4 opening
    sentences each, scanning at most 5,000 snapshot rows). Priority interactive (default) or visible only. Answers
    arrive through ai.results.get. A subject with no readable text answers `skipped` / `no_input`; AI off answers
    `skipped` / `ai_off` and reads nothing. `x-idempotent: false` (repo:read; a repeat dedupes in the queue). The
    full explainArea resolution (system names, aliases, vocabulary, §12 line 5188) is M13; the folder form is the
    v1 slice. The briefing narrative is not served by ai.request (the briefing engine's rows are its input; Remaining).
17. **Evidence shapes** (intelligence/evidence): document sentences skip front matter, fenced code, HTML comments and
    table rules, keep headings and list items as sentences, cut at 400 bytes; refs `doc:<uid>#S<n>`, hash = content
    oid. Finding evidence refs are `file:<path>#L<start>-<end>` (the finding row stores paths, not doc uids);
    duplicate roles are candidate numbers by first-seen document, contradiction roles `a`/`b` (first two documents,
    or first excerpt against the rest within one document; a third document's excerpts are dropped).
18. **change.explain at index time** (supersedes 15): a pass queues, at inbox priority, an explanation of the latest
    commit of each of the newest 50 changed documents (§11.4 "newest 50 doc commits; older on demand"). The input
    comes from the document's newest revision (`Revisions` page of 1), which must carry the snapshot's content (an
    uncommitted edit is not a commit) and both a previous and a new content oid (additions and deletions are not
    explained); both blobs are read locally (dataless → skipped). Evidence (evidence.Change) is only what differs:
    sentences of the old version the new one lacks (role `old`) and the reverse (role `new`), counted as multisets,
    each section's run led by its heading; half the evidence budget per side, a side that needs less leaves the rest
    to the other. A whitespace- or code-only edit has no evidence and is not queued. Subject `change`,
    `<doc uid>@<commit>`. Older commits: `ai.request` with that subject (scans at most 500 revisions).
19. **The briefing narrative** is answer.cite mode `briefing` over the default snapshot's deterministic briefing
    (index.briefings, stage deterministic): one plain fact per briefing line (counts, read first, systems, active
    decisions, work in progress, thin spots, …), refs `briefing:<field>#<n>`, hash = sha256 of the briefing JSON.
    A pass queues it at **inbox** priority when the feed shows the `briefings` view changed (a background pass never
    runs the model on battery); the app asks for it at visible priority with `ai.request` (subject `briefing`, id
    `default`) while Today is on screen, which joins the queued job. Subject id is always `default` (the folder
    snapshot's name is empty, and only the default snapshot is narrated).
20. **Settings keys `ai.enabled` (service) and `ai.repo_enabled` (repository)**, bools, default on (lead grant for
    core/settings/schema.go). Names are unique in the schema, so the repository key is not also `ai.enabled`.
    Off for either: nothing is queued, `ai.results.get` answers nothing, availability `disabled`, and jobs already
    queued are parked (never offered) until AI is back on. No key for on-device only: v1 forces it. Either only
    takes effect while Apple Intelligence is on in macOS (the worker reports when it is not).
21. **Model-generation change** (supersedes the "not built" part of 6): when an on-device worker registers with a
    generation, every ok result of that provider from another generation is marked `superseded_by_version` (set to
    the row's own prompt version: the recompute runs that prompt on the new generation). Superseded rows are not
    cache hits, but `ai.results.get` keeps showing them with `refreshing: true` (new optional field on
    AISubjectResult, plumb.v1 1.5.0). Viewing one queues its recompute at visible priority from the input now kept
    in each result's manifest (lazy and most-viewed first: only what is looked at is recomputed); unviewed results
    are recomputed when their subject next changes. A result stored before inputs were kept refreshes on change only.
22. **plumb.v1 1.5.0**: `ai.request` also serves change.explain (subject `change`, `<doc uid>@<commit>`, commit
    required) and answer.cite over the briefing (subject `briefing`, id `default`); `AISubjectResult.refreshing`.
