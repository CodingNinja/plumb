# m6a-06: coverage params come from the world, one readable doc

Context: TestDemoServesEveryCatalogueOp calls every shell, reader and demo op and subscribes to every topic of
those areas on fixtures-demo. Params are needed for each op, and some docs have no text in the demo.

Decision: the test takes the repo as the first repo of the world, and the doc and claim as the first claim of the
repo whose document keeps its text (world Doc.Source non-empty). The finding is the first finding of the repo.
Writes use fixed idempotency keys. A prelude records a judgment (for judgments.undo), reads the first needs-you
Today item (for today.ack) and reads documents.verification (for documents.verify); demo.reset runs last.

Why: the first doc of the repo (and the first claim's doc) can be a doc without kept text, and then the reader
answers blob_unavailable by design (the reader handoff: "Other telltale docs (no text kept)"). Such a doc is not a
coverage gap, so the test skips it rather than failing.

Revisit if: the world keeps text for every doc (then the first doc can be used as written), or if the coverage
test should also assert the blob_unavailable answer for docs without text.
