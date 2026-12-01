# m89-09: data gaps (backend)

Card: design/plans/M89.json m89-09. Spec: handoffs/lead-handover-2026-11-27e.md item 8; dw-01, sys-map-backend, pp-06, pp-03.
Protocol 1.2.0 -> 1.3.0, additive only.

## (e) Front matter was dead end to end (fixed first)
- The index stores front matter as the JSON of markdown/doc.Frontmatter `{format, range, fields:[{key, value:{kind,text,items,fields}}]}`.
  intent, authority and lifecycle read it as a flat object, so type/status/supersedes/date never reached them.
- One shared reader, `indexer/frontmatter` (Map: plain values keyed as written; Scalars: scalars keyed lower case;
  String). intent, authority, lifecycle (each engine version +1, so stored results re-derive) and
  service/knowledge/decisions.go use it. A legacy flat object still reads.
- Not fixed (outside scope): `service/docs/facts.go` `frontmatter()` still reads the flat form, so documents.detail's
  front matter count is always 3 and its tags are always empty. One-line fix: use `frontmatter.Map`.

## (d) Quiet Start per finding
- The attention engine already marks each held item's payload `held_by_quiet_start` (budget.go). findings.list now
  reads that once per call (one paged read of the snapshot's attention items) and returns `held_by_quiet_start` on each
  row, `held_count` (in the chosen states and severities, counted before the held filter) and takes a
  `held_by_quiet_start` filter param. Counts by state stay those of the whole scope. Outside the quiet start nothing is
  held, so rows carry nothing. Cost not measured.
- `attention.IsHeld(payload)` is the one test of the mark (HeldCount uses it).

## (c) Idea dates
- ideas.list `date` (YYYY-MM-DD) + `date_from` (KnowledgeDateSource, shared with decisions): a `date`, `created` or
  `decided` front matter member of the source content, else the source document's `Created` (its origin commit's date,
  already in the document record docuid keeps). No history walk; one content read per row (a page at most).
- Ideas from commit trailers or agents have no source document: no date (field absent). Using the source commit's
  date for those is a cheap later addition (one commit read).

## (b) Code edges for systems.graph
- New L1 engine `imports` (rule `imports@1`, pure package engines/imports): line-based import parsing of Go
  (`import "x"` / blocks, stops at the first declaration), Swift (`import M`, attributes, `import struct M.T`), TS/JS
  (`from '...'`, bare `import '...'`, `require(...)`, `import(...)`) and Python (`import a.b`, `from .x import y`).
- Resolution: Go through go.mod module paths (longest module wins) to the first non-test .go file of the package
  directory; Swift module -> first .swift file of a `Sources/<M>` or `Tests/<M>` directory (closest package when
  several); TS relative paths with the usual extensions and index files (`./x.js` also finds `x.ts`); Python relative
  imports, then absolute ones against each ancestor directory of the importing file. Not resolved -> left out (never
  guessed). An outside package is a `dependency` node: Go non-stdlib module path, npm package name (scoped kept),
  Python top-level module, Swift module. Short platform lists (stdlib.go) are left out as "the platform".
- Stored as `relationships` DEPENDS_ON rows (file -> file, file -> dependency), direct tier, evidence = the import
  line (kind literal_match). No migration: the generic graph already had the edge type and node kinds.
- Incremental: a dirty run parses only the dirty files and replaces only their outbound rows; a dirty go.mod,
  Package.swift or __init__.py makes the run full (resolution of other files depends on them). Files over 1 MiB are
  skipped. A full run reads every Go/Swift/TS/JS/Python file's bytes once: linear, per snapshot, at index time, not
  per commit. Not measured on a large repository.
- system_graph engine (version 2) also reads the file -> file imports@1 edges: both files placed by the longest system
  root holding the path; same system, ancestor/descendant or unplaced -> no edge. Edge `kind` = `code`,
  basis `code_imports`, label "<A>'s code uses <B>", count = distinct (file, imported file) pairs, evidence
  "billing/invoice.go (line 5) imports accounts/ledger.go" (kind code_import). Doc edges carry `kind` = `doc`.
  The same two systems can have one edge of each kind.
- **Strength is scaled per kind** (count over the largest count of that kind), not over the whole graph: code imports
  outnumber document links by orders of magnitude and would flatten every doc edge to ~0. Schema text says so.
- state_text now says connections come from documents and from code imports in the five languages.
- Directed by who imports whom, which here is what depends on what.

## (a) Decision watches check code
- The tripwires engine (version 4) adds the snapshot's code to its sources: imports@1 file -> dependency edges as
  Dependencies (name = the package as resolved), file -> file edges as ImportLines whose text is the import line plus
  the imported file's path quoted (so "something starts importing legacy/auth" matches by path too), and every
  snapshot file path for path watches. No file bytes are read for this.
- A package watch also matches a Go module path that has the word as one of its `/` parts (github.com/lib/pq for
  "pq"). `go-redis` does not match "redis" (precision over recall; not measured).
- Still skipped: the decision's own document (ExceptPath); suggested watches still skip discussion documents (rule A).
  Code is never a discussion text. Rule B (per-decision and per-watch hit caps) unchanged.
- Not done: keyword watches against code symbol names (code_symbols). The UI copy that says only documents are
  checked (dw-01: "The UI must not say code is checked") can now say code imports and file paths are checked; that
  copy is a client task.

## Tests (focused only; no suites)
frontmatter, derive `M89` (front matter reaches engines, imports engine full + dirty run), engines/imports
(parse + resolve each language), sysgraph `M89` (code and doc edges, per-kind strength), tripwires `M89` (code
sources), lists `M89` (idea date rule), attention `M89` (IsHeld). findings `TestM89HeldByQuietStartAgrees` was
written but timed out at the 5-minute fixture index deadline at machine load 241 (not a result either way).
Pre-existing failure seen, unrelated: derive `TestDecisionsSpecsValidate` (decisions reads subsystems columns no
engine in that one-spec validation writes).
