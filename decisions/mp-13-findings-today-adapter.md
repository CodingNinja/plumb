# mp-13: findings and Today adapter

## Context
mp-13 serves findings.list/get/setState, today.get/list/ack, finding pins, the today topic and the finding and
needs-you counts from M4's stores (FindingReader, attention items, the ledger snapshot).

## Decisions
- Ids: finding and Today item ids are `<repo id>.<fingerprint or item key>` (a repo id is a UUID, so the first dot ends it).
- Reaching the stores: `kit.As[store.FindingReader](repo.Index())` and `kit.As[store.LedgerSnapshotReader](rt.Ledger())`.
  The daemon wraps both handles (daemon/l2findings.go; two small hunks in runtime.go and runtime_repo.go, granted by the lead).
- Effective state: newest human or companion ledger row over the engine's default; reopened when the row asked for it and the
  evidence hash changed; a suppression match shows `suppressed` when no ledger row applies; agent rows are only "Agent says".
- Rule titles, categories and severities come from M4's catalogue; an unknown rule shows its id string, an unknown category is
  shown as `quality` (the client's enum is closed). No switch over rule ids.
- Today sections: the attention items of the default snapshot (the engine already drops closed findings). The human's newest
  attention mark files an item: acknowledged, done or reviewed is RESOLVED, a snooze that has not run out is LATER, anything
  else NEEDS YOU. LATER is therefore only snoozes until M5 adds the attention budget. Marks are read across human actors (v1 has
  one user); the personal-by-actor split is M5's.
- Attention kinds with no card of their own: `reattach` and `conflict` are shown as conflicts; an unknown kind as a significant
  change titled by its key (S54).
- The today topic is per repository (repo_id required; an all-repositories stream answers invalid_params until it is built). It
  follows the index feed's `findings` and `attention` entities, diffs the queue and sends added/updated/removed and the summary.
  The feed gives one event per change, so the events of a change beyond the first wait for the next change of the repository
  (an L2 publish writes several). today.ack changes only ledger marks, which do not touch the index feed, so an acknowledged item
  leaves the topic at the next findings or attention change; the ack's result already says it is gone.
- Counts: `repos.summary` Today and Findings, and the row's needs_you_count, top item and health (calm/needs_you unless paused or
  lost access) come from a SummaryCounter that removes the names from not_computed.
- Pins: one finding pin per open finding with a subject line in the document; the block is the top-level block whose range
  starts at or before that line, the range the finding's line(s) (to the end of evidence starting on it).
- L2 hook (daemon/l2hook.go): runs M4's `Pipeline.DeriveL2`; daemon/l2feed.go listens to the ledger change feed and queues a
  refresh for judgment rows of the repository, however written.

## Revisit if
M5 adds the attention budget, personal marks or an all-repositories stream, or the feed delivers several events per change.
