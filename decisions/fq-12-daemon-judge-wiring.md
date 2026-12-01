# fq-12: the running daemon hands the on-device model to the tripwires judge

Status: accepted (2026-11-29)

`RepoRuntime.catalogue()` (backend/internal/daemon/runtime_repo.go) gives the pipeline
`derive.CatalogueWith(derive.NewTripwiresEngine(judge.Contradictions{Router: d.AIRouter(), RepoID: id}))`, as laid out
in decisions/fq-10-judge-model-wiring.md. A keyword decision-watch hit is now checked by the on-device model through
the router's `contradiction.check` task, or shows as one plain "waiting to be checked" finding when no model is ready
(AI off, app not open, Apple Intelligence not ready). Hosted stays off (the router's policy is on-device only).

Known limits (fq-10 follow-ups, not this ticket): the router is read once when a repository's pipeline opens, so a
daemon that started with AI off keeps "AI checking is turned off" for that repository until it reopens; and a model
answer arriving later is used by the next derive pass, which the quiet 10-minute check skips until something changes.

Test: `TestTripwiresJudgeWired` (backend/internal/daemon/tripwires_judge_test.go), a small git repo through the
daemon with no model connected: one finding says the hit waits to be checked.
