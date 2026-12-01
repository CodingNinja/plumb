# fp-c4: plumb.v1 contract and keys for Privacy, Advanced and AI controls

Date: 2026-11-29 · Ticket: fp-c4

1. **Settings keys carry a plain description.** `SettingKey` (settings.schema) gains an optional `description`; the Go
   `Key` has `Description`, set for every key added here (older keys have none yet). The Mac app can show it as the row's
   help text without keeping its own copy.
2. **Scopes.** Repo: `privacy.link_checking`, `privacy.remote_images`, `privacy.private_mode`, `agents.access`,
   `ai.on_device_only`. Service: `ai.queue_when_unavailable` and the six `ai.task.*` switches. None needs a re-index.
3. **Permissions.** `privacy.egress` and `service.info` are reads (`repo:read`, like settings.schema for the service
   scope). `privacy.deleteActivity` and `service.reset` delete data, so `repo:admin`, human-only, with `_meta` WriteMeta.
   All four are `x-visibility app`, `x-area shell` (no MCP tool).
4. **Open enums.** `EgressKind` (link_check, remote_image, other) and `ServiceResetKind` (index, cache, settings,
   activity, judgments) are open: an unknown value is shown generically.
5. **Streaming partial text.** `ai.job.progress` takes an optional `partial` (at most 16 KiB, replaces the earlier text).
   `ai.jobs`' snapshot gains optional `jobs` rows (`AIJobRow {job_id, task, state queued|running, partial?}`), because
   the snapshot had no rows to put it on. Additive: an older service sends no `jobs`.
6. **`service.reset` never touches repositories or documents**; judgments go only with `also_delete_judgments`.
7. Protocol version left at 1.6.0 (a bump rewrites conformance goldens; the change is additive).
