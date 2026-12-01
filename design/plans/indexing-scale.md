# Indexing at scale: the long-term plan (PO approved 2026-11-27)

## Problem (measured, b2-04, 2026-11-27)
A fresh cold index of telltale (2,171 commits, 86 snapshots after lead-85) did not reach findings in 45 min.
First screen 41 s (fixed since by b2-08: 2.1 s), documents 135 s, then 40 min in derive L1 claim-evidence writes
(`claimRecorder.ReplaceEvidence` / `deleteClaimEvidence`): 14,969 claims, 62,561 evidence rows, 112 MB. Root cause:
every snapshot is derived in full although most share almost all content with the default branch, so cost grows with
snapshots x documents instead of with what differs. Scale target: kernel-size repos (millions of commits, hundreds of
branches and worktrees).

## Targets (warn-only, measured by ix-05)
| Stage | Target on telltale | Large repo |
|---|---|---|
| First screen (provisional documents) | <= 3 s | <= 5 s |
| Default branch + active worktree findings | <= 2 min | <= 10 min |
| Each other worktree | proportional to its diff, background | same |
| UI never blocked by any of it | always | always |

## Steps
| # | Task | What | Status |
|---|---|---|---|
| 1 | b2-15 | Claim evidence shared across snapshots: unchanged content writes no new rows | running |
| 2 | ix-02 | Default branch + active worktree derive first (P1); every other worktree/branch derives in the background (P3), or at once when the user picks it in the Scope menu; its scope shows "Indexing…" until then | started |
| 3 | lead-84 (resume) | Incremental overlays: a worktree inherits the base's derived rows and recomputes only the sources it changed (plan in .worktrees/lead-84/handoffs/lead-84.md) | after b2-15 |
| 4 | ix-04 | Real documents and findings from the tip tree; the history walk becomes a P3 backfill that adds origins, lineage and timeline later (b2-08 gap: d_ ids and snapshot sync need full history today) | after 3 |
| 5 | ix-05 | Standing benchmark: cold + warm telltale and one large public repo, stage times + peak RSS + DB size, recorded per batch, warn-only | started |

Later: history depth limits and on-demand deepening, saved as design/plans/indexing-limits.md (PO 2026-11-27).

## Rules for every indexing task
- Measure before and after on the same machine state; report load. Timing checks only warn.
- No per-commit or per-snapshot process; no whole-history work on the path to the first useful screen.
- Cost of a snapshot must be proportional to its difference from its base.
- The UI always knows what is not ready yet (b2-16) and never shows "not found" for "not indexed yet".

## Open choice: which snapshots get indexed (decide after ix-02's measurement of master)
PO 2026-11-27: consider limiting which branches are indexed, or a "live" option that indexes a branch or worktree
the moment the user selects it. Options:
| Option | What | Trade-off |
|---|---|---|
| A. On demand only | Default + active worktree eagerly; any other snapshot only when picked in the Scope menu | Least work; first pick of a worktree waits (seconds once lead-84 lands); worktree-only findings (agent doc debt, "not yet in main") appear only for picked ones |
| B. Recent + on demand (lead's lean) | Default + active + recently active worktrees/branches (spec's tracked-branch rule: knowledge commits in 14 days, cap 8, plus pins) in the background; the rest on demand | Matches the spec's existing cap; Today still covers what agents are doing now |
| C. Everything in background | Current direction of ix-02 | Most complete; most CPU; scales worst with hundreds of worktrees |
Note: the spec already caps tracked branches at 8 (APP_DESIGN Settings › Repositories), but worktrees are not capped today.

## Later: search across branches (PO 2026-11-27)
Search should eventually cover other branches and worktrees, smartly. Ideas:
- **Default scope:** search the scope you are viewing.
- **Other branches:** show their results as a quiet separate section, or as badges ("also on 3 branches", "only on feature/x").
- **Duplicates:** content that is the same across branches is searched once and attributed to each branch.
- **Coverage:** only indexed branches are searched (the snapshot policy).
- **Search all branches:** a toggle or a prefix.
- **Agents:** search answers from the agent's own worktree.
Seam now: index searchable text per content blob, not per snapshot.
