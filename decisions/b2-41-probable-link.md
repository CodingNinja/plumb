# b2-41: "File not found: this is probably the one"

## Context
Documents name files by bare name ("decomp.c", "the scripts in package.json"). Relative-path resolution reports them
missing (or ambiguous for path mentions with several suffix matches). PO wants a ranked guess with a reason.

## Decision
- **Ranker** `backend/internal/engines/probable` (pure, in memory). `Index` maps exact base name, lower-cased base
  name and extension -> names once per snapshot generation; folder-name frequencies give word weights.
  `service/suggest` caches 4 indexes keyed (repo, view, generation); concurrent first asks share one build. No scan
  per hover: a query is map reads + scoring the files with that name (near-name scan: same extension only, at most
  60k names, only when fewer than 5 exact/case matches).
- **Signals** (each 0..1): name (exact 1, case-only 0.85, similar 0.4: prefix-extension like decomp_v2.c or <=2
  edits); proximity (same folder 1; folders above 0.92 - 0.12/step, floor 0.45; below 0.65 - 0.1/step, floor 0.25;
  elsewhere 0.45/(1+0.3*tree distance)); context (words around the link, plus folders written in the target, that
  equal a candidate folder below the shared ancestor, weighted by folder-name rarity: idf over the tree, no word
  lists, any script); linked (candidate folder holds files the doc's other links resolve to: 1, above/below one: 0.5);
  co-change (links.suggest only: last 30 revisions of the doc, commits touching >200 files skipped; min(1, n/3)).
- **Score** = name * (0.55 prox + 0.25 max(ctx, 0.8 linked) + 0.20 co). **Confidence** = 0.95 * softmax(12*score) *
  name: a unique exact match is 0.95, a lone case match 0.81, a lone similar name <= 0.38. High confidence >= 0.75
  (Swift mirrors it as a constant; the payload also carries `high_confidence` on links.suggest).
- **Reasons**: one plain sentence per candidate from the strongest signal (only match > same folder > named nearby >
  next to linked files > nearest above > changed together > above > below > same name; case/similar names say so
  first). Kind is a stable enum (`LinkSuggestionReason`).
- **Protocol**: `links.suggest {scope, doc_uid, target, context?}` -> `LinkSuggestions {target, probable?,
  alternatives[<=4], high_confidence}`; `LinkResolution.probable` (top candidate only, no context or co-change) is
  added in documents.render for missing_file / ambiguous non-symbol links, so the reader can draw the probable style
  without a call per link. The brief said `doc_path`; doc_uid is used like every other reader op.
- Demo world: ranks its document paths with the same ranker.

## Spec deltas
- New op links.suggest and LinkResolution.probable (not in APP_DESIGN; additive).

## Seams (not built)
- TODO "Fix this link": rewrite the link to the relative path of `probable.path` (needs a write op + edit flow).
- TODO remember a confirmed choice: store (doc, target) -> path; the ranker would return it first with a new reason
  kind `confirmed`. The payload (path, confidence, reason_kind, reason, doc_uid) stays as is for both.

## Revisit if
- A labelled set shows the weights wrong (not measured: calibration is a guess, tests owed).
- Repos with >1M files: index memory (~3 maps of paths) not measured.
