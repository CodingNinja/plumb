# fp-40a: the five indexing-limits questions, answered (2026-11-28)

Context: design/plans/indexing-limits.md section 6 asked the PO five questions. The PO has not answered them
(decisions/0004-finish-plan-po-answers-2026-11-28.md, audit items D3, B20, E4/Q5), so the plan's recommendations
stand as the answers. They follow established practice: predictable CPU and disk (Photos and Mail never grow a
library silently), deterministic findings (same inputs, same findings), and "load more" made explicit (Mail,
GitKraken). The PO can overturn any of them; each one is a setting or a constant in one place.

## Answers

1. **Automatic thresholds: yes.** `index.history = auto` means all history when the default branch has up to
   20,000 commits; otherwise the last 12 months, but at least 5,000 and at most 50,000 commits. The commit count
   is taken once, at the first index. Code: `snapshots.HistoryWindowOf` and the `Auto*` constants in
   backend/internal/indexer/snapshots/policy.go.
2. **Deepen on its own when idle and on power: no.** Plumb never goes past the window by itself, overnight
   included. Anyone who wants everything picks "All history" once. The knowledge outline (ids, ages) still covers
   all history.
3. **Timeline edge: a button row, not infinite scroll.** The end row says "History before <date> isn't indexed
   yet." with **Index earlier history** (one step: 12 months or 50k commits, whichever is smaller) and "Index all
   history" in its menu. Scrolling never starts work. (UI is a later ticket.)
4. **Fixed edge, not sliding.** The edge is set at the first index and only moves back when the person asks. New
   commits add at the front; nothing is dropped. `index.history_edge` is reserved with the one value `fixed`, so
   the policy layer and a later release can extend it without a schema change; `sliding` is refused.
5. **An organisation may cap history depth: yes, reserved now.** The settings policy layer (`<data>/policy.json`)
   already locks any key it sets, so an organisation caps depth by setting `index.history` there; the app then
   shows it as set by the organisation. The finer policy-only keys of the plan (`history.max_commits`,
   `history.allow_full`) are not added until a hosted or enterprise build needs them.

## Settings added (backend/internal/core/settings/schema.go)

| Key | Values | Default |
|---|---|---|
| `index.history` | `auto`, `182`, `365`, `730` (days: about 6 months, 1 year, 2 years), `all` | `auto` |
| `index.history_edge` | `fixed` (reserved) | `fixed` |
| `index.worktree_recent_days` | 1-365 | 7 |
| `index.worktree_recent_max` | 1-200 | 8 |

- `index.history` is an enum, not free text: the plumb.v1 `SettingKind` list has no "enum or number" kind, and the
  plan's menu offers exactly these five choices. Any other day count would need a protocol change (fp-40f's area).
- The worktree cap replaces `index.recent_days` / `index.recent_max` for worktrees only; branches keep those
  (14 days, 8). With 300 worktrees, 10 active in the last 7 days, 8 are eager and the rest are on demand, so the
  eager set stays near 18 (8 worktrees, 8 branches, the open checkout and the default branch).

## lead-84

lead-84 (incremental overlay derive) stays paused and unedited. It is closed into ix-04, built as the fp-40b..
tickets (PO answer Q5).
