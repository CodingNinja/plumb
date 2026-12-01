# m89-06: write tools and review queue (APP_DESIGN 12.2.2, 12.6, 4.5.20)

1. **All ten ops are in protocol area `knowledge`** (protocol 1.5.0), including `proposals.list/get/accept/reject/defer/apply`.
   Area `shell` would have added methods to `gen.ShellHandlers`, which `internal/demo/shell` implements in full
   (no embedding), so the demo would stop compiling. Area is an internal grouping; the methods keep their names.
2. **Agent writes are `x-permission: repo:read`, `x-idempotent: true`, `_meta` WriteMeta required.** The MCP
   bridge principal only holds `repo:read`; the writes only queue a row, never change truth (agents may propose,
   never change truth). `x-idempotent` makes protogen emit `readOnlyHint: false` (12.2). The bridge sends a fresh
   `_meta.idempotency_key` per tool call; the tool's own `idempotency_key` argument dedupes a repeated submission
   against the `proposals.idempotency_key` UNIQUE column (scoped `<repo>/<kind>/<key>`), answering `duplicate: true`
   with the first proposal.
3. **Review ops are `repo:triage` + `x-human-only`**; the handler checks the principal is a user again (defence in
   depth, like service/judge).
4. **No migration**: `ledger.proposals` and `accepted_registrations` already exist in ledger.sql. The service writes
   them through `files.Files.Ledger()` (`infra.DB.Update` + `Tx.Emit`, feed entity `proposal` and
   `accepted_registration`), because `store/records/ledger` is outside the card's scope. A later refactor can move
   `service/proposals/store.go` behind a `store.ProposalStore` interface without changing the ops.
5. **outdated / observed_in_git / expired are read-time statuses.** The ledger keeps `pending`; `proposals.list/get`
   compute the effective status from the file now and the clock (`fit.go`): the file already holds the change ->
   observed_in_git; the change no longer fits -> outdated; > 30 days -> expired. Reads never write, and the status
   follows the file back if it changes back. Apply refuses unless the effective status is pending.
   Spec says observed_in_git is "on next commits"; we read the working tree, which the person sees first.
6. **Apply to Working Tree** (P3 (a)): writes only when a `new_content` file's blob still equals `base_blob` (the
   agent's, else the blob at propose time) or the patch's context still matches (exact lines, up to 200 lines
   off); no 3-way merge yet. Atomic temp + rename in the same folder, keeps mode and CRLF line endings, never
   stages or commits, refuses `.git/**`, symlinked files and folders that resolve outside the worktree. The
   `repowrite` analyzer is waived on those four calls with the P3 (a) reason. `applied_pre_image_sha256` is stored;
   **Undo is not built** (see handoff).
7. **Accept**: decision/idea -> `accepted_registrations` row (status accepted, the person as actor) + L2 refresh;
   supersede -> the person's `doc_overrides` judgment (superseded_by, not authoritative) through JudgmentStore +
   L2 refresh; session report -> "reviewed". A change cannot be accepted (Apply or Copy Patch instead).
   Reject needs a reason; it is stored in `decision_reason`. **Feeding rejected proposals into prior_matches is not
   built**: CheckPriorOver reads index decisions only.
8. **decision_key** of a registered decision is `agent-<last 12 hex of the proposal id>` until accepted.
9. **report_session gate** answers `status: not_checked` with a plain message pointing at impact_of_changes (the
   gate of 12.5 is not built). **supersede effect_preview** counts inbound doc links and instruction files
   (CLAUDE.md, AGENTS.md, GEMINI.md, .cursorrules, copilot-instructions.md, .cursor/rules/**) from the graph.
10. **Rate limits** (12.2): 200 agent submissions per repo per rolling 24 h, 50 per session, 200 KB per submission,
    only for agent principals. Per-repo access setting (read + propose / read only / hidden) is not read yet.
11. `proposals.list` is newest first; the app filters `statuses: ["pending"]` for Today. `pending` counts effective
    pending rows (bounded scan of 2,000).

## Swift review (Today)

12. **Where it lives**: a quiet row at the top of the Today briefing ("N proposals from agents are waiting for your
    review", like Mail's unread line; hidden at 0) opens a review sheet: the list (Waiting for you, Set aside) on the
    left, the 4.5.20 card on the right, the last action's outcome in the footer. Not a Today card per proposal,
    because `today.get` does not carry ledger proposals yet (service/findings/today.go is its own card). "All
    repositories" shows no row (the queue is per repository). Lead-granted mount lines: TodaySession (owns the
    model), TodayDestination (`.environment(session.proposals)`), BriefingScreen (row + `.proposalReview()`).
13. **`ProposalReviewBackend`** is its own protocol (Today/ProposalReview), with `PlumbClientShellBackend`
    conforming there, rather than new `ShellBackend` requirements: the many test doubles keep compiling, and a
    backend without it shows "Proposals Aren't Available", never a dead button. `FixtureShellBackend` has no
    proposals (demo shows no row).
14. **Strings** sit in table `ProposalReview` with the English as `defaultValue` (Resources/ is outside the card's
    scope); the catalog file `Resources/ProposalReview.xcstrings` is a follow-up.
15. **Plain words over the spec's**: "Apply Change" (spec "Apply to working tree"; its tooltip says "in the copy
    you're working in", never staged or committed), "Decide Later" (spec "Defer"), "Reject…" kept. Earlier
    decision statuses read "turned down / put off / replaced / undone / dropped". Keys: ⌘↩ Apply or Accept, ⇧⌘C Copy
    Patch, ⌘⌫ Reject…, ⇧⌘L Decide Later, Esc Done, ↑↓ the list. No prominent button (Today's rule).
16. **Counts and freshness**: the row counts waiting ones (pending + out of date); set-aside ones are listed but not
    counted. There is no proposals topic, so the queue is read when Today appears, when the sheet opens and when it
    closes; a conflict on a write (someone decided, the file moved, it expired) reloads and says "Nothing was
    written: this proposal changed since you opened it." Other failures keep the idempotency key for Try Again.
