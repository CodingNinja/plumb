# m3b-27: path-independent content rows, per-snapshot resolution, content GC

Lead decision 2026-11-25T07:25Z (option B), carried out by m3b-27 after invariant #7 (incremental = cold) failed.

## Context

The invariant-7 run found these defects at their source:

1. **Link targets were path-dependent.** A content is stored once per blob oid. The Markdown adapter resolves a
   relative link against the document's directory (`parse.NormalizeTarget`), so `links.target_path` depended on the
   path where the blob was first extracted. An incremental index extracts a blob where it first appeared; a cold
   index extracts it where the cold order meets it first. So `links` and `link_resolutions` differed.
2. **No content GC.** Contents of superseded worktree edits, and of files that left every snapshot, stayed in an
   incremental index. A cold index of the same state never holds them.
3. **Overlay resolutions depended on history.** The links pass kept the overlay rows it had stored for base documents
   (inbound re-resolutions) after the path that put them in scope was gone. A cold overlay never holds them.
4. **snapshot_documents UNIQUE(snapshot_id, path).** When a different document took a path in a snapshot (a file
   deleted and added again, or renamed onto a path another document left), the upsert failed: the stale sweep
   runs after the upserts.

## Decision

- **Stored link targets are as written.** The content pass stores `linkres.Written(destination)` as
  `links.target_path`. This is the target normalised with no document directory: percent-decoded, query and
  fragment cut off, `./` and `../` collapsed, and a leading `/` kept for a root-relative destination. It is applied
  to inline, reference, autolink, image and html links. Mentions, wikilinks and imports were never joined with the
  directory and stay as the adapter wrote them.
- **Resolution is per snapshot.** `linkres.Resolve` joins the written target with the source document's path
  (`linkres.Join`). `TestWrittenThenJoinIsNormalizeTarget` proves that `Join(Written(d), doc)` equals
  `NormalizeTarget(doc, d)`. When one content sits at several paths in the same snapshot, its links are resolved
  against the smallest such path. The links pass already did this (`docFirst`), so the result does not depend on
  history. **Limitation:** `link_resolutions` is keyed by (snapshot, link), so a second copy of the same blob in
  another directory of the same snapshot gets the first copy's resolutions.
- **Inbound lookups use resolutions.** `InboundSources` reads `link_resolutions.target_file_path` only, and
  matches it ignoring ASCII case, so a `case_mismatch` row is found from the path the link wrote. It is served by
  the new index `link_resolutions_target (snapshot_id, target_file_path COLLATE NOCASE)` (migration
  `0003_link_resolutions_target`). `LinksTargeting` remains and now matches the target as written.
- **Index epoch 2.** An epoch-1 index holds resolved targets, which would now be read with the new meaning. So
  it is rebuilt rather than reused.
- **GC at the end of every pipeline run.** `ContentTx.DropUnreferenced(keep)` deletes every content (with its
  sections, links, bands and source parse) that no snapshot file and no snapshot document references, unless
  `keep` names it. `keep` is `docs.Pass.Asked()`: every blob the run's lineage asked signals about, cached answers
  included. Lineage runs over the whole chain each run, so this is the set of historical blobs a cold run extracts
  on demand. One feed `OpDelete` row is written per dropped content.
- **Overlay scope holds exactly its own set.** That set is the documents at the overlay's own paths plus the
  documents that link to one of them; every other stored overlay row is swept. `Paths` scope in an overlay is
  restricted to the same set, so a `Paths` run after an `Overlay` run writes nothing.
- **Displacement.** Before upserting a snapshot document, `putSnapshotDocument` deletes any other document's row
  at the same (snapshot, path) and emits a delete. A displaced document that the replacement keeps is inserted
  again at its new path.

- **Indexes for cascading deletes** (lead request 2026-11-25T07:56Z, diagnosis decisions/lead-20-generated-docs-hang.md):
  migration `0004_content_fk_indexes` adds minhash_bands(content_id), simhash_bands(section_id),
  snapshot_documents(content_id), link_resolutions(link_id), claims(content_id), directives(content_id),
  decisions(source_content_id), ideas(source_content_id); links(content_id) already exists (0002). Added as a
  forward migration rather than editing 0001's verbatim spec copy (index.go: 0001_init never changes); epoch 2
  above already forces the rebuild.

- **Home file decides the adapter** (lead 08:29Z): one adapter per content. The content pass extracts every blob
  with the adapter, and at the path, of its home file (`IndexReader.HomeFiles`: smallest path holding it in the
  default snapshot, else smallest path in any other current snapshot); a file's own adapter is used for its facts
  only. A stored row of another adapter is re-extracted through NeedsExtraction when a run meets the blob. Known
  limitation: one adapter per content is the spec's model (contents.content_oid UNIQUE); a per-location adapter
  needs contents keyed by (oid, adapter), a spec change for the PO; revisit only if M4 shows wrong findings from
  it. A scoped (fast) run does not revisit blobs outside the named worktree, so a home change caused only there
  waits for the next full run.
- **Parse timeout in the invariant test.** A content whose adapter runs out of its 500 ms gets a partial_timeout
  row: an outcome of machine load, not of state (seen once in a loaded -race gate). The invariant test passes a 2 min
  parse time to both indexes (pipeline.Deps.ParseTimeout, m3env.Options.ParseTimeout); the dump rules are unchanged.
- **Driver hook at init.** store/files installed its sqlite connection hook on the first Index call, which raced
  with connections other goroutines were opening (-race, pipeline tests in the gate); it is installed at package
  init now.

## Spec note

`links.target_path` now means the target as written; resolution lives in `link_resolutions`. The APP_DESIGN §9
update needs PO approval, as do the additive indexes link_resolutions_target and 0004's list.

## Not done

- **Other path-derived content fields.** `title_source = filename` (the Markdown, config, manifest and source
  adapters), symbol keys built from the input path, and agent-instructions scope and layer still come from the
  extraction path. The historical blob placeholder `historical.md` also remains. Moving these to the
  snapshot-file level needs either a column (the lead said no new columns) or adapter changes outside this task's
  grant. They did not show up in the seeded 200 steps, because the generated docs all have an H1 and source files
  are edited, never renamed. They are a follow-up for the adapter owners.
- **Same blob in two directories of one overlay.** When an overlay drops one of two paths holding the same blob,
  the other path's resolutions are not re-resolved in that overlay.

## Revisit if

- A second path-dependent field shows up in an invariant dump.
- `link_resolutions` gets a source-path column, which would allow per-copy resolution.
- Case-insensitive matching needs to cover non-ASCII names: SQLite NOCASE folds ASCII only.
