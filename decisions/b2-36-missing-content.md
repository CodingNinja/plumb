# b2-36: Today said "Nothing needs you" on telltale: a missing content row stopped the checks

## Context
`make try-real` on ~/www/telltale: Today showed "Nothing needs you today" with Findings 0. The log said
`claimstates: symbols of 2fa6ac5c…: store: not found: content 2fa6ac5c…` and then 15 engines were skipped, first on
`branch:refs/heads/master`, then on the active worktree (`failed=[]`).

## Root cause (measured)
1. **Trigger is data, not the worktree.** 2fa6ac5c is the committed blob of `workbench/telltale_workbench/scenario/runner.py`
   (telltale's working tree has only untracked files: `runs/`, `capture/c6-sniffer/components/`, a `.code-workspace`).
   The PO's try-real data dir keeps its ledger across runs, and that ledger holds a human verification (made earlier
   today) whose lockfile names symbols, including `…/scenario/runner.py::Runner`. ix-02's 762 findings came from a
   fresh ledger without it, which is why it looked like a regression.
2. **Progressive cold index stores source content tier by tier** (mp-23/lead-87). The default snapshot's first L2
   runs while later source tiers are pending, so runner.py has no `contents` row yet. `claimstates`' depChecker called
   `Contents.Symbols` directly (not through the srcGate'd Extractor) and treated `ErrNotFound` as a hard error, so the
   engine failed and every engine reading claim states (findings, attention, …) was skipped. validity and freshness
   already treated a missing row as "not extracted"; claimstates (m5-11) never did.
3. **The failure leaked to the next snapshot.** `Pipeline.notComputed` was reset once per `deriveAndPublish`, not per
   snapshot (b2-06 made derive per snapshot), so the worktree skipped the same 16 engines without failing anything.

## Decision
- claimstates: a symbol dependency on a content with no stored row (or a zero oid) counts as unchanged, like a literal
  in an unreadable file; one WARN per run gives the count. The tier that stores the file derives again. Real store
  errors still fail the engine.
- pipeline: `notComputed` resets per snapshot; `Pipeline.ChecksIncomplete()` records, per snapshot view id, which
  engines did not run (failed, then skipped), until a later derive of that snapshot runs them all. INFO line
  `pipeline: snapshot published snapshot=… not_computed=N` for the priority snapshots.
- protocol: `TodaySummary.checks_incomplete` (ChecksIncomplete: repo, snapshot label, engines, reason) and headline
  template `checks_incomplete` ("Plumb couldn't finish checking main.") instead of all_quiet when the queue is empty.
  The sidebar's Findings/Today counts stay `not_computed` when the findings/attention engines did not run.
- Mac Today: a calm notice "Some checks of main didn't run, so Today may be missing items." with Try Again
  (repos.reconcile) and Show Activity (Window > Indexing Activity's popover).

## Not done (and why)
- "Keep the previous published output on an engine failure": `BeginL2` clears the snapshot's findings and L2 rows
  before any L2 engine runs, in committed units, so keeping the old rows needs a staged/transactional L2 write. That is
  a store change; left for a follow-up. The read side is honest instead (checks_incomplete).
- The brief's copy "Showing what it found on main" assumes a worktree fallback; Today reads only the default snapshot,
  so the notice names the snapshot that was not fully checked.

## Revisit if
Another engine reads `Contents.*` for source files during a pending tier (grep `Contents.` in derive), or L2 writes
become transactional (then keep the last complete output).
