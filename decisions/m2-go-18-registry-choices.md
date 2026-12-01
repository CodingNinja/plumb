# m2-go-18: registry choices

## Context
The task card gives `Resolve(ctx, id)` and says the relocation's change_feed row is the event, and says a repository row has no settings API yet.

## Decision
- Registry methods that can write (`Add`, `Remove`, `Resolve`, `Relocate`) take the acting `actor.Actor` as the first argument after ctx, because the feed row carries org and actor. `Resolve(ctx, who, id)` returns `Resolved{Repository, Status, PreviousPath}`.
- `Registry` depends on a small `Facts` interface (`*discovery.FactsReader` implements it); `contract.ErrNotARepository` from it means "plain folder" and is allowed.
- A path inside a git repository registers the main worktree root from the facts (`WorktreeRoot`), not the path given.
- `store.Repository` leaves out the `settings` column (default `'{}'`); judgment/settings methods come later.
- `UpdateRepositoryLocation` writes and emits only when the path or locator changes, so two racing Resolves of the same moved folder produce one feed row.
- A stale locator on a folder that did not move is recreated (a relocation to the same path: one feed row).
- Duplicate registration of the same path is NOT rejected (product decision not in the card); only a duplicate id is (`store.ErrRepositoryExists`).

## Why
Keeps the registry stateless (S31: the ledger lane is the only serialisation) and the feed the single event channel (S4).

## Revisit if
The product wants one registration per path, or a hard failure when the locator kind is `bookmark` and the build has no cgo.
