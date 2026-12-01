# lead-87: derive tolerates tiered sources, and one engine's failure no longer fails the index

## Context
The PO's cold index of ~/www/telltale failed with `engine decisions@1: decisions: write contents: store: not found:
content <oid>` and published nothing. mp-23 indexes source files in tiers after the documents, so a content row of a
source file does not exist while stage 2 derives L1; the decisions engine scans DECISION:/ADR:/WHY: comments of every
source file (read from git, not from the contents table) and wrote decisions keyed by content oids with no row.
M5's tests index fixtures without tiers and missed it. The run failed as a whole, so nothing from the stages that
worked was visible as findings, and every retry failed the same way.

## Decision
1. The decisions engine writes a source file's decisions only when the content has a row (`Contents.Content`, checked
   only for files that contain a marker). Each tier runs L1 in full, so the file is picked up by the derive of its own
   tier. Other engines were checked: every other writer is keyed by document or snapshot (documents' contents exist
   once the documents pass ran), and the readers of source contents (subsystems, validity, freshness, lifecycle)
   already treat ErrNotFound as "not indexed yet". Ideas read documents only.
2. `derive.Deps.Isolate` (the pipeline's default; `pipeline.Deps.FailFast` turns it off): an engine that fails is
   logged, reported in `Report.Failed`, and the engines that read a column it writes are skipped (`Report.Skipped`,
   `Input.NotComputed` carries the lost columns from the L1 pass to the L2 pass); the rest of the run publishes. A
   cancelled context and an evidence-invariant failure (#8) still stop the run. `Counters.EngineFailures` counts them.
3. The three engine-spec validation tests (authority, freshness, validity) used stand-in writers for engines that
   have since landed; they now use the real subsystems and decay engines, and `TestFullCatalogueValidates` checks the
   production catalogue as a whole (the check that would stop every real cold run).

## Why
Spec §8.6 refuses to publish only for an invalid engine DAG (checked at startup), and is silent on an engine failing
at run time. Skipping dependents keeps every published row derived from complete inputs; publishing the rest follows
the rule that a user should see findings even when one engine breaks. Retrying: each source tier re-derives L1/L2 in
full, so a failed engine runs again at every tier and every later job.

## Revisit if
The PO wants a visible "not computed" marker per snapshot (the log line and counter exist; the protocol's
`not_computed` lists are per answer, not wired to engine failures), or a failed engine should force a full re-derive of
the next job (it does not: a persistent failure would make every file change a full run).
