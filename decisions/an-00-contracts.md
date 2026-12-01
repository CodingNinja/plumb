# an-00: plumb.v1 contracts for annotations, ledger export/import and notification settings

Date: 2026-11-28 · Ticket: an-00

## Decisions

1. **ledger.export / ledger.import take a file path, not inline JSON Lines** (architect answer #67, @conduit).
   A plumb.v1 frame is capped at 1 MiB both ways (server read limit, Swift `maxMessageBytes`), and a real ledger can
   be larger. `ledger.export {path, overwrite?}` makes the daemon write the file atomically (temp + rename) and
   refuse an existing file unless `overwrite` (conflict, `error.ledger.file_exists`); `ledger.import {path, dry_run?}`
   only reads. Paths are absolute. Matches the CLI `plumb ledger export|import <file.jsonl>`.
   The JSON Lines format itself (header line `{version:1, generated_by, exported_at}`, then one row per line) is
   an-03's to define in full.
2. **Permissions.** Reads (`annotations.status`, `.exportPreview`, `.list`) are `repo:read`, not human-only.
   `annotations.export` writes into the repository: `repo:maintain`. `annotations.revoke` changes truth:
   `repo:triage`. `ledger.export` changes nothing in Plumb but writes every repository's judgments to a file:
   `repo:read`, human-only. `ledger.import` bulk-writes judgments into every repository: `repo:admin`. Every one of
   these is `x-visibility app` (no MCP tool) and every write is human-only with `_meta` WriteMeta.
3. **Export proves the preview.** `annotations.export` takes the preview's `proposed_sha256`; if the file Plumb
   would write now differs, nothing is written and it fails with conflict `error.annotations.preview_changed`. The
   person always sees exactly what lands in their repository.
4. **A new setting kind `time`** (`SettingKind.time`, value in `SettingData.string`, "HH:MM" 24-hour, normalised to
   two-digit hours) for `notifications.summary_time`, so the Mac app can show a time picker (nt-04) instead of a
   text field. `core/settings.ParseTime` is the one parser.
5. **Notification policy settings live in the daemon** (schema.go doc comment; see also decisions/0002): the daemon
   applies the 4.12 caps, so it owns the switches. The caps themselves are fixed, not settings.
6. **Preview line ops** are `add | remove | same` (new enum `ExportLineOp`), as the ticket named them, rather than
   reusing `DiffOp` (`context | added | removed`) of the section diff.
7. **Protocol version not bumped** (1.6.0): bumping it rewrites the conformance goldens, which are outside this
   ticket; the changes are additive.
