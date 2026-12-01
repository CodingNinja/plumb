# gf-08: planned systems (report WP8, decision D5)

A folder the repository's own documents name as a part of the project is a system, with status `planned` until it
has files. Built as the report's 8a to 8e say, with these choices where the report left room.

## What a document "names"

- **Layout blocks (8a)** are read from documents with intent `architecture`, `readme` or `agent_instructions`
  only. Parser: `engines/subsystems/layout.go`, `ParseLayout`; both fenced forms (``` and ~~~), any info string.
  A fence left open at the end of the document is not read.
- **Mentions (8b)** are `path_mention` links whose resolution is `missing_file` and whose target has a slash. They
  also attach their document to the system (as a `RefPath` reference), so a planned system has member documents.
- **Not from the report: a mention must look like a path.** With exactly two segments, the last must be a file
  with an extension or be written as a folder (`ingest/noaa.py`, `api/`), so `HTTP/2` or `TCP/IP` in two
  documents never declares an "HTTP" system. Three or more segments always count. Silence over a wrong system,
  as for D2. Cost: a two-segment mention without an extension (`api/routes`) does not count toward its folder.
- A mention's folder is its first segment, or the first two when the first is one of `Containers` and a second
  folder segment follows (`src/engine/run.rs` is under `src/engine`; `src/main.go` is under `src`).

## Derive (8c)

- Skip list `SkipPlanned` is checked against every segment of the folder, case-insensitively, plus a leading ".".
- A declared folder that has files and replaces part of "Other" takes those roots out of "Other", and "Other"'s
  reason is counted again ("N source files outside every subsystem"); "Other" goes when no root is left.
- A declared implemented system carries `Status: implemented` and rule `subsystems.declared@1`; a folder that only
  mentions name and that has files is left to the size rules, as the report says.
- Reason wording: `Listed in the layout in <doc>: "<description>"` (without the quoted part when the line has no
  description), `<n> documents name files under <folder>/` (`1 document names ...` for one), `No files yet`.

## Versions

`subsystems` engine version 1 to 2; it now also reads `snapshot_documents.intent`, `links.kind`,
`links.target_path` and `link_resolutions.status`. `subsystem_coverage` reads the status back from the stored row so
its rewrite keeps it.

## Accepted limit

A folder that was deleted but is still in a layout block shows as planned, not removed (report, v1).
