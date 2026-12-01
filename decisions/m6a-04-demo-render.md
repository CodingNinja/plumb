# m6a-04: what the demo converter and the demo reader do (and do not do)

**Context.** M6a serves the reader from the committed world (fixtures-demo) so the Mac reader (M6b) can be built
before M3a's real converter (`backend/internal/markdown`) and the index exist. `documents.render` needs a render
tree (decisions/m6a-01-render-tree.md); the world keeps raw Markdown only for the reader set.

**Decision.**
- **Demo-only converter** (`backend/internal/demo/reader`: convert.go, inline.go, links.go, highlight.go; never
  imported outside `internal/demo`). goldmark (+ GFM tables, task lists, strikethrough, footnotes, heading
  attributes) with a small post-pass; chroma for code highlights. It produces schema-valid, realistic trees with
  correct source ranges and is not polished; M3a replaces it. What it does: front matter (`---` YAML and `+++`
  TOML, naive `key: value` properties; an unparsable line becomes `frontmatter.error`), all 13 block kinds
  (callouts for GitHub `> [!NOTE]` and Obsidian `> [!tip]- Title`, `$$` and ` ```math ` math, mermaid with a
  sha256 `diagram_key`, `<details>` fused from its HTML blocks, numeric table cells), all 15 inline kinds
  (wikilinks, inline `$math$`, bare path mentions in prose, `kbd/sup/sub/br` as `html_inline`, any other inline
  tag as `html_raw`), GitHub slugs with `-1` duplicates plus `{#custom}` and `<a name|id>` anchors, link
  resolution by §10.5 against the repository's file set, and block ids `b_<sha256(kind, section_path, ordinal)>`.
- **What it does not do:** no real YAML/TOML parser; a callout's fold marker (`+`/`-`) is dropped (the schema has
  no field); `<img>` and `<a href>` HTML are `html_raw`; no reference-definition blocks; entity decoding only in
  text values (ranges stay raw bytes); highlighting only for the languages chroma knows, others render plain
  (`highlights` absent); nested containers beyond what READER_ELEMENTS and the committed docs use are untested.
- **Link resolution.** The world's link rows win ("exactly as the world says"): same document and target gives the
  row's status, target doc, renamed_to. Otherwise the resolver computes §10.5 over the file set (every doc path,
  every ok link target, the code files below). A symbol the world has no row for is `missing_symbol`; commands are
  `ok`.
- **File text the world does not keep.** `code.peek`, the Thread peeks and the change hook need source lines of
  code files. The world has only the Markdown of the reader set, so the area embeds copies of 16 files of the
  fixture repository (`reader/code/`: `Sources/EngineTrim/*.swift`, `src/trim/*`, `config/telltale.yaml`); any
  other path answers `blob_unavailable`. A test compares them with `fixtures/entropy-small/telltale` when present.
- **Content ids** are git blob ids of the text, so they look real. **Paging:** a cursor is the decimal index of the
  next item (opaque to clients), pages are whole top-level blocks and at most 768 KiB (sizes are measured once per
  tree); the first page carries front matter and every anchor.
- **State the world lacks, invented deterministically** (no wall clock; time is `Host.Clock()`):
  - *Lockfile of a world-verified doc.* The world records that a human verified a doc, not what it locked. The
    area derives entries from the doc's references (render tree, or link rows) and, when there are none, locks two
    embedded code files chosen by the doc id. The literal of `docs/can/rates.md` comes from the world's own reason
    text and is diverged from the start.
  - *Changes since verified.* The world keeps a doc's commits but not its old texts. The earlier text is derived
    from the current one, deterministically from the commit hash (`synthBase`): one section missing (reads as
    added), one with earlier wording (changed), and often a retired section present (removed). After a Verify made
    in the session the baseline is the text at that Verify, so the diff is empty until the doc changes.
  - *History line counts* come from a hash of commit and doc.
- **Writes.** `documents.verify` (human-only, idempotent through the host) checks the commit is the repository HEAD
  (else `conflict`, `error.verify.head_moved`) and the dependency ids are the Verify sheet's, locks them, stamps the
  seal ("You"), moves the freshness baseline (fresh, no contributions) and resets claim pins: every claim whose
  status is evidence_changed, contradicted, unsupported or certainty_escalation shows supported; ai_unchecked and
  refuted stay. It records a judgment whose undo restores the doc's state; both publish `document.updated.v1` and
  `document.overlays_changed.v1`. `refutations.record` marks the claim refuted (with reason, correct statement, "You",
  the demo clock), refuses a second refutation of the same claim (`conflict`), and publishes
  `document.overlays_changed.v1`; undo restores the marker. `demo.changeFile` marks a known file changed in a new
  demo commit, diverges every lockfile entry on it (validity `drifted`, freshness gets a churn contribution of 35
  points per entry) and publishes `document.updated.v1` for each doc that locked it.
- **Events follow the result.** A write's events go out 20 ms (real or synctest time) after its result, from one
  queue in write order, each carrying the state the write left. Without this a client could see the event before
  the answer, and the conformance transcripts would depend on goroutine scheduling.
- **Timer** (`-demo-events`, off with `off`): every second step the telltale doc `docs/telemetry-pipeline.md` is
  edited by "an agent" (its last line is rewritten, so its content oid changes and the old oid answers
  `stale_snapshot`) and `document.content_changed.v1` follows; every fifth step the first verified document
  (`LEDGER_DESIGN.md`) loses a locked file and drifts (`document.updated.v1`).
- **Repositories that lost access** (edge-proxy): `documents.get`, connections, history and verification answer
  from the index with `_meta.stale` true; everything that needs the repository (render, source, overlays,
  sectionDiff, implementation peeks of files, `code.peek`, `claims.get`, writes, `demo.changeFile`) answers
  `repo_missing`. Docs the demo has no text for answer `blob_unavailable` on render and source.
- **regexp2 and synctest.** chroma's lexers match with a timeout, which makes regexp2 start a sleeping clock
  goroutine at the first match. Started inside a `testing/synctest` bubble it keeps the bubble from ending, so test
  packages that run the area in a bubble call `reader.PrimeForSynctest()` from an init function.

**Why.** The reader's acceptance (BUILD_PROMPT M6) needs realistic data in every state: every element, a long
document, claims in every status, Verify with undo, a drifting doc, an unreadable doc, a source-only doc, a repo
that lost access. Inventing less would leave states unshown; inventing more would be guessing a product.

**Revisit if** M3a's converter lands (delete the package), the world (m6a-02) starts to keep lockfiles or old
document texts (drop `synthBase` and the synthetic entries), or READER_ELEMENTS gains a plain block quote, a
thematic break, a hard break, a bare path token and an unsafe inline tag (drop the snippet rows of
`TestReaderElementsYieldsEveryKind`).
