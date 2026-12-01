# AI scheduler: run on battery and while active, say why jobs wait (2026-11-28)

**Status:** landed on master. Go and Swift build; tests were not run (PO: "don't bother with tests, I'll run the app").

## What the PO saw
Settings, Intelligence, router activity: "448 waiting, 0 running now." with no reason. Cause: the v1 scheduler ran
background jobs (everything above `PriorityVisible`) only on AC power and after 2 min without keyboard or mouse input.
The Mac was on battery and in use, so nothing ran.

## What changed
- **Scheduler** (`backend/internal/intelligence/router.go`, `Conditions.Allows`): returns `c.Ready` only. The
  2026-11-26 power and idle rule is commented out right there, to bring back with Low Power Mode (WaitReason then needs
  a `waiting_for_idle` case again). `IdleAfter` and the worker's power and idle reports stay.
- **Why it waits** (`Router.WaitReason`, `ai.activity` → new optional `waiting_reason`: `ai_off`, `no_worker`,
  `model_not_ready`; schema `protocol/plumb.v1/schemas/AIWaitReason.json`). It is set when jobs are queued and none
  runs. The pane shows one sentence with the next step under the counts (`IntelligenceWords.waiting`, keys
  `intel.activity.why.*` in AIJudging.xcstrings); while jobs run it says they go one at a time.
- **Reconnect fix** ("the worker is attached already" in plumbd.log): `Router.Attach` now returns a `detach` func.
  A second subscribe of the same worker takes over (the old offers channel closes, and an unclaimed offer is offered
  again). The old subscription's Release no longer unregisters the worker the new one owns.
- Copy: the worker's waiting line no longer says "plugged in and idle". Updated: protocol descriptions,
  `decisions/m89-01-ai-queue.md` §7, `design/APP_DESIGN.md` §11.5 and the M9 row.

## Remaining
- Run the Go tests (`go test ./internal/intelligence/ ./internal/service/ai/ ./tests/ai/`). Test files were changed
  only to compile against the new `Attach`, plus one block in `TestAIOnDeviceOnlyAndScheduler` that asserted the old
  idle rule. No test covers WaitReason or the takeover yet.
- Check in the app: the queue drains on battery while you work, and the waiting sentence reads right.
- Low Power Mode rules (v1.1): restore from the commented code in `Allows`.
