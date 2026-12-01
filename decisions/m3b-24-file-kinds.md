# m3b-24: file kinds, language and adapter come from the adapter registry

## Context
gitingest classified files by extension (SCAFFOLD(M3): .md/.txt/.rst knowledge, everything else other). M3a's built-in registry (`registry.Builtins()`) now says which adapter handles a path.

## Decision
`gitingest.Classify(path, sniff)` asks the built-in registry (`Select`) and maps the winning adapter to `commit_files.file_kind` / `snapshot_files.file_kind`:

| adapter | file_kind |
|---|---|
| markdown, agent-instructions, adr, mermaid | knowledge |
| source | source |
| tests | test |
| config, openapi | config |
| manifest | manifest |
| none (or the virtual commit-messages adapter) | asset if the extension is an image, audio/video, font, PDF or archive; else other |

`snapshot_files.adapter_id` is the winning adapter id; `language` is the source language for the source and tests adapters (`srccontract.LanguageOf`), empty otherwise. `commits.touches_knowledge` is derived by the store from the commit's file kinds, so it follows.

- Path only, everywhere. Neither gitingest (tree entries) nor the other snapshot builders hold file bytes when they build rows, and a worktree row classified with a sniff would differ from the default snapshot's row for the same path (reconciliation would see a difference). `Classify` accepts a sniff for callers that have bytes; the snapshot builders (`snapshots.classify`) call it with nil, so one path has one classification in every snapshot. Consequence: a YAML file with a top-level `openapi:` is classified config/config here, and the content pass's own selector (with sniff) still extracts it with the openapi adapter.
- `.txt` and `.rst` are no longer knowledge: no built-in adapter reads them (formerly SCAFFOLD).
- The default `content.Selector` is `pipeline.DefaultSelector()` (registry.Builtins with each adapter's Version; ProducesFacts true for manifest, agent-instructions, commit-messages). `Deps.Selector == nil` and `m3env.Options.Selector == nil` use it.
- TestM3bFixtureDocsIndexed counts 148 Markdown documents (.md/.markdown/.mdx) as the card says, and also requires the Cursor rule `.cursor/rules/architecture.mdc` (agent-instructions, with front matter): 149 documents in the default snapshot.

## Why
One source of truth for roles (the adapters), no extension list to keep in step.

## Revisit if
A snapshot builder gains the bytes (then Classify can take the sniff for every snapshot at once), or an adapter's Match starts depending on content for a kind decision.

## Review follow-up: sniffing

Classification stays path only in every snapshot builder (no builder holds the blob bytes when it writes snapshot_files rows), so an OpenAPI YAML is config/config there while content.adapter_id may say openapi. `Classify` already accepts a sniff; a follow-up task should pass the first 4 KB when the blob is at hand, changing all snapshot builders together (gitingest and snapshots.classify) so default and overlay rows stay equal. Lead acceptance of the interim state is requested in the landing note.
