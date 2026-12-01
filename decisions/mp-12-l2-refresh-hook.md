# mp-12: the L2 refresh hook

## Context
Engine output (L2) reads human judgments, so a judgment write must make the engines catch up. M4's runner is not wired
into the pipeline yet (m4-13), and mp-13 wires the full L2 run.

## Decision
`RepoRuntime.RefreshL2(ctx) (jobID, error)` (daemon/l2hook.go) queues a job on the repository's own serial queue (a
`queued` with `l2` set; one extra branch in `runJob`). Today the job runs `pipeline.Reattach`; mp-13 changes the body
of `refreshL2` to the full L2 run and nothing else. While an L2 job is still waiting in the queue, another request gets
its id instead of queueing a second one: the queued job reads the ledger when it runs. Status.Phase is `l2` while it
runs. The service reaches the hook with kit.As on the repo (`judge.L2Refresher`), so kit.Repo does not change.

## Revisit if
Refreshes should be scoped to one document or finding (today the whole repository is refreshed).
