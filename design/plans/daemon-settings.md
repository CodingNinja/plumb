# Plumb service settings (daemon-owned) and the Repositories pane (lead, 2026-11-27)

PO 2026-11-27: indexing and other service behaviour must be configurable in Settings for standalone Plumb. Examples:
- don't index worktrees, only branches
- don't index branches either
- a path filter

Later the service may be remote: hosted, with an enterprise team login. Nothing here may block that, and nothing
for remote gets built now.

## Rule: two kinds of settings, two owners
| Kind | Examples | Owner and storage | Why |
|---|---|---|---|
| App preferences (this Mac, this person) | Open links in, reader style and size, appearance, editor, menu bar | The app, in UserDefaults (b2-14, b2-23) | They describe the UI; a remote service must not know them |
| Service settings (what Plumb indexes and how) | Which snapshots to index, path filters, size limits, private mode, link checking, check interval, index location | `plumbd`, read and written only through plumb.v1 ops | Whoever runs the service owns them: today the local `plumbd`, later a hosted one. The app never writes the service's files directly |

This is seam 32 (design/architecture-seams.md): layered configuration with one schema, in the order defaults < file
< environment < flags, with a reserved org-policy layer. The ops return each value with its source (`default`,
`user`, `policy`) and whether it is locked. The UI shows a locked value as "Set by your organisation", so a hosted
team policy is a new layer with no UI change.

## Protocol (sketch; the builder finalises it in openrpc.json)
- `settings.schema`: the keys, types, allowed values, defaults and scope (`service` or `repo`). It is generated from
  the one Go schema.
- `settings.get {scope, repo?}` returns values with source and lock. `settings.update {scope, repo?, changes,
  if_revision}` validates, persists and applies live where it can. It answers which changes need a re-index and
  starts that in the background.
- A topic `settings.changed`, so every window and the menu bar extra stay in step.

## Indexing policy (per repository; resolves the open choice in design/plans/indexing-scale.md)
| Setting | Values | Default |
|---|---|---|
| Worktrees | All · Recently active · Only the one I'm in · None | Recently active (option B) |
| Branches | All · Recently active (knowledge commits in the last N days, at most M) · Default branch only | Recently active (14 days, 8) |
| Pinned branches and worktrees | a list, always indexed | none |
| Everything else | On demand: indexed when you pick it in the Scope menu ("live" index), or never | On demand |
| Folders to skip | globs plus `.plumbignore`, with the defaults shown | spec list (node_modules, .build, …) |
| Largest file | knowledge 5 MB, source 2 MB | spec values |
| Private mode, link checking, remote images | per APP_DESIGN §4.5.21 | off |

Service scope (not per repo): reindex/check interval, index location, log level, Reset Plumb.

## Repositories pane (Settings, award bar)
Safari's Websites layout: repositories listed on the left, the selected one's settings on the right, in grouped
sections (What Plumb indexes · Files · Privacy · Actions). Rebuild, Check for changes now and Remove go at the
bottom. Every change applies at once. A change that needs a re-index says so in one line ("Plumb will update its
index in the background") and the indexing bar shows the progress. Rows the policy locks show the lock and source.

## Task
b2-31 (Opus): the Go settings schema and store (in the service, with layers and a reserved policy layer), the ops
and topic, the indexer honouring the snapshot policy and filters (with ix-02's scheduler: on-demand =
P1 when picked), and the Repositories pane plus the service parts of Advanced. Starts when b2-23 lands, since
both touch Settings. If ix-02 is resumed, it must build on this policy, not on its own flags.
