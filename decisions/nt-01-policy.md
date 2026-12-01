# nt-01: the daemon's notification policy (APP_DESIGN 4.12)

Package `backend/internal/notify`; budget in `backend/internal/store/records/ledger/attention_budget.go`.

- **Order of checks** (first match wins): master off, muted repository, category off, item filed under "later",
  item held for the quiet start, broken source of truth without observed evidence ("never notifications for
  hypotheses alone", 4.12 Never row), quiet start (category 1 with observed evidence passes), 1 per rule per
  repository per hour, 2 per repository per local day, 4 per local day in all.
- **What rolls into the summary:** only alerts refused by the quiet start, the hourly limit or a cap (4.12 "excess
  rolls into the digest"). Alerts refused because the person turned them off (master, category, mute) or because the
  attention engine filed the item under later/held do not: they wait in Today, as the person chose.
- **Muted repositories** are left out of the daily summary as well (mute = "its events wait in Today").
- **Local days** are the person's time zone (`Config.Location`, default `time.Local`), formatted `YYYY-MM-DD`, so
  23- and 25-hour DST days are one day each. The summary time is local wall-clock time; activity is asked for since
  the previous day's summary time.
- **Summary once a day:** settled at or after the summary time. When "only if something changed" is on and nothing
  changed, the day is settled without a post, so a change at 15:00 waits for tomorrow's summary instead of posting
  mid-afternoon. If the daemon was not running at the summary time, it posts on the first tick after.
  "Needs you" alone is not a change; rolled alerts are.
- **Persistence:** real-time counts per repository per day and "summary settled" (row `repo_id = '_daily_summary'`)
  live in the ledger's existing `attention_budget` table, so restarts keep the caps. No schema change. The rows are
  bookkeeping: they write no change-feed rows.
- **In memory only (no column for them in `attention_budget`):** the last post time per rule per repository (the
  hourly limit) and the count of rolled alerts. A restart within the hour could allow one more alert of a rule
  (still inside the daily caps); a restart before the summary loses the "N alerts waited" sentence (the items still
  wait in Today and in its needs-you count). Lean for v1; a later schema change can persist both.
- **Ids** are deterministic (sha256 of category, repo, rule, target, time; the summary's of its day) so every device
  sees one id per event.
- **Summary text:** `<repo> · 6 docs changed, 2 agent sessions, 1 new conflict, 9 resolved. 3 need you.`; several
  repositories in name order joined by `; `; zero counts left out; `N alerts waited for this summary.` when any
  rolled; `Nothing changed since the last summary.` / `Nothing needs you.` for zero. Title `Daily summary`.
